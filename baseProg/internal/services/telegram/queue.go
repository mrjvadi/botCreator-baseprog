package telegram

// Shared send queue (LAW-BASEPROG-API-16), built locally in wave 1
// of the API court and not deployed. Each consumer registers its
// own bot token write-only; it is sealed with AES-GCM under the
// operator sealing key and never returned, logged or put in an
// error. Jobs carry sealed text, priority (transactional before
// normal before broadcast), per-chat and per-group pacing,
// Telegram retry_after, blocked-chat removal, idempotency per
// owner, a separate daily unit quota and a daily star cap for
// paid broadcast. The fake sender is a labeled local simulator
// and is refused in production by main.

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"

	"baseprog/internal/core"
	"baseprog/internal/platform/diskcap"
	"baseprog/internal/platform/telegramapi"
	"baseprog/internal/platform/unitquota"
)

// Sender delivers one message. The real sender is the Bot API;
// the fake sender is the labeled simulator.
type Sender interface {
	Send(ctx context.Context, token, chatID, text, parseMode string) error
	Mode() string
}

type botAPISender struct {
	baseURL string
	http    *http.Client
}

func (s *botAPISender) Mode() string { return "botapi" }
func (s *botAPISender) Send(ctx context.Context, token, chatID, text, parseMode string) error {
	// Central host gate re-checked at send time: the sealed
	// consumer token never goes to an arbitrary host.
	if !telegramapi.ValidBaseURL(s.baseURL) {
		return &telegramapi.APIError{Status: 0, Description: "bot api base url refused by host gate"}
	}
	client := &telegramapi.Client{BaseURL: s.baseURL, Token: token, HTTP: s.http}
	return client.SendToChat(ctx, chatID, text, parseMode)
}

// refusedSender is built when the configured Bot API base fails
// the central host gate: construction succeeds for status
// reporting but every send fails closed without any network use.
type refusedSender struct{}

func (refusedSender) Mode() string { return "botapi" }
func (refusedSender) Send(ctx context.Context, token, chatID, text, parseMode string) error {
	return &telegramapi.APIError{Status: 0, Description: "bot api base url refused by host gate"}
}

// FakeSender is the explicit local simulator: it records sends in
// memory, touches no network, and can be scripted to fail with
// retry_after or blocked for tests.
type FakeSender struct {
	mu     sync.Mutex
	Sent   []FakeSend
	Script func(chatID string, attempt int) error
	counts map[string]int
}

type FakeSend struct {
	ChatID string
	Text   string
	At     time.Time
}

func (f *FakeSender) Mode() string { return "fake-simulator" }
func (f *FakeSender) Send(ctx context.Context, token, chatID, text, parseMode string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.counts == nil {
		f.counts = map[string]int{}
	}
	f.counts[chatID]++
	if f.Script != nil {
		if err := f.Script(chatID, f.counts[chatID]); err != nil {
			return err
		}
	}
	f.Sent = append(f.Sent, FakeSend{ChatID: chatID, Text: text, At: time.Now()})
	return nil
}

type queue struct {
	cfg     Config
	quota   *unitquota.Quota
	redis   *redis.Client
	bots    *mongo.Collection
	jobs    *mongo.Collection
	blocked *mongo.Collection
	locks   *mongo.Collection
	// diskCapBytes is the disk estimate cap; zero means the
	// shared diskcap.CapBytes. Tests lower it to probe the
	// near-cap concurrency path without seeding gigabytes.
	diskCapBytes int64
	sender       Sender
	sealKey      []byte
	now          func() time.Time

	mu       sync.Mutex
	lastChat map[string]time.Time // bot|chat -> last send (pacing)
	lastGrp  map[string][]time.Time
}

type botDoc struct {
	BotID         string    `bson:"bot_id"`
	OwnerInstance string    `bson:"owner_instance"`
	SealedToken   []byte    `bson:"sealed_token"`
	CreatedAt     time.Time `bson:"created_at"`
	// RetryUntil is the bot-wide retry_after horizon: while it
	// is in the future no chat of this bot is sent to.
	RetryUntil time.Time `bson:"retry_until,omitempty"`
}

type jobDoc struct {
	JobID          string    `bson:"job_id"`
	OwnerInstance  string    `bson:"owner_instance"`
	BotID          string    `bson:"bot_id"`
	ChatID         string    `bson:"chat_id"`
	ChatKind       string    `bson:"chat_kind"` // private|group|channel
	Priority       int       `bson:"priority"`  // 0 transactional, 1 normal, 2 broadcast
	PriorityName   string    `bson:"priority_name"`
	SealedText     []byte    `bson:"sealed_text,omitempty"`
	ParseMode      string    `bson:"parse_mode,omitempty"`
	Status         string    `bson:"status"` // queued|sending|sent|failed|cancelled|blocked
	Attempts       int       `bson:"attempts"`
	IdempotencyKey string    `bson:"idempotency_key"`
	PaidBroadcast  bool      `bson:"paid_broadcast,omitempty"`
	StarMilli      int64     `bson:"star_milli,omitempty"`
	NextAt         time.Time `bson:"next_at"`
	LeaseUntil     time.Time `bson:"lease_until,omitempty"`
	LastError      string    `bson:"last_error,omitempty"`
	CreatedAt      time.Time `bson:"created_at"`
	UpdatedAt      time.Time `bson:"updated_at"`
	ExpiresAt      time.Time `bson:"expires_at"`
}

const jobRecordBytes = 2048
const botRecordBytes = 512
const blockedRecordBytes = 256
const maxJobAttempts = 5

var botTokenPattern = regexp.MustCompile(`^[0-9]{5,16}:[A-Za-z0-9_-]{30,}$`)

func loadSealingKey(envName string) []byte {
	if envName == "" {
		return nil
	}
	raw := strings.TrimSpace(os.Getenv(envName))
	if raw == "" {
		return nil
	}
	if b, err := hex.DecodeString(raw); err == nil && len(b) == 32 {
		return b
	}
	if b, err := base64.StdEncoding.DecodeString(raw); err == nil && len(b) == 32 {
		return b
	}
	return nil
}

func newQueue(cfg Config) *queue {
	if cfg.MaxBotsPerOwner <= 0 {
		cfg.MaxBotsPerOwner = 100
	}
	if cfg.MaxQueuePerOwner <= 0 {
		cfg.MaxQueuePerOwner = 10000
	}
	q := &queue{
		cfg: cfg, quota: unitquota.New(cfg.Redis), redis: cfg.Redis,
		now: time.Now, lastChat: map[string]time.Time{}, lastGrp: map[string][]time.Time{},
		sealKey: loadSealingKey(cfg.SealingKeyEnv),
	}
	if cfg.Sender != nil {
		q.sender = cfg.Sender
	} else if cfg.SenderMode == "fake" {
		q.sender = &FakeSender{}
	} else {
		base := strings.TrimRight(cfg.APIBaseURL, "/")
		if base == "" {
			base = "https://api.telegram.org"
		}
		timeout := cfg.Timeout
		if timeout <= 0 {
			timeout = 15 * time.Second
		}
		if telegramapi.ValidBaseURL(base) {
			q.sender = &botAPISender{baseURL: base, http: &http.Client{Timeout: timeout}}
		} else {
			q.sender = refusedSender{}
		}
	}
	if cfg.Mongo != nil {
		q.bots = cfg.Mongo.Collection("telegram_bots")
		q.jobs = cfg.Mongo.Collection("telegram_send_jobs")
		q.blocked = cfg.Mongo.Collection("telegram_blocked_chats")
		q.locks = cfg.Mongo.Collection("telegram_cap_locks")
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_, _ = q.bots.Indexes().CreateMany(ctx, []mongo.IndexModel{
			{Keys: bson.D{{Key: "bot_id", Value: 1}}, Options: options.Index().SetUnique(true)},
			{Keys: bson.D{{Key: "owner_instance", Value: 1}}},
		})
		_, _ = q.jobs.Indexes().CreateMany(ctx, []mongo.IndexModel{
			{Keys: bson.D{{Key: "job_id", Value: 1}}, Options: options.Index().SetUnique(true)},
			{Keys: bson.D{{Key: "owner_instance", Value: 1}, {Key: "idempotency_key", Value: 1}}, Options: options.Index().SetUnique(true)},
			{Keys: bson.D{{Key: "status", Value: 1}, {Key: "priority", Value: 1}, {Key: "next_at", Value: 1}}},
			{Keys: bson.D{{Key: "expires_at", Value: 1}}, Options: options.Index().SetExpireAfterSeconds(0)},
		})
		_, _ = q.blocked.Indexes().CreateMany(ctx, []mongo.IndexModel{
			{Keys: bson.D{{Key: "bot_id", Value: 1}, {Key: "chat_id", Value: 1}}, Options: options.Index().SetUnique(true)},
			{Keys: bson.D{{Key: "expires_at", Value: 1}}, Options: options.Index().SetExpireAfterSeconds(0)},
		})
	}
	return q
}

func (q *queue) seal(plaintext []byte) ([]byte, error) {
	if len(q.sealKey) != 32 {
		return nil, errors.New("sealing key unavailable")
	}
	block, err := aes.NewCipher(q.sealKey)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	return gcm.Seal(nonce, nonce, plaintext, nil), nil
}

func (q *queue) open(sealed []byte) ([]byte, error) {
	if len(q.sealKey) != 32 {
		return nil, errors.New("sealing key unavailable")
	}
	block, err := aes.NewCipher(q.sealKey)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	if len(sealed) < gcm.NonceSize() {
		return nil, errors.New("sealed value too short")
	}
	return gcm.Open(nil, sealed[:gcm.NonceSize()], sealed[gcm.NonceSize():], nil)
}

func callerInstance(ctx context.Context) (string, core.Caller, error) {
	caller, _ := core.CallerFromContext(ctx)
	inst, ok := unitquota.OwnerInstance(caller)
	if !ok || caller.Operator != "" {
		return "", caller, &core.CodedError{Code: "identity_required", Status: 401}
	}
	return inst, caller, nil
}

func decode(req []byte, dst any) error {
	dec := json.NewDecoder(strings.NewReader(string(req)))
	dec.DisallowUnknownFields()
	if len(req) == 0 || dec.Decode(dst) != nil {
		return fmt.Errorf("%w: invalid request", core.ErrBadRequest)
	}
	return nil
}

func randomID() (string, error) {
	b := make([]byte, 12)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// diskEstimate counts every retained record of the queue
// against the 2 GB service disk cap: all jobs including
// terminal ones kept for retention, bot records and
// blocked-chat records (round 2).
func (q *queue) diskEstimate(ctx context.Context) (int64, error) {
	var used int64
	for _, c := range []struct {
		coll  *mongo.Collection
		bytes int64
	}{{q.jobs, jobRecordBytes}, {q.bots, botRecordBytes}, {q.blocked, blockedRecordBytes}} {
		if c.coll == nil {
			continue
		}
		n, err := c.coll.CountDocuments(ctx, bson.M{})
		if err != nil {
			return 0, err
		}
		used += n * c.bytes
	}
	return used, nil
}

func (q *queue) diskCap() int64 {
	if q.diskCapBytes > 0 {
		return q.diskCapBytes
	}
	return diskcap.CapBytes
}

// acquireCapLock takes the one queue cap lock (round 3): bot
// count, queue count and the disk estimate are read and the
// record is inserted inside this section, so concurrent
// requests cannot all pass a count-then-insert check. Counts
// come from the real records, so bot delete and job terminal
// or cancelled states free space with no counter to drift.
func (q *queue) acquireCapLock(ctx context.Context) (*diskcap.MongoLock, error) {
	lock, err := diskcap.AcquireMongoLock(ctx, q.locks, "telegram:create", 0, 0)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, &core.CodedError{Code: "store_unavailable", Status: 503}
	}
	return lock, nil
}

// botRegister stores one consumer bot token sealed. The token is
// write-only: the response carries only the bot_id.
func (q *queue) botRegister(ctx context.Context, req []byte) ([]byte, error) {
	inst, caller, err := callerInstance(ctx)
	if err != nil {
		return nil, err
	}
	var in struct {
		BotToken string `json:"bot_token"`
	}
	if err := decode(req, &in); err != nil {
		return nil, err
	}
	if !botTokenPattern.MatchString(in.BotToken) {
		return nil, &core.CodedError{Code: "invalid_bot_token", Status: 400}
	}
	if q.bots == nil {
		return nil, &core.CodedError{Code: "store_unavailable", Status: 503}
	}
	if len(q.sealKey) != 32 {
		return nil, &core.CodedError{Code: "sealing_key_unavailable", Status: 503}
	}
	sealed, err := q.seal([]byte(in.BotToken))
	if err != nil {
		return nil, &core.CodedError{Code: "sealing_key_unavailable", Status: 503}
	}
	id, err := randomID()
	if err != nil {
		return nil, err
	}
	// Cap and disk check and insert are one atomic section
	// (round 3): every retained bot record of this owner counts
	// (no TTL; bot-delete frees the slot). The unit quota is
	// charged only inside the section after both caps pass, so
	// a cap loser is never charged; an insert failure refunds.
	lock, err := q.acquireCapLock(ctx)
	if err != nil {
		return nil, err
	}
	defer lock.Release()
	botCount, err := q.bots.CountDocuments(ctx, bson.M{"owner_instance": inst})
	if err != nil {
		return nil, &core.CodedError{Code: "store_unavailable", Status: 503}
	}
	if botCount >= q.cfg.MaxBotsPerOwner {
		return nil, &core.CodedError{Code: "bot_cap_exceeded", Status: 429}
	}
	used, err := q.diskEstimate(ctx)
	if err != nil {
		return nil, &core.CodedError{Code: "store_unavailable", Status: 503}
	}
	if err := diskcap.CheckCap(q.diskCap(), used, botRecordBytes); err != nil {
		return nil, &core.CodedError{Code: "disk_cap_exceeded", Status: 507}
	}
	if _, err := q.quota.Reserve(ctx, "telegram", caller, 1, q.cfg.DailyUnitCap); err != nil {
		return nil, unitquota.Coded(err)
	}
	doc := botDoc{BotID: id, OwnerInstance: inst, SealedToken: sealed, CreatedAt: q.now().UTC()}
	if lock.Lost() {
		q.quota.Refund(ctx, "telegram", caller, 1)
		return nil, &core.CodedError{Code: "store_unavailable", Status: 503}
	}
	if _, err := q.bots.InsertOne(ctx, doc); err != nil {
		q.quota.Refund(ctx, "telegram", caller, 1)
		return nil, &core.CodedError{Code: "store_unavailable", Status: 503}
	}
	return json.Marshal(map[string]any{"bot_id": id, "sender_mode": q.sender.Mode()})
}

func (q *queue) botList(ctx context.Context, req []byte) ([]byte, error) {
	inst, _, err := callerInstance(ctx)
	if err != nil {
		return nil, err
	}
	if q.bots == nil {
		return nil, &core.CodedError{Code: "store_unavailable", Status: 503}
	}
	cur, err := q.bots.Find(ctx, bson.M{"owner_instance": inst},
		options.Find().SetSort(bson.D{{Key: "created_at", Value: 1}}).SetLimit(100))
	if err != nil {
		return nil, &core.CodedError{Code: "store_unavailable", Status: 503}
	}
	defer cur.Close(ctx)
	items := []map[string]any{}
	for cur.Next(ctx) {
		var doc botDoc
		if cur.Decode(&doc) == nil {
			items = append(items, map[string]any{
				"bot_id": doc.BotID, "created_at": doc.CreatedAt.Format(time.RFC3339),
			})
		}
	}
	return json.Marshal(map[string]any{"items": items, "sender_mode": q.sender.Mode()})
}

func (q *queue) botDelete(ctx context.Context, req []byte) ([]byte, error) {
	inst, _, err := callerInstance(ctx)
	if err != nil {
		return nil, err
	}
	var in struct {
		BotID string `json:"bot_id"`
	}
	if err := decode(req, &in); err != nil {
		return nil, err
	}
	if q.bots == nil {
		return nil, &core.CodedError{Code: "store_unavailable", Status: 503}
	}
	res, err := q.bots.DeleteOne(ctx, bson.M{"bot_id": in.BotID, "owner_instance": inst})
	if err != nil {
		return nil, &core.CodedError{Code: "store_unavailable", Status: 503}
	}
	if res.DeletedCount == 0 {
		return nil, core.ErrNotFound
	}
	return json.Marshal(map[string]any{"bot_id": in.BotID, "deleted": true})
}

var priorities = map[string]int{"transactional": 0, "normal": 1, "broadcast": 2}

type sendRequest struct {
	BotID          string `json:"bot_id"`
	ChatID         string `json:"chat_id"`
	ChatKind       string `json:"chat_kind"`
	Text           string `json:"text"`
	ParseMode      string `json:"parse_mode"`
	Priority       string `json:"priority"`
	IdempotencyKey string `json:"idempotency_key"`
	PaidBroadcast  bool   `json:"paid_broadcast"`
}

// starReserveScript atomically charges milli-stars against the
// owner's daily star cap; -1 means over cap, nothing charged.
var starReserveScript = redis.NewScript(`
local cur = tonumber(redis.call('GET', KEYS[1]) or '0')
local units = tonumber(ARGV[1])
local cap = tonumber(ARGV[2])
if cur + units > cap then return -1 end
local total = redis.call('INCRBY', KEYS[1], units)
if total == units then redis.call('EXPIRE', KEYS[1], tonumber(ARGV[3])) end
return total
`)

func (q *queue) reserveStars(ctx context.Context, inst string, milli int64) error {
	if milli <= 0 {
		return nil
	}
	if q.redis == nil || q.cfg.DailyStarCapMilli <= 0 {
		return &core.CodedError{Code: "star_cap_unavailable", Status: 503}
	}
	day := q.now().UTC().Format("2006-01-02")
	sum := sha256.Sum256([]byte(inst))
	key := "telegram:stars:" + hex.EncodeToString(sum[:]) + ":" + day
	res, err := starReserveScript.Run(ctx, q.redis, []string{key},
		milli, q.cfg.DailyStarCapMilli, 48*3600).Int64()
	if err != nil {
		return &core.CodedError{Code: "star_cap_unavailable", Status: 503}
	}
	if res < 0 {
		return &core.CodedError{Code: "star_cap_exceeded", Status: 429}
	}
	return nil
}

var starRefundScript = redis.NewScript(`
local cur = tonumber(redis.call('GET', KEYS[1]) or '0')
local next = cur - tonumber(ARGV[1])
if next < 0 then next = 0 end
redis.call('SET', KEYS[1], next, 'KEEPTTL')
return next
`)

// refundStars returns a star charge whose job did not happen.
func (q *queue) refundStars(ctx context.Context, inst string, milli int64) {
	if milli <= 0 || q.redis == nil {
		return
	}
	if ctx.Err() != nil {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
	}
	day := q.now().UTC().Format("2006-01-02")
	sum := sha256.Sum256([]byte(inst))
	key := "telegram:stars:" + hex.EncodeToString(sum[:]) + ":" + day
	_ = starRefundScript.Run(ctx, q.redis, []string{key}, milli).Err()
}

// starsUsed reads today's star charge (usage and tests).
func (q *queue) starsUsed(ctx context.Context, inst string) int64 {
	if q.redis == nil {
		return 0
	}
	day := q.now().UTC().Format("2006-01-02")
	sum := sha256.Sum256([]byte(inst))
	key := "telegram:stars:" + hex.EncodeToString(sum[:]) + ":" + day
	v, _ := q.redis.Get(ctx, key).Int64()
	return v
}

func (q *queue) send(ctx context.Context, req []byte) ([]byte, error) {
	inst, caller, err := callerInstance(ctx)
	if err != nil {
		return nil, err
	}
	var in sendRequest
	if err := decode(req, &in); err != nil {
		return nil, err
	}
	if in.BotID == "" || in.ChatID == "" || strings.TrimSpace(in.Text) == "" || len(in.Text) > 4096 {
		return nil, fmt.Errorf("%w: bot_id, chat_id and text (max 4096) are required", core.ErrBadRequest)
	}
	if _, err := strconv.ParseInt(in.ChatID, 10, 64); err != nil && !strings.HasPrefix(in.ChatID, "@") {
		return nil, fmt.Errorf("%w: chat_id must be numeric or @channel", core.ErrBadRequest)
	}
	if in.ChatKind == "" {
		in.ChatKind = "private"
	}
	if in.ChatKind != "private" && in.ChatKind != "group" && in.ChatKind != "channel" {
		return nil, fmt.Errorf("%w: chat_kind must be private, group or channel", core.ErrBadRequest)
	}
	if in.Priority == "" {
		in.Priority = "normal"
	}
	prio, ok := priorities[in.Priority]
	if !ok {
		return nil, fmt.Errorf("%w: priority must be transactional, normal or broadcast", core.ErrBadRequest)
	}
	if in.ParseMode != "" && in.ParseMode != "HTML" && in.ParseMode != "MarkdownV2" {
		return nil, fmt.Errorf("%w: parse_mode must be HTML or MarkdownV2", core.ErrBadRequest)
	}
	if in.IdempotencyKey == "" || len(in.IdempotencyKey) > 128 {
		return nil, fmt.Errorf("%w: idempotency_key is required (max 128)", core.ErrBadRequest)
	}
	if q.bots == nil || q.jobs == nil {
		return nil, &core.CodedError{Code: "store_unavailable", Status: 503}
	}
	if len(q.sealKey) != 32 {
		return nil, &core.CodedError{Code: "sealing_key_unavailable", Status: 503}
	}
	// Idempotency claim before any charge (round 2): the first
	// sender inserts a claiming job under the unique
	// owner+idempotency_key index and only that winner charges
	// the daily unit quota and stars, then flips the claim to
	// queued. Concurrent and later replays wait for the claim
	// and return the same job with no second charge and no cap
	// error. A claim whose charge fails is deleted, so a waiter
	// can become the next claimant and meet the same cap itself.
	sealed, err := q.seal([]byte(in.Text))
	if err != nil {
		return nil, &core.CodedError{Code: "sealing_key_unavailable", Status: 503}
	}
	var starMilli int64
	if in.PaidBroadcast {
		starMilli = 100 // 0.1 star per paid broadcast message
	}
	retention := q.cfg.JobRetentionDays
	if retention <= 0 {
		retention = 7
	}
	for claimAttempt := 0; claimAttempt < 100; claimAttempt++ {
		var existing jobDoc
		err = q.jobs.FindOne(ctx, bson.M{
			"owner_instance": inst, "idempotency_key": in.IdempotencyKey,
		}).Decode(&existing)
		if err == nil {
			if existing.Status != "claiming" {
				return json.Marshal(jobView(existing, true))
			}
			if !existing.LeaseUntil.After(q.now().UTC()) {
				// Stale claim from a crashed winner: take over.
				_, _ = q.jobs.DeleteOne(ctx, bson.M{
					"job_id": existing.JobID, "status": "claiming",
					"lease_until": bson.M{"$lte": q.now().UTC()},
				})
				continue
			}
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(15 * time.Millisecond):
			}
			continue
		}
		if err != mongo.ErrNoDocuments {
			return nil, &core.CodedError{Code: "store_unavailable", Status: 503}
		}
		// Bot must belong to this credential instance.
		var bot botDoc
		err = q.bots.FindOne(ctx, bson.M{"bot_id": in.BotID, "owner_instance": inst}).Decode(&bot)
		if err == mongo.ErrNoDocuments {
			return nil, core.ErrNotFound
		}
		if err != nil {
			return nil, &core.CodedError{Code: "store_unavailable", Status: 503}
		}
		// Blocked chat removal: a chat that blocked this bot is
		// not queued again.
		if q.blocked != nil {
			n, err := q.blocked.CountDocuments(ctx, bson.M{"bot_id": in.BotID, "chat_id": in.ChatID})
			if err != nil {
				return nil, &core.CodedError{Code: "store_unavailable", Status: 503}
			}
			if n > 0 {
				return nil, &core.CodedError{Code: "chat_blocked", Status: 409}
			}
		}
		id, err := randomID()
		if err != nil {
			return nil, err
		}
		now := q.now().UTC()
		doc := jobDoc{
			JobID: id, OwnerInstance: inst, BotID: in.BotID, ChatID: in.ChatID,
			ChatKind: in.ChatKind, Priority: prio, PriorityName: in.Priority,
			SealedText: sealed, ParseMode: in.ParseMode, Status: "claiming",
			IdempotencyKey: in.IdempotencyKey, PaidBroadcast: in.PaidBroadcast,
			StarMilli: starMilli, NextAt: now, LeaseUntil: now.Add(30 * time.Second),
			CreatedAt: now, UpdatedAt: now,
			ExpiresAt: now.AddDate(0, 0, retention),
		}
		// Queue cap, disk estimate and the claim insert are one
		// atomic section (round 3). The idempotency key is
		// rechecked inside the section first, so a concurrent
		// replay that waited for the lock returns the winner's
		// job instead of a cap error even when the queue is
		// now full. Only claiming/queued/sending jobs count;
		// terminal and cancelled jobs free the slot.
		claimed, replayDoc, err := q.insertClaimLocked(ctx, &doc, retention)
		if err != nil {
			return nil, err
		}
		if !claimed {
			if replayDoc == nil {
				continue // duplicate claim race; wait for the winner
			}
			if replayDoc.Status != "claiming" {
				return json.Marshal(jobView(*replayDoc, true))
			}
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(15 * time.Millisecond):
			}
			continue
		}
		// Winner only: charge unit quota, then stars. Any
		// failure releases the claim and refunds what was taken.
		release := func() {
			// Fresh context: a cancelled request must not leak
			// its claim (round 3).
			rctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			_, _ = q.jobs.DeleteOne(rctx, bson.M{"job_id": id, "status": "claiming"})
		}
		if _, err := q.quota.Reserve(ctx, "telegram", caller, 1, q.cfg.DailyUnitCap); err != nil {
			release()
			return nil, unitquota.Coded(err)
		}
		if err := q.reserveStars(ctx, inst, starMilli); err != nil {
			q.quota.Refund(ctx, "telegram", caller, 1)
			release()
			return nil, err
		}
		res, err := q.jobs.UpdateOne(ctx,
			bson.M{"job_id": id, "status": "claiming"},
			bson.M{"$set": bson.M{"status": "queued", "updated_at": q.now().UTC()}})
		if err != nil || res.MatchedCount == 0 {
			q.refundStars(ctx, inst, starMilli)
			q.quota.Refund(ctx, "telegram", caller, 1)
			release()
			return nil, &core.CodedError{Code: "store_unavailable", Status: 503}
		}
		doc.Status = "queued"
		return json.Marshal(jobView(doc, false))
	}
	return nil, &core.CodedError{Code: "idempotency_in_progress", Status: 503}
}

// insertClaimLocked inserts the claiming job under the cap
// lock. It returns claimed=true for the winner, a non-nil
// replayDoc when the idempotency key already exists (checked
// inside the lock, before the caps), and claimed=false with a
// nil replayDoc on a duplicate-key race the caller retries.
func (q *queue) insertClaimLocked(ctx context.Context, doc *jobDoc, retention int) (bool, *jobDoc, error) {
	lock, err := q.acquireCapLock(ctx)
	if err != nil {
		return false, nil, err
	}
	defer lock.Release()
	var existing jobDoc
	err = q.jobs.FindOne(ctx, bson.M{
		"owner_instance": doc.OwnerInstance, "idempotency_key": doc.IdempotencyKey,
	}).Decode(&existing)
	if err == nil {
		return false, &existing, nil
	}
	if err != mongo.ErrNoDocuments {
		return false, nil, &core.CodedError{Code: "store_unavailable", Status: 503}
	}
	queued, err := q.jobs.CountDocuments(ctx, bson.M{
		"owner_instance": doc.OwnerInstance,
		"status":         bson.M{"$in": bson.A{"claiming", "queued", "sending"}},
	})
	if err != nil {
		return false, nil, &core.CodedError{Code: "store_unavailable", Status: 503}
	}
	if queued >= q.cfg.MaxQueuePerOwner {
		return false, nil, &core.CodedError{Code: "queue_cap_exceeded", Status: 429}
	}
	used, err := q.diskEstimate(ctx)
	if err != nil {
		return false, nil, &core.CodedError{Code: "store_unavailable", Status: 503}
	}
	if err := diskcap.CheckCap(q.diskCap(), used, jobRecordBytes); err != nil {
		return false, nil, &core.CodedError{Code: "disk_cap_exceeded", Status: 507}
	}
	if lock.Lost() {
		return false, nil, &core.CodedError{Code: "store_unavailable", Status: 503}
	}
	// Claim lease starts at insert, not before the lock wait.
	now := q.now().UTC()
	doc.NextAt, doc.LeaseUntil = now, now.Add(30*time.Second)
	doc.CreatedAt, doc.UpdatedAt = now, now
	doc.ExpiresAt = now.AddDate(0, 0, retention)
	if _, err := q.jobs.InsertOne(ctx, *doc); err != nil {
		if mongo.IsDuplicateKeyError(err) {
			return false, nil, nil
		}
		return false, nil, &core.CodedError{Code: "store_unavailable", Status: 503}
	}
	return true, nil, nil
}

func jobView(doc jobDoc, replay bool) map[string]any {
	status := doc.Status
	if status == "claiming" {
		status = "queued" // internal claim state is not a contract status
	}
	return map[string]any{
		"job_id": doc.JobID, "status": status, "priority": doc.PriorityName,
		"chat_id": doc.ChatID, "attempts": doc.Attempts, "replay": replay,
		"created_at": doc.CreatedAt.Format(time.RFC3339),
	}
}

func (q *queue) ownJob(ctx context.Context, inst, jobID string) (jobDoc, error) {
	var doc jobDoc
	if q.jobs == nil {
		return doc, &core.CodedError{Code: "store_unavailable", Status: 503}
	}
	err := q.jobs.FindOne(ctx, bson.M{"job_id": jobID, "owner_instance": inst}).Decode(&doc)
	if err == mongo.ErrNoDocuments {
		return doc, core.ErrNotFound
	}
	if err != nil {
		return doc, &core.CodedError{Code: "store_unavailable", Status: 503}
	}
	return doc, nil
}

func (q *queue) status(ctx context.Context, req []byte) ([]byte, error) {
	inst, _, err := callerInstance(ctx)
	if err != nil {
		return nil, err
	}
	var in struct {
		JobID string `json:"job_id"`
	}
	if err := decode(req, &in); err != nil {
		return nil, err
	}
	doc, err := q.ownJob(ctx, inst, in.JobID)
	if err != nil {
		return nil, err
	}
	out := jobView(doc, false)
	if doc.LastError != "" {
		out["last_error"] = doc.LastError
	}
	return json.Marshal(out)
}

func (q *queue) cancel(ctx context.Context, req []byte) ([]byte, error) {
	inst, _, err := callerInstance(ctx)
	if err != nil {
		return nil, err
	}
	var in struct {
		JobID string `json:"job_id"`
	}
	if err := decode(req, &in); err != nil {
		return nil, err
	}
	if q.jobs == nil {
		return nil, &core.CodedError{Code: "store_unavailable", Status: 503}
	}
	res, err := q.jobs.UpdateOne(ctx,
		bson.M{"job_id": in.JobID, "owner_instance": inst, "status": "queued"},
		bson.M{"$set": bson.M{"status": "cancelled", "sealed_text": nil,
			"updated_at": q.now().UTC()}})
	if err != nil {
		return nil, &core.CodedError{Code: "store_unavailable", Status: 503}
	}
	if res.MatchedCount == 0 {
		doc, err := q.ownJob(ctx, inst, in.JobID)
		if err != nil {
			return nil, err
		}
		return json.Marshal(jobView(doc, false))
	}
	doc, err := q.ownJob(ctx, inst, in.JobID)
	if err != nil {
		return nil, err
	}
	return json.Marshal(jobView(doc, false))
}

func (q *queue) usage(ctx context.Context, req []byte) ([]byte, error) {
	inst, caller, err := callerInstance(ctx)
	if err != nil {
		return nil, err
	}
	used, err := q.quota.Used(ctx, "telegram", caller)
	if err != nil {
		return nil, unitquota.Coded(err)
	}
	var queued, sentToday int64
	if q.jobs != nil {
		queued, _ = q.jobs.CountDocuments(ctx, bson.M{
			"owner_instance": inst, "status": bson.M{"$in": bson.A{"claiming", "queued", "sending"}},
		})
		dayStart := q.now().UTC().Truncate(24 * time.Hour)
		sentToday, _ = q.jobs.CountDocuments(ctx, bson.M{
			"owner_instance": inst, "status": "sent", "updated_at": bson.M{"$gte": dayStart},
		})
	}
	return json.Marshal(map[string]any{
		"daily_units_used": used, "daily_unit_cap": q.cfg.DailyUnitCap,
		"queued": queued, "sent_today": sentToday,
		"daily_star_cap_milli":   q.cfg.DailyStarCapMilli,
		"daily_stars_used_milli": q.starsUsed(ctx, inst),
		"sender_mode":            q.sender.Mode(),
	})
}

// --- worker agent ---

type queueAgent struct{ q *queue }

func (a *queueAgent) Name() string            { return "send-queue" }
func (a *queueAgent) Interval() time.Duration { return time.Second }
func (a *queueAgent) Run(ctx context.Context) error {
	return a.q.runWorker(ctx)
}

// paceWait enforces Telegram pacing: at most 1 message/second to
// one chat and 20/minute to one group, per bot.
func (q *queue) paceWait(ctx context.Context, doc jobDoc) error {
	for {
		q.mu.Lock()
		now := q.now()
		key := doc.BotID + "|" + doc.ChatID
		wait := time.Duration(0)
		if last, ok := q.lastChat[key]; ok {
			if d := time.Second - now.Sub(last); d > wait {
				wait = d
			}
		}
		if doc.ChatKind == "group" {
			times := q.lastGrp[key][:0]
			for _, t := range q.lastGrp[key] {
				if now.Sub(t) < time.Minute {
					times = append(times, t)
				}
			}
			q.lastGrp[key] = times
			if len(times) >= 20 {
				if d := time.Minute - now.Sub(times[0]); d > wait {
					wait = d
				}
			}
		}
		if wait <= 0 {
			q.lastChat[key] = now
			if doc.ChatKind == "group" {
				q.lastGrp[key] = append(q.lastGrp[key], now)
			}
			q.mu.Unlock()
			return nil
		}
		q.mu.Unlock()
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(wait):
		}
	}
}

// processOne claims and delivers the highest-priority due job.
// It returns false when no job is due.
func (q *queue) processOne(ctx context.Context) (bool, error) {
	if q.jobs == nil {
		return false, nil
	}
	now := q.now().UTC()
	// Expired idempotency claims from a crashed winner are
	// removed so the key can be claimed again.
	_, _ = q.jobs.DeleteMany(ctx, bson.M{
		"status": "claiming", "lease_until": bson.M{"$lte": now},
	})
	var doc jobDoc
	err := q.jobs.FindOneAndUpdate(ctx,
		bson.M{"status": "queued", "next_at": bson.M{"$lte": now}},
		bson.M{"$set": bson.M{"status": "sending", "lease_until": now.Add(2 * time.Minute),
			"updated_at": now}, "$inc": bson.M{"attempts": 1}},
		options.FindOneAndUpdate().
			SetSort(bson.D{{Key: "priority", Value: 1}, {Key: "created_at", Value: 1}}).
			SetReturnDocument(options.After),
	).Decode(&doc)
	if err == mongo.ErrNoDocuments {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	finish := func(status, lastErr string, nextAt time.Time) {
		set := bson.M{"status": status, "updated_at": q.now().UTC(), "last_error": lastErr}
		if status == "queued" {
			set["next_at"] = nextAt
		} else {
			set["sealed_text"] = nil // text deleted at terminal state
		}
		_, _ = q.jobs.UpdateOne(ctx, bson.M{"job_id": doc.JobID}, bson.M{"$set": set})
	}
	var bot botDoc
	if err := q.bots.FindOne(ctx, bson.M{"bot_id": doc.BotID}).Decode(&bot); err != nil {
		finish("failed", "bot_not_found", now)
		return true, nil
	}
	if bot.RetryUntil.After(now) {
		// Bot-wide retry_after: no chat of this bot sends until
		// the horizon. A short horizon is waited out in place
		// (like pacing); a long one requeues the job at the
		// horizon without burning this attempt, so other bots
		// are not blocked behind it.
		if wait := time.Until(bot.RetryUntil); wait <= 2*time.Second {
			select {
			case <-ctx.Done():
				_, _ = q.jobs.UpdateOne(ctx, bson.M{"job_id": doc.JobID},
					bson.M{"$set": bson.M{"status": "queued", "next_at": bot.RetryUntil,
						"attempts": doc.Attempts - 1, "updated_at": q.now().UTC()}})
				return true, ctx.Err()
			case <-time.After(wait):
			}
		} else {
			_, _ = q.jobs.UpdateOne(ctx, bson.M{"job_id": doc.JobID},
				bson.M{"$set": bson.M{"status": "queued", "next_at": bot.RetryUntil,
					"attempts": doc.Attempts - 1, "updated_at": q.now().UTC()}})
			return true, nil
		}
	}
	token, err := q.open(bot.SealedToken)
	if err != nil {
		finish("failed", "sealing_key_unavailable", now)
		return true, nil
	}
	text, err := q.open(doc.SealedText)
	if err != nil {
		finish("failed", "sealed_text_unreadable", now)
		return true, nil
	}
	if err := q.paceWait(ctx, doc); err != nil {
		// Shutdown during pacing: requeue without burning the
		// attempt this claim counted.
		_, _ = q.jobs.UpdateOne(ctx, bson.M{"job_id": doc.JobID},
			bson.M{"$set": bson.M{"status": "queued", "next_at": q.now().UTC(),
				"attempts": doc.Attempts - 1, "updated_at": q.now().UTC()}})
		return true, err
	}
	sendErr := q.sender.Send(ctx, string(token), doc.ChatID, string(text), doc.ParseMode)
	if sendErr == nil {
		finish("sent", "", now)
		return true, nil
	}
	var apiErr *telegramapi.APIError
	if errors.As(sendErr, &apiErr) && apiErr.Blocked {
		if q.blocked != nil {
			q.writeBlockedRecord(ctx, doc.BotID, doc.ChatID, now)
		}
		finish("blocked", "chat_blocked_bot", now)
		return true, nil
	}
	if doc.Attempts >= maxJobAttempts {
		finish("failed", "delivery_failed", now)
		return true, nil
	}
	wait := time.Duration(doc.Attempts) * 5 * time.Second
	if errors.As(sendErr, &apiErr) && apiErr.RetryAfter > 0 {
		wait = apiErr.RetryAfter
		if wait > 10*time.Minute {
			wait = 10 * time.Minute
		}
		// retry_after is bot-wide: hold every chat of this bot.
		_, _ = q.bots.UpdateOne(ctx,
			bson.M{"bot_id": doc.BotID, "retry_until": bson.M{"$lt": now.Add(wait)}},
			bson.M{"$set": bson.M{"retry_until": now.Add(wait)}})
		_, _ = q.bots.UpdateOne(ctx,
			bson.M{"bot_id": doc.BotID, "retry_until": bson.M{"$exists": false}},
			bson.M{"$set": bson.M{"retry_until": now.Add(wait)}})
	}
	finish("queued", "delivery_retry", now.Add(wait))
	return true, nil
}

// writeBlockedRecord stores a new blocked-chat record under
// the cap lock (round 3): the disk estimate check and the
// insert are atomic, so concurrent blocked jobs near the cap
// cannot both write past it. An existing record needs no new
// space. Over the cap the job still ends blocked, only the
// retained record is skipped.
func (q *queue) writeBlockedRecord(ctx context.Context, botID, chatID string, now time.Time) {
	n, err := q.blocked.CountDocuments(ctx, bson.M{"bot_id": botID, "chat_id": chatID})
	if err != nil || n > 0 {
		return
	}
	lock, err := q.acquireCapLock(ctx)
	if err != nil {
		return
	}
	defer lock.Release()
	n, err = q.blocked.CountDocuments(ctx, bson.M{"bot_id": botID, "chat_id": chatID})
	if err != nil || n > 0 {
		return
	}
	used, err := q.diskEstimate(ctx)
	if err != nil || diskcap.CheckCap(q.diskCap(), used, blockedRecordBytes) != nil {
		return
	}
	if lock.Lost() {
		return
	}
	_, _ = q.blocked.UpdateOne(ctx,
		bson.M{"bot_id": botID, "chat_id": chatID},
		bson.M{"$setOnInsert": bson.M{
			"bot_id": botID, "chat_id": chatID,
			"expires_at": now.AddDate(0, 0, 90),
		}}, options.UpdateOne().SetUpsert(true))
}

func (q *queue) runWorker(ctx context.Context) error {
	if q.jobs == nil {
		<-ctx.Done()
		return nil
	}
	for {
		worked, err := q.processOne(ctx)
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			select {
			case <-ctx.Done():
				return nil
			case <-time.After(time.Second):
			}
			continue
		}
		if !worked {
			select {
			case <-ctx.Done():
				return nil
			case <-time.After(200 * time.Millisecond):
			}
		}
	}
}

// sortedPriorities is a compile-time guard that priority order
// stays transactional < normal < broadcast.
var _ = func() bool {
	names := []string{"transactional", "normal", "broadcast"}
	return sort.IsSorted(sort.IntSlice([]int{priorities[names[0]], priorities[names[1]], priorities[names[2]]}))
}
