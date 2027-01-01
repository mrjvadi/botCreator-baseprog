package jokes

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
	"time"
)

const maxCorpusBytes = 10 << 20

// corpusFile is the on-disk shape of data/jokes/fa.json (and any other
// operator-supplied corpus file): one shared license/attribution for the
// whole file, per plan 009's requirement that Persian content "must be
// original, permissively licensed, or supplied by the operator with
// provenance metadata" — recorded once here rather than per item.
type corpusFile struct {
	Language    string       `json:"language"`
	License     string       `json:"license"`
	Attribution string       `json:"attribution"`
	Jokes       []corpusItem `json:"jokes"`
}

type corpusItem struct {
	Text     string `json:"text,omitempty"`
	Setup    string `json:"setup,omitempty"`
	Delivery string `json:"delivery,omitempty"`
	Category string `json:"category"`
	Safe     *bool  `json:"safe,omitempty"` // nil defaults to true
}

// corpusProvider serves a local, explicitly-licensed corpus file as a
// jokeFetcher. It re-reads the file every cycle (cheap — these files are
// small), so curating data/jokes/fa.json by hand takes effect within one
// JOKES_FETCH_INTERVAL, no restart required.
type corpusProvider struct {
	path string
}

func (p *corpusProvider) Name() string { return "corpus:" + p.path }

func (p *corpusProvider) FetchAll(ctx context.Context) (map[string]Joke, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	f, err := os.Open(p.path)
	if err != nil {
		return nil, fmt.Errorf("jokes corpus %q: %w", p.path, err)
	}
	defer f.Close()
	raw, err := io.ReadAll(io.LimitReader(f, maxCorpusBytes+1))
	if err != nil {
		return nil, fmt.Errorf("jokes corpus %q: %w", p.path, err)
	}
	if len(raw) > maxCorpusBytes {
		return nil, fmt.Errorf("jokes corpus %q: file too large", p.path)
	}
	var file corpusFile
	if err := json.Unmarshal(raw, &file); err != nil {
		return nil, fmt.Errorf("jokes corpus %q: decode: %w", p.path, err)
	}
	if strings.TrimSpace(file.Language) == "" || strings.TrimSpace(file.License) == "" {
		return nil, fmt.Errorf("jokes corpus %q: missing language/license", p.path)
	}

	now := time.Now().UTC()
	out := make(map[string]Joke, len(file.Jokes))
	for _, item := range file.Jokes {
		category := strings.ToLower(strings.TrimSpace(item.Category))
		if category == "" {
			category = "general"
		}
		safe := true
		if item.Safe != nil {
			safe = *item.Safe
		}
		text, setup, delivery := strings.TrimSpace(item.Text), strings.TrimSpace(item.Setup), strings.TrimSpace(item.Delivery)
		if text != "" {
			setup, delivery = "", ""
		}
		var id string
		switch {
		case text != "":
			id = contentID(file.Language, text)
		case setup != "" && delivery != "":
			id = contentID(file.Language, setup, delivery)
		default:
			continue // empty record — silently skipped, not stored
		}
		putJoke(out, Joke{
			ID: id, Text: text, Setup: setup, Delivery: delivery,
			Language: strings.ToLower(strings.TrimSpace(file.Language)), Category: category, Safe: safe,
			Source: "corpus", License: strings.TrimSpace(file.License), Attribution: strings.TrimSpace(file.Attribution), UpdatedAt: now,
		})
	}
	return out, nil
}
