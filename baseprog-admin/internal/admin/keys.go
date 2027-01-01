package admin

import (
	"encoding/json"
	"errors"
	"time"
)

// KeyRecord mirrors baseProg's apikeys.Record admin-safe view
// (LAW-BASEPROG-ADMIN-09): masked + hash id + owner/scopes/quota/status.
// There is deliberately no field that can carry a full key value.
type KeyRecord struct {
	KeyID          string    `json:"key_id"`
	Masked         string    `json:"masked"`
	Owner          string    `json:"owner"`
	Scopes         []string  `json:"scopes"`
	Plan           string    `json:"plan"`
	QuotaPerMinute int       `json:"quota_per_minute"`
	Enabled        bool      `json:"enabled"`
	Status         string    `json:"status"`
	Version        int       `json:"version"`
	CreatedAt      time.Time `json:"created_at"`
	LastUsedAt     time.Time `json:"last_used_at,omitempty"`
	LegacyUntil    time.Time `json:"legacy_until,omitempty"`
}

// KeyRequest is a create/rotate/migrate request. A new customer key
// is server-generated only (AUTH-05 round 5): Key/NewKey must be
// empty and any manual value is rejected explicitly, never sent.
// LegacyKey is the existing migration source. Responses contain
// KeyRecord (masked) plus the one-time generated_key only.
type KeyRequest struct {
	Key         string   `json:"key,omitempty"`
	NewKey      string   `json:"new_key,omitempty"`
	LegacyKey   string   `json:"legacy_key,omitempty"`
	KeyID       string   `json:"key_id,omitempty"`
	Owner       string   `json:"owner,omitempty"`
	Plan        string   `json:"plan,omitempty"`
	Scopes      []string `json:"scopes,omitempty"`
	LegacyUntil int64    `json:"legacy_until,omitempty"`
	// Reason/Confirm carry the operator consequence confirmation
	// downstream into the audit record for revoke/close-legacy
	// (round 2); they are never part of a create/rotate/migrate.
	Reason  string `json:"reason,omitempty"`
	Confirm bool   `json:"confirm,omitempty"`
}

const keysRequestTimeout = 4 * time.Second

// ListKeys fetches one capped page (server cap 200) plus total.
func (c *Client) ListKeys(operator, role string) ([]KeyRecord, bool, int, error) {
	msg, err := c.requestAs("admin.keys.list", []byte(`{"limit":200,"offset":0}`), operator, role)
	if err != nil {
		return nil, false, 0, err
	}
	var res struct {
		Keys         []KeyRecord `json:"keys"`
		Total        int         `json:"total"`
		LegacyClosed bool        `json:"legacy_closed"`
		Error        string      `json:"error"`
	}
	if err := json.Unmarshal(msg.Data, &res); err != nil {
		return nil, false, 0, err
	}
	if res.Error != "" {
		return nil, false, 0, errors.New(res.Error)
	}
	if res.Keys == nil {
		res.Keys = []KeyRecord{}
	}
	if res.Total == 0 {
		res.Total = len(res.Keys)
	}
	return res.Keys, res.LegacyClosed, res.Total, nil
}

// keyOp returns the masked record and the server-generated value
// for one-time delivery to the operator (AUTH-05). It is never
// stored or listed.
func (c *Client) keyOp(operator, role, subject string, req KeyRequest) (KeyRecord, string, error) {
	payload, err := json.Marshal(req)
	if err != nil {
		return KeyRecord{}, "", err
	}
	msg, err := c.requestAs(subject, payload, operator, role)
	if err != nil {
		return KeyRecord{}, "", err
	}
	var res struct {
		Key          KeyRecord `json:"key"`
		GeneratedKey string    `json:"generated_key"`
		Error        string    `json:"error"`
		OperationID  string    `json:"operation_id"`
		KeyID        string    `json:"key_id"`
		Recoverable  bool      `json:"recoverable"`
	}
	if err := json.Unmarshal(msg.Data, &res); err != nil {
		return KeyRecord{}, "", err
	}
	if res.Error != "" {
		if res.Recoverable {
			return KeyRecord{}, "", errors.New(res.Error + " (recoverable: operation_id=" + res.OperationID + " key_id=" + res.KeyID + "; find and revoke it from the key list)")
		}
		return KeyRecord{}, "", errors.New(res.Error)
	}
	return res.Key, res.GeneratedKey, nil
}

// ErrManualKeyForbidden mirrors baseProg's explicit rejection.
var ErrManualKeyForbidden = errors.New("apikeys: manual customer key is forbidden; server-generated key only; کلید فقط سروری تولید می‌شود")

func (c *Client) CreateKey(operator, role string, req KeyRequest) (KeyRecord, string, error) {
	if req.Key != "" || req.NewKey != "" {
		return KeyRecord{}, "", ErrManualKeyForbidden
	}
	return c.keyOp(operator, role, "admin.keys.create", req)
}
func (c *Client) RevokeKey(operator, role, keyID, reason string) (KeyRecord, error) {
	rec, _, err := c.keyOp(operator, role, "admin.keys.revoke",
		KeyRequest{KeyID: keyID, Reason: reason, Confirm: true})
	return rec, err
}
func (c *Client) RotateKey(operator, role string, req KeyRequest) (KeyRecord, string, error) {
	if req.Key != "" || req.NewKey != "" {
		return KeyRecord{}, "", ErrManualKeyForbidden
	}
	return c.keyOp(operator, role, "admin.keys.rotate", req)
}
func (c *Client) MigrateKey(operator, role string, req KeyRequest) (KeyRecord, string, error) {
	if req.Key != "" || req.NewKey != "" {
		return KeyRecord{}, "", ErrManualKeyForbidden
	}
	return c.keyOp(operator, role, "admin.keys.migrate", req)
}
func (c *Client) CloseLegacy(operator, role, reason string) (int, error) {
	payload, err := json.Marshal(map[string]any{"reason": reason, "confirm": true})
	if err != nil {
		return 0, err
	}
	msg, err := c.requestAs("admin.keys.close-legacy", payload, operator, role)
	if err != nil {
		return 0, err
	}
	var res struct {
		ClosedRecords int    `json:"closed_records"`
		Error         string `json:"error"`
	}
	if err := json.Unmarshal(msg.Data, &res); err != nil {
		return 0, err
	}
	if res.Error != "" {
		return 0, errors.New(res.Error)
	}
	return res.ClosedRecords, nil
}
