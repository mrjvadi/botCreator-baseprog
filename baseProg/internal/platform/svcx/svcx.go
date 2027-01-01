// Package svcx holds the small shared contracts every catalog service
// uses exactly once (D2-P2-14, E2-P2-14): flex JSON numbers, the
// error-returning Publisher contract, provider-set parsing and a
// bounded singleflight for cache misses. Services alias these types;
// no parallel copy stays in a service package.
package svcx

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"sync"
)

// Publisher announces an event and reports failure to the caller: a
// lost publish is visible and retryable, never silently swallowed.
type Publisher func(subject string, data []byte) error

// FlexInt decodes a JSON number or a numeric string as an int — HTTP
// GET requests fold query params into the request body as strings,
// while NATS/direct JSON callers send a real number.
type FlexInt int

func (n *FlexInt) UnmarshalJSON(b []byte) error {
	s := string(b)
	if s == "null" {
		*n = 0
		return nil
	}
	if len(s) >= 2 && s[0] == '"' {
		unq, err := strconv.Unquote(s)
		if err != nil {
			return fmt.Errorf("flexInt: %q is not a number", s)
		}
		s = unq
	}
	if s == "" {
		*n = 0
		return nil
	}
	v, err := strconv.Atoi(s)
	if err != nil {
		return fmt.Errorf("flexInt: %q is not a number: %w", s, err)
	}
	*n = FlexInt(v)
	return nil
}

// FlexBool decodes a JSON bool or a "true"/"false" string.
type FlexBool bool

func (b *FlexBool) UnmarshalJSON(data []byte) error {
	s := strings.Trim(string(data), `"`)
	if s == "null" || s == "" {
		*b = false
		return nil
	}
	v, err := strconv.ParseBool(s)
	if err != nil {
		return fmt.Errorf("flexBool: %q is not a boolean: %w", s, err)
	}
	*b = FlexBool(v)
	return nil
}

// ProviderSet parses a comma-separated provider list into a set of
// lower-cased names.
func ProviderSet(raw string) map[string]bool {
	out := make(map[string]bool)
	for _, name := range strings.Split(raw, ",") {
		if name = strings.ToLower(strings.TrimSpace(name)); name != "" {
			out[name] = true
		}
	}
	return out
}

// Flight bounds cache-miss stampede (E2-P2-04): concurrent calls with
// the same key run fn once and share its result.
type Flight struct {
	mu    sync.Mutex
	calls map[string]*flightCall
}

type flightCall struct {
	done chan struct{}
	val  any
	err  error
}

func (f *Flight) Do(ctx context.Context, key string, fn func() (any, error)) (any, error) {
	f.mu.Lock()
	if f.calls == nil {
		f.calls = make(map[string]*flightCall)
	}
	if c, ok := f.calls[key]; ok {
		f.mu.Unlock()
		select {
		case <-c.done:
			return c.val, c.err
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	c := &flightCall{done: make(chan struct{})}
	f.calls[key] = c
	f.mu.Unlock()
	// A panicking leader must never lock the key or its waiters
	// (round-2 amendment): the panic becomes an error for the
	// leader and every waiter, the key is freed first, and a later
	// call with the same key runs fresh.
	func() {
		defer func() {
			if r := recover(); r != nil {
				c.val, c.err = nil, fmt.Errorf("svcx: flight %q panicked: %v", key, r)
			}
		}()
		c.val, c.err = fn()
	}()
	f.mu.Lock()
	delete(f.calls, key)
	f.mu.Unlock()
	close(c.done)
	return c.val, c.err
}
