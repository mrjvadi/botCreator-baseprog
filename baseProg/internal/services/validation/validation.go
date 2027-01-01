// Package validation is the self-built signup risk score of
// LAW-BASEPROG-API-06, built locally in wave 1 of the API court
// and not deployed. No provider is bought and no provider key
// exists: email syntax/disposable/role/MX, phone shape and
// operator-maintained IP CIDR signals only. The result is a risk
// score with reasons and an allow/review/challenge decision; a
// single signal never blocks. Raw email, phone and IP are never
// stored or logged: cache and appeal records carry hashes only.
package validation

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"

	"baseprog/internal/core"
	platformconfig "baseprog/internal/platform/config"
	"baseprog/internal/platform/diskcap"
	"baseprog/internal/platform/unitquota"
)

type Config struct {
	platformconfig.ValidationConfig
	Redis *redis.Client
	Mongo *mongo.Database
	// LookupMX is injectable for tests; nil uses net.LookupMX.
	LookupMX func(ctx context.Context, domain string) ([]*net.MX, error)
}

type Service struct {
	cfg      platformconfig.ValidationConfig
	quota    *unitquota.Quota
	redis    *redis.Client
	appeals  *mongo.Collection
	lookupMX func(ctx context.Context, domain string) ([]*net.MX, error)
	vpn      []*net.IPNet
	proxy    []*net.IPNet
	dc       []*net.IPNet
	now      func() time.Time
}

func parseNets(list []string) []*net.IPNet {
	var out []*net.IPNet
	for _, s := range list {
		if _, n, err := net.ParseCIDR(s); err == nil {
			out = append(out, n)
		}
	}
	return out
}

func New(cfg Config) *Service {
	// Defense in depth behind config validation (round 2):
	// MXTimeout is capped at 10s and CacheTTL at 1h.
	if cfg.MXTimeout <= 0 || cfg.MXTimeout > 10*time.Second {
		cfg.MXTimeout = 2 * time.Second
	}
	if cfg.CacheTTL < 0 {
		cfg.CacheTTL = 0
	}
	if cfg.CacheTTL > time.Hour {
		cfg.CacheTTL = time.Hour
	}
	s := &Service{
		cfg: cfg.ValidationConfig, quota: unitquota.New(cfg.Redis),
		redis: cfg.Redis, now: time.Now,
		vpn: parseNets(cfg.VPNNetworks), proxy: parseNets(cfg.ProxyNetworks),
		dc: parseNets(cfg.DatacenterNetworks),
	}
	s.lookupMX = cfg.LookupMX
	if s.lookupMX == nil {
		s.lookupMX = func(ctx context.Context, domain string) ([]*net.MX, error) {
			var r net.Resolver
			return r.LookupMX(ctx, domain)
		}
	}
	if cfg.Mongo != nil {
		s.appeals = cfg.Mongo.Collection("validation_appeals")
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		retention := int32(cfg.AppealRetentionDays)
		if retention <= 0 {
			retention = 90
		}
		_, _ = s.appeals.Indexes().CreateMany(ctx, []mongo.IndexModel{
			{Keys: bson.D{{Key: "appeal_id", Value: 1}}, Options: options.Index().SetUnique(true)},
			{Keys: bson.D{{Key: "owner_instance", Value: 1}, {Key: "created_at", Value: -1}}},
			{Keys: bson.D{{Key: "expires_at", Value: 1}}, Options: options.Index().SetExpireAfterSeconds(0)},
		})
	}
	return s
}

func (s *Service) Name() string    { return "validation" }
func (s *Service) Version() string { return "v1" }
func (s *Service) Agents() []core.Agent {
	return nil
}

func (s *Service) Endpoints() []core.Endpoint {
	return []core.Endpoint{
		{Name: "risk", Handler: s.risk},
		{Name: "appeal", Handler: s.appeal},
		{Name: "appeal-status", Handler: s.appealStatus},
	}
}

func hashOf(parts ...string) string {
	sum := sha256.Sum256([]byte(strings.Join(parts, "\x00")))
	return hex.EncodeToString(sum[:])
}

func callerInstance(ctx context.Context) (string, core.Caller, error) {
	caller, _ := core.CallerFromContext(ctx)
	inst, ok := unitquota.OwnerInstance(caller)
	if !ok {
		return "", caller, &core.CodedError{Code: "identity_required", Status: 401}
	}
	return inst, caller, nil
}

// disposableDomains is our own maintained starter list. It is a
// signal only, never a block by itself.
var disposableDomains = map[string]bool{
	"mailinator.com": true, "tempmail.com": true, "10minutemail.com": true,
	"guerrillamail.com": true, "yopmail.com": true, "throwawaymail.com": true,
	"getnada.com": true, "temp-mail.org": true, "fakeinbox.com": true,
	"sharklasers.com": true, "dispostable.com": true, "maildrop.cc": true,
}

// isDisposableDomain matches a disposable domain and any of
// its subdomains (round 2).
func isDisposableDomain(domain string) bool {
	for d := range disposableDomains {
		if domain == d || strings.HasSuffix(domain, "."+d) {
			return true
		}
	}
	return false
}

var roleLocals = map[string]bool{
	"admin": true, "administrator": true, "postmaster": true, "webmaster": true,
	"noreply": true, "no-reply": true, "support": true, "info": true,
	"sales": true, "abuse": true, "root": true,
}

type signal struct {
	Name   string `json:"name"`
	Points int    `json:"points"`
	Detail string `json:"detail"`
}

type riskRequest struct {
	Email string `json:"email"`
	Phone string `json:"phone"`
	IP    string `json:"ip"`
}

type riskResponse struct {
	Score             int      `json:"score"`
	Decision          string   `json:"decision"` // allow|review|challenge
	Signals           []signal `json:"signals"`
	SingleSignalBlock bool     `json:"single_signal_block"`
	AppealAvailable   bool     `json:"appeal_available"`
	Cached            bool     `json:"cached"`
}

func validEmailShape(email string) (local, domain string, ok bool) {
	if len(email) < 3 || len(email) > 254 || strings.Count(email, "@") != 1 {
		return "", "", false
	}
	local, domain, _ = strings.Cut(email, "@")
	if local == "" || len(local) > 64 || strings.HasPrefix(local, ".") ||
		strings.HasSuffix(local, ".") || strings.Contains(local, "..") {
		return "", "", false
	}
	// No whitespace or control characters anywhere, and the
	// local part is a plain atom set (round 2: a space in the
	// local part is invalid syntax, not a clean address).
	for _, r := range local {
		if !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' ||
			strings.ContainsRune("!#$%&'*+-/=?^_`{|}~.", r)) {
			return "", "", false
		}
	}
	if !strings.Contains(domain, ".") || strings.HasSuffix(domain, ".") {
		return "", "", false
	}
	for _, label := range strings.Split(domain, ".") {
		if label == "" || len(label) > 63 ||
			strings.HasPrefix(label, "-") || strings.HasSuffix(label, "-") {
			return "", "", false
		}
		for _, r := range label {
			if !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '-') {
				return "", "", false
			}
		}
	}
	tld := domain[strings.LastIndex(domain, ".")+1:]
	if len(tld) < 2 {
		return "", "", false
	}
	return local, domain, true
}

func phoneShape(phone string) (valid, iranian bool) {
	var b strings.Builder
	for i, r := range phone {
		if r >= '۰' && r <= '۹' {
			r = '0' + (r - '۰')
		}
		switch {
		case r >= '0' && r <= '9':
			b.WriteRune(r)
		case r == '+' && i == 0:
			b.WriteRune(r)
		case r == ' ' || r == '-' || r == '(' || r == ')':
			// separator
		default:
			return false, false
		}
	}
	d := b.String()
	iranian = strings.HasPrefix(d, "+989") && len(d) == 13 ||
		strings.HasPrefix(d, "09") && len(d) == 11 ||
		strings.HasPrefix(d, "989") && len(d) == 12
	valid = iranian || (strings.HasPrefix(d, "+") && len(d) >= 8 && len(d) <= 16)
	return valid, iranian
}

func inNets(ip net.IP, nets []*net.IPNet) bool {
	for _, n := range nets {
		if n.Contains(ip) {
			return true
		}
	}
	return false
}

func (s *Service) risk(ctx context.Context, req []byte) ([]byte, error) {
	inst, caller, err := callerInstance(ctx)
	if err != nil {
		return nil, err
	}
	var in riskRequest
	dec := json.NewDecoder(strings.NewReader(string(req)))
	dec.DisallowUnknownFields()
	if len(req) == 0 || dec.Decode(&in) != nil {
		return nil, fmt.Errorf("%w: invalid request", core.ErrBadRequest)
	}
	in.Email = strings.ToLower(strings.TrimSpace(in.Email))
	in.Phone = strings.TrimSpace(in.Phone)
	in.IP = strings.TrimSpace(in.IP)
	if in.Email == "" && in.Phone == "" && in.IP == "" {
		return nil, fmt.Errorf("%w: at least one of email, phone, ip is required", core.ErrBadRequest)
	}
	if len(in.Email) > 254 || len(in.Phone) > 32 || len(in.IP) > 64 {
		return nil, fmt.Errorf("%w: field too long", core.ErrBadRequest)
	}
	if _, err := s.quota.Reserve(ctx, "validation", caller, 1, s.cfg.DailyUnitCap); err != nil {
		return nil, unitquota.Coded(err)
	}
	// Short-TTL cache keyed by hash of owner instance + inputs:
	// no raw email/phone/IP in the key or the value.
	cacheKey := ""
	if s.redis != nil && s.cfg.CacheTTL > 0 {
		cacheKey = "validation:risk:" + hashOf(inst, in.Email, in.Phone, in.IP)
		if raw, err := s.redis.Get(ctx, cacheKey).Bytes(); err == nil {
			var cached riskResponse
			if json.Unmarshal(raw, &cached) == nil {
				cached.Cached = true
				return json.Marshal(cached)
			}
		}
	}
	resp := riskResponse{Signals: []signal{}, AppealAvailable: true}
	add := func(name string, points int, detail string) {
		resp.Signals = append(resp.Signals, signal{Name: name, Points: points, Detail: detail})
		resp.Score += points
	}
	if in.Email != "" {
		local, domain, ok := validEmailShape(in.Email)
		if !ok {
			add("email_syntax_invalid", 60, "email address shape is invalid")
		} else {
			if isDisposableDomain(domain) {
				add("email_disposable_domain", 45, "domain is on the maintained disposable list")
			}
			if roleLocals[local] {
				add("email_role_account", 15, "local part is a role account")
			}
			if strings.Contains(local, "+") {
				add("email_plus_addressing", 5, "plus addressing in local part")
			}
			if s.cfg.MXLookupEnabled {
				mctx, cancel := context.WithTimeout(ctx, s.cfg.MXTimeout)
				mx, merr := s.lookupMX(mctx, domain)
				cancel()
				switch {
				case merr != nil:
					add("email_mx_unknown", 10, "MX lookup did not answer; treated as unknown, not invalid")
				case len(mx) == 0:
					add("email_mx_missing", 40, "domain publishes no MX record")
				}
			}
		}
	}
	if in.Phone != "" {
		valid, _ := phoneShape(in.Phone)
		if !valid {
			add("phone_shape_invalid", 50, "phone number shape is invalid")
		}
	}
	if in.IP != "" {
		ip := net.ParseIP(in.IP)
		if ip == nil {
			add("ip_invalid", 50, "ip address does not parse")
		} else {
			if ip.IsPrivate() || ip.IsLoopback() || ip.IsLinkLocalUnicast() || ip.IsUnspecified() {
				add("ip_non_public", 30, "ip is private, loopback or link-local")
			}
			// Own CIDR signals only. An empty operator list means
			// the signal is unknown and adds no points and no claim.
			if len(s.vpn) > 0 && inNets(ip, s.vpn) {
				add("ip_vpn_network", 25, "ip is inside an operator-listed VPN network")
			}
			if len(s.proxy) > 0 && inNets(ip, s.proxy) {
				add("ip_proxy_network", 25, "ip is inside an operator-listed proxy network")
			}
			if len(s.dc) > 0 && inNets(ip, s.dc) {
				add("ip_datacenter_network", 20, "ip is inside an operator-listed datacenter network")
			}
			if len(s.vpn) == 0 || len(s.proxy) == 0 || len(s.dc) == 0 {
				// Explicit unknown (round 2): an empty operator
				// CIDR list means that signal was not checked,
				// never a claim the IP is clean. Zero points.
				add("ip_signal_unknown", 0, "operator CIDR list empty for at least one ip signal; treated as unknown, not clean")
			}
		}
	}
	if resp.Score > 100 {
		resp.Score = 100
	}
	switch {
	case resp.Score >= 70:
		resp.Decision = "challenge"
	case resp.Score >= 35:
		resp.Decision = "review"
	default:
		resp.Decision = "allow"
	}
	resp.SingleSignalBlock = false
	out, err := json.Marshal(resp)
	if err != nil {
		return nil, err
	}
	if cacheKey != "" {
		_ = s.redis.Set(ctx, cacheKey, out, s.cfg.CacheTTL).Err()
	}
	return out, nil
}

// --- appeal: hashed record, owner-scoped, TTL retention ---

type appealRequest struct {
	SubjectHash string `json:"subject_hash"` // hash the consumer computed, or empty
	Reason      string `json:"reason"`
}

type appealDoc struct {
	AppealID      string    `bson:"appeal_id"`
	OwnerInstance string    `bson:"owner_instance"`
	SubjectHash   string    `bson:"subject_hash"`
	ReasonHash    string    `bson:"reason_hash"`
	Status        string    `bson:"status"`
	CreatedAt     time.Time `bson:"created_at"`
	ExpiresAt     time.Time `bson:"expires_at"`
}

const maxAppealsPerOwner = 10000
const appealRecordBytes = 512

func (s *Service) appeal(ctx context.Context, req []byte) ([]byte, error) {
	inst, caller, err := callerInstance(ctx)
	if err != nil {
		return nil, err
	}
	var in appealRequest
	dec := json.NewDecoder(strings.NewReader(string(req)))
	dec.DisallowUnknownFields()
	if len(req) == 0 || dec.Decode(&in) != nil || strings.TrimSpace(in.Reason) == "" || len(in.Reason) > 2000 {
		return nil, fmt.Errorf("%w: reason is required (max 2000 chars)", core.ErrBadRequest)
	}
	if s.appeals == nil {
		return nil, &core.CodedError{Code: "store_unavailable", Status: 503}
	}
	if _, err := s.quota.Reserve(ctx, "validation", caller, 1, s.cfg.DailyUnitCap); err != nil {
		return nil, unitquota.Coded(err)
	}
	count, err := s.appeals.CountDocuments(ctx, bson.M{"owner_instance": inst})
	if err != nil {
		return nil, &core.CodedError{Code: "store_unavailable", Status: 503}
	}
	if count >= maxAppealsPerOwner {
		return nil, &core.CodedError{Code: "appeal_cap_exceeded", Status: 429}
	}
	total, err := s.appeals.CountDocuments(ctx, bson.M{})
	if err != nil {
		return nil, &core.CodedError{Code: "store_unavailable", Status: 503}
	}
	if err := diskcap.Check(total*appealRecordBytes, appealRecordBytes); err != nil {
		return nil, &core.CodedError{Code: "disk_cap_exceeded", Status: 507}
	}
	raw := make([]byte, 12)
	if _, err := rand.Read(raw); err != nil {
		return nil, err
	}
	now := s.now().UTC()
	retention := s.cfg.AppealRetentionDays
	if retention <= 0 {
		retention = 90
	}
	doc := appealDoc{
		AppealID:      hex.EncodeToString(raw),
		OwnerInstance: inst,
		SubjectHash:   hashOf(in.SubjectHash),
		ReasonHash:    hashOf(in.Reason),
		Status:        "received",
		CreatedAt:     now,
		ExpiresAt:     now.AddDate(0, 0, retention),
	}
	if _, err := s.appeals.InsertOne(ctx, doc); err != nil {
		return nil, &core.CodedError{Code: "store_unavailable", Status: 503}
	}
	return json.Marshal(map[string]any{
		"appeal_id": doc.AppealID, "status": doc.Status,
		"expires_at": doc.ExpiresAt.Format(time.RFC3339),
	})
}

func (s *Service) appealStatus(ctx context.Context, req []byte) ([]byte, error) {
	inst, _, err := callerInstance(ctx)
	if err != nil {
		return nil, err
	}
	var in struct {
		AppealID string `json:"appeal_id"`
	}
	dec := json.NewDecoder(strings.NewReader(string(req)))
	dec.DisallowUnknownFields()
	if len(req) == 0 || dec.Decode(&in) != nil || in.AppealID == "" {
		return nil, fmt.Errorf("%w: appeal_id is required", core.ErrBadRequest)
	}
	if s.appeals == nil {
		return nil, &core.CodedError{Code: "store_unavailable", Status: 503}
	}
	var doc appealDoc
	err = s.appeals.FindOne(ctx, bson.M{"appeal_id": in.AppealID, "owner_instance": inst}).Decode(&doc)
	if err == mongo.ErrNoDocuments {
		return nil, core.ErrNotFound
	}
	if err != nil {
		return nil, &core.CodedError{Code: "store_unavailable", Status: 503}
	}
	return json.Marshal(map[string]any{
		"appeal_id": doc.AppealID, "status": doc.Status,
		"created_at": doc.CreatedAt.Format(time.RFC3339),
		"expires_at": doc.ExpiresAt.Format(time.RFC3339),
	})
}
