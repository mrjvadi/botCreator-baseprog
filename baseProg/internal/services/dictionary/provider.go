package dictionary

import (
	"context"
	"errors"
)

// errProviderNotFound means the provider itself has nothing for this exact
// (word, language) pair — a normal, expected outcome (most words don't
// exist in most languages), never treated as a transport-level error by
// callers. It is distinct from other errors (timeouts, malformed
// responses, ...), which callers log and treat as "try the next provider"
// rather than a confirmed absence.
var errProviderNotFound = errors.New("dictionary: not found in provider")

// provider looks up a word's dictionary entries for one exact language.
// Implementations must never substitute a different language's content —
// returning errProviderNotFound when the requested language has no data is
// the only correct outcome then (see the plan's "never silently translate"
// requirement).
type provider interface {
	Name() string
	Lookup(ctx context.Context, wordDisplay, language string) ([]Entry, error)
}
