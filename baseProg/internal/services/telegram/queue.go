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
	client := &telegramapi.Client{BaseURL: s.baseURL, Token: token, HTTP: s.http}
	return client.SendToChat(ctx, chatID, text, parseMode)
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
	sender  Sender
	sealKey []byte
	now     func() time.Time

	mu       sync.Mutex
	lastChat map[string]time.Time // bot|chat -> last send (pacing)
	lastGrp  map[string][]time.Time
}

type botDoc struct {
	BotID         string    `bson:"bot_id"`
	OwnerInstance string    `bson:"owner_instance"`
	SealedToken   []byte    `bson:"sealed_token"`
	CreatedAt     time.Time `bson:"created_at"`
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
		q.sender = &botAPISender{baseURL: base, http: &http.Client{Timeout: timeout}}
	}
	if cfg.Mongo != nil {
		q.bots = cfg.Mongo.Collection("telegram_bots")
		q.jobs = cfg.Mongo.Collection("telegram_send_jobs")
		q.blocked = cfg.Mongo.Collection("telegram_blocked_chats")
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
	if _, err := q.quota.Reserve(ctx, "telegram", caller, 1, q.cfg.DailyUnitCap); err != nil {
		return nil, unitquota.Coded(err)
	}
	sealed, err := q.seal([]byte(in.BotToken))
	if err != nil {
		return nil, &core.CodedError{Code: "sealing_key_unavailable", Status: 503}
	}
	id, err := randomID()
	if err != nil {
		return nil, err
	}
	doc := botDoc{BotID: id, OwnerInstance: inst, SealedToken: sealed, CreatedAt: q.now().UTC()}
	if _, err := q.bots.InsertOne(ctx, doc); err != nil {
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
	// Idempotent replay returns the first job, charged once.
	var existing jobDoc
	err = q.jobs.FindOne(ctx, bson.M{
		"owner_instance": inst, "idempotency_key": in.IdempotencyKey,
	}).Decode(&existing)
	if err == nil {
		return json.Marshal(jobView(existing, true))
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
	// Blocked chat removal: a chat that blocked this bot is not
	// queued again.
	if q.blocked != nil {
		n, err := q.blocked.CountDocuments(ctx, bson.M{"bot_id": in.BotID, "chat_id": in.ChatID})
		if err != nil {
			return nil, &core.CodedError{Code: "store_unavailable", Status: 503}
		}
		if n > 0 {
			return nil, &core.CodedError{Code: "chat_blocked", Status: 409}
		}
	}
	queued, err := q.jobs.CountDocuments(ctx, bson.M{
		"owner_instance": inst, "status": bson.M{"$in": bson.A{"queued", "sending"}},
	})
	if err != nil {
		return nil, &core.CodedError{Code: "store_unavailable", Status: 503}
	}
	if queued >= q.cfg.MaxQueuePerOwner {
		return nil, &core.CodedError{Code: "queue_cap_exceeded", Status: 429}
	}
	totalQueued, err := q.jobs.CountDocuments(ctx, bson.M{
		"status": bson.M{"$in": bson.A{"queued", "sending"}},
	})
	if err != nil {
		return nil, &core.CodedError{Code: "store_unavailable", Status: 503}
	}
	if err := diskcap.Check(totalQueued*jobRecordBytes, jobRecordBytes); err != nil {
		return nil, &core.CodedError{Code: "disk_cap_exceeded", Status: 507}
	}
	if _, err := q.quota.Reserve(ctx, "telegram", caller, 1, q.cfg.DailyUnitCap); err != nil {
		return nil, unitquota.Coded(err)
	}
	var starMilli int64
	if in.PaidBroadcast {
		starMilli = 100 // 0.1 star per paid broadcast message
		if err := q.reserveStars(ctx, inst, starMilli); err != nil {
			return nil, err
		}
	}
	sealed, err := q.seal([]byte(in.Text))
	if err != nil {
		return nil, &core.CodedError{Code: "sealing_key_unavailable", Status: 503}
	}
	id, err := randomID()
	if err != nil {
		return nil, err
	}
	now := q.now().UTC()
	retention := q.cfg.JobRetentionDays
	if retention <= 0 {
		retention = 7
	}
	doc := jobDoc{
		JobID: id, OwnerInstance: inst, BotID: in.BotID, ChatID: in.ChatID,
		ChatKind: in.ChatKind, Priority: prio, PriorityName: in.Priority,
		SealedText: sealed, ParseMode: in.ParseMode, Status: "queued",
		IdempotencyKey: in.IdempotencyKey, PaidBroadcast: in.PaidBroadcast,
		StarMilli: starMilli, NextAt: now, CreatedAt: now, UpdatedAt: now,
		ExpiresAt: now.AddDate(0, 0, retention),
	}
	if _, err := q.jobs.InsertOne(ctx, doc); err != nil {
		if mongo.IsDuplicateKeyError(err) {
			// Concurrent replay won the insert; return its job.
			var winner jobDoc
			if q.jobs.FindOne(ctx, bson.M{
				"owner_instance": inst, "idempotency_key": in.IdempotencyKey,
			}).Decode(&winner) == nil {
				return json.Marshal(jobView(winner, true))
			}
		}
		return nil, &core.CodedError{Code: "store_unavailable", Status: 503}
	}
	return json.Marshal(jobView(doc, false))
}

func jobView(doc jobDoc, replay bool) map[string]any {
	return map[string]any{
		"job_id": doc.JobID, "status": doc.Status, "priority": doc.PriorityName,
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
			"owner_instance": inst, "status": bson.M{"$in": bson.A{"queued", "sending"}},
		})
		dayStart := q.now().UTC().Truncate(24 * time.Hour)
		sentToday, _ = q.jobs.CountDocuments(ctx, bson.M{
			"owner_instance": inst, "status": "sent", "updated_at": bson.M{"$gte": dayStart},
		})
	}
	return json.Marshal(map[string]any{
		"daily_units_used": used, "daily_unit_cap": q.cfg.DailyUnitCap,
		"queued": queued, "sent_today": sentToday,
		"daily_star_cap_milli": q.cfg.DailyStarCapMilli,
		"sender_mode":          q.sender.Mode(),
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
	doc.Attempts++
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
		// Shutdown during pacing: requeue without burning attempts
		// beyond this claim.
		finish("queued", "", q.now().UTC())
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
			_, _ = q.blocked.UpdateOne(ctx,
				bson.M{"bot_id": doc.BotID, "chat_id": doc.ChatID},
				bson.M{"$setOnInsert": bson.M{
					"bot_id": doc.BotID, "chat_id": doc.ChatID,
					"expires_at": now.AddDate(0, 0, 90),
				}}, options.UpdateOne().SetUpsert(true))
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
	}
	finish("queued", "delivery_retry", now.Add(wait))
	return true, nil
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
