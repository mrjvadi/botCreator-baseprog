package admin

import (
	"encoding/json"
	"errors"
	"time"
)

// KeyRecord mirrors baseProg's internal/platform/apikeys.Record — this
// package can't import that type (no baseProg Go import at all, see the
// package doc comment), so it's a structurally-matching copy, just for
// the JSON shape admin.keys.list replies with.
type KeyRecord struct {
	Key       string    `json:"key"`
	Plan      string    `json:"plan"`
	Enabled   bool      `json:"enabled"`
	CreatedAt time.Time `json:"created_at"`
}

const keysRequestTimeout = 4 * time.Second

// ListKeys/CreateKey/RevokeKey call cmd/server's admin.keys.* NATS
// request-reply subjects — unlike Trigger/Pause/Resume these need a real
// reply (a create/revoke either succeeded or it didn't, and the operator
// needs to know which), so these use Request, not Publish.
func (c *Client) ListKeys() ([]KeyRecord, error) {
	msg, err := c.NC.Request("admin.keys.list", []byte("{}"), keysRequestTimeout)
	if err != nil {
		return nil, err
	}
	var res struct {
		Keys  []KeyRecord `json:"keys"`
		Error string      `json:"error"`
	}
	if err := json.Unmarshal(msg.Data, &res); err != nil {
		return nil, err
	}
	if res.Error != "" {
		return nil, errors.New(res.Error)
	}
	return res.Keys, nil
}

func (c *Client) CreateKey(key, plan string) error {
	payload, err := json.Marshal(map[string]string{"key": key, "plan": plan})
	if err != nil {
		return err
	}
	return c.requestOK("admin.keys.create", payload)
}

func (c *Client) RevokeKey(key string) error {
	payload, err := json.Marshal(map[string]string{"key": key})
	if err != nil {
		return err
	}
	return c.requestOK("admin.keys.revoke", payload)
}

// requestOK sends payload and treats any {"error":"..."} reply as a Go
// error — the shared shape of CreateKey/RevokeKey's replies.
func (c *Client) requestOK(subject string, payload []byte) error {
	msg, err := c.NC.Request(subject, payload, keysRequestTimeout)
	if err != nil {
		return err
	}
	var res struct {
		Error string `json:"error"`
	}
	if err := json.Unmarshal(msg.Data, &res); err != nil {
		return err
	}
	if res.Error != "" {
		return errors.New(res.Error)
	}
	return nil
}
