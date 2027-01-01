// dictionaryapi.dev is the plan's "optional English fallback": it's used
// only when language == "en" and only when the mediawiki provider (or
// whichever provider ran first) found nothing. Its own API mirrors
// Wiktionary content back out under CC BY-SA (the live response includes
// "license":{"name":"CC BY-SA 3.0",...} and "sourceUrls" pointing at
// en.wiktionary.org), so persisting it with that attribution kept intact
// is within its terms the same way this codebase already persists TMDB
// content under TMDB's attribution requirement (see movies/tmdb.go).
package dictionary

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const maxDictionaryAPIResponseBytes = 2 << 20

type dictionaryAPIProvider struct {
	baseURL   string // e.g. https://api.dictionaryapi.dev/api/v2/entries
	userAgent string
	http      *http.Client
	retryBase time.Duration
	attempts  int
}

func (p *dictionaryAPIProvider) Name() string { return "dictionaryapi" }

type dictAPIPhonetic struct {
	Text  string `json:"text"`
	Audio string `json:"audio"`
}
type dictAPIDefinition struct {
	Definition string   `json:"definition"`
	Example    string   `json:"example"`
	Synonyms   []string `json:"synonyms"`
	Antonyms   []string `json:"antonyms"`
}
type dictAPIMeaning struct {
	PartOfSpeech string              `json:"partOfSpeech"`
	Definitions  []dictAPIDefinition `json:"definitions"`
	Synonyms     []string            `json:"synonyms"`
	Antonyms     []string            `json:"antonyms"`
}
type dictAPIEntry struct {
	Word      string            `json:"word"`
	Phonetics []dictAPIPhonetic `json:"phonetics"`
	Meanings  []dictAPIMeaning  `json:"meanings"`
	License   struct {
		Name string `json:"name"`
	} `json:"license"`
	SourceUrls []string `json:"sourceUrls"`
}

// dictionaryapi.dev only documents English ("en" GB/US) — this adapter
// returns errProviderNotFound for anything else rather than guessing at
// the many other locale codes some deployments of the API accept, which
// would risk silently mixing in a different language.
func (p *dictionaryAPIProvider) Lookup(ctx context.Context, wordDisplay, language string) ([]Entry, error) {
	if !strings.EqualFold(language, "en") {
		return nil, errProviderNotFound
	}
	target := strings.TrimRight(p.baseURL, "/") + "/en/" + url.PathEscape(wordDisplay)
	body, err := p.getJSON(ctx, target)
	if err != nil {
		if errors.Is(err, errHTTPNotFound) {
			return nil, errProviderNotFound
		}
		return nil, err
	}
	var raw []dictAPIEntry
	if err := json.Unmarshal(body, &raw); err != nil {
		return nil, fmt.Errorf("dictionaryapi: decode: %w", err)
	}
	if len(raw) == 0 {
		return nil, errProviderNotFound
	}

	var pronunciations []Pronunciation
	seenPron := make(map[string]bool)
	var sourceURLs []string
	license := "CC BY-SA 3.0"
	byPOS := make(map[string]*Entry)
	var order []string
	wordKey := strings.ToLower(wordDisplay)

	for _, item := range raw {
		if item.License.Name != "" {
			license = item.License.Name
		}
		sourceURLs = append(sourceURLs, item.SourceUrls...)
		for _, ph := range item.Phonetics {
			text, audio := sanitizePlainText(ph.Text), validProviderURL(ph.Audio)
			if text == "" && audio == "" {
				continue
			}
			key := text + "|" + audio
			if seenPron[key] {
				continue
			}
			seenPron[key] = true
			if len(pronunciations) < maxPron {
				pronunciations = append(pronunciations, Pronunciation{Text: text, Audio: audio})
			}
		}
		for _, meaning := range item.Meanings {
			pos := strings.ToLower(strings.TrimSpace(meaning.PartOfSpeech))
			e, ok := byPOS[pos]
			if !ok {
				e = &Entry{Word: wordDisplay, WordKey: wordKey, Language: "en", PartOfSpeech: pos, Source: p.Name()}
				byPOS[pos] = e
				order = append(order, pos)
			}
			var defs, examples, related []string
			for _, d := range meaning.Definitions {
				defs = append(defs, d.Definition)
				if d.Example != "" {
					examples = append(examples, d.Example)
				}
				related = append(related, d.Synonyms...)
				related = append(related, d.Antonyms...)
			}
			related = append(related, meaning.Synonyms...)
			related = append(related, meaning.Antonyms...)
			e.Definitions = append(e.Definitions, sanitizeList(defs, maxDefs)...)
			e.Examples = append(e.Examples, sanitizeList(examples, maxExamples)...)
			e.Related = append(e.Related, sanitizeList(related, maxRelated)...)
		}
	}

	sourceURL := ""
	for _, candidate := range sourceURLs {
		if valid := validProviderURL(candidate); valid != "" {
			sourceURL = valid
			break
		}
	}
	attribution := "dictionaryapi.dev"
	if sourceURL != "" {
		attribution = fmt.Sprintf("dictionaryapi.dev, source: %s", sourceURL)
	}
	var entries []Entry
	for _, pos := range order {
		e := byPOS[pos]
		e.Definitions = capStrings(dedupeStrings(e.Definitions), maxDefs)
		if len(e.Definitions) == 0 {
			continue
		}
		e.Examples = capStrings(dedupeStrings(e.Examples), maxExamples)
		e.Related = capStrings(dedupeStrings(e.Related), maxRelated)
		e.Pronunciations = pronunciations
		e.License = license
		e.Attribution = attribution
		e.SourceURL = sourceURL
		e.ID = entryID(e.Source, e.Language, e.WordKey, e.PartOfSpeech)
		entries = append(entries, *e)
	}
	if len(entries) == 0 {
		return nil, errProviderNotFound
	}
	return entries, nil
}

func dedupeStrings(in []string) []string {
	seen := make(map[string]bool, len(in))
	out := make([]string, 0, len(in))
	for _, s := range in {
		if s == "" || seen[s] {
			continue
		}
		seen[s] = true
		out = append(out, s)
	}
	return out
}
func capStrings(in []string, max int) []string {
	if max > 0 && len(in) > max {
		return in[:max]
	}
	return in
}

func (p *dictionaryAPIProvider) getJSON(ctx context.Context, target string) ([]byte, error) {
	var lastErr error
	for attempt := 0; attempt < p.maxAttempts(); attempt++ {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
		if err != nil {
			return nil, fmt.Errorf("dictionaryapi: invalid request")
		}
		req.Header.Set("User-Agent", p.userAgent)
		req.Header.Set("Accept", "application/json")
		resp, doErr := p.http.Do(req)
		if doErr != nil {
			lastErr = fmt.Errorf("dictionaryapi: request failed")
		} else {
			body, readErr := io.ReadAll(io.LimitReader(resp.Body, maxDictionaryAPIResponseBytes+1))
			resp.Body.Close()
			if readErr != nil {
				return nil, readErr
			}
			if len(body) > maxDictionaryAPIResponseBytes {
				return nil, errors.New("dictionaryapi: response too large")
			}
			if resp.StatusCode == http.StatusNotFound {
				return nil, errHTTPNotFound
			}
			if resp.StatusCode >= 200 && resp.StatusCode < 300 {
				return body, nil
			}
			lastErr = fmt.Errorf("dictionaryapi: unexpected status %d", resp.StatusCode)
			if resp.StatusCode != http.StatusTooManyRequests && resp.StatusCode < 500 {
				return nil, lastErr
			}
		}
		if attempt < p.maxAttempts()-1 {
			delay := p.retryBase
			if delay <= 0 {
				delay = 200 * time.Millisecond
			}
			delay *= time.Duration(1 << attempt)
			timer := time.NewTimer(delay)
			select {
			case <-ctx.Done():
				timer.Stop()
				return nil, ctx.Err()
			case <-timer.C:
			}
		}
	}
	return nil, lastErr
}

func (p *dictionaryAPIProvider) maxAttempts() int {
	if p.attempts <= 0 {
		return 4
	}
	if p.attempts > 10 {
		return 10
	}
	return p.attempts
}
