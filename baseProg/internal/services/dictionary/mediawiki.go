// Package dictionary's MediaWiki adapter talks to exactly one fixed host —
// en.wiktionary.org's structured REST "page/definition" endpoint — never a
// caller-supplied URL (see the plan's "never scrape arbitrary dictionary
// pages or accept a URL from the caller").
//
// Empirically (checked against the live API before writing this, per the
// task's instructions — the plan doc alone doesn't cover this), that REST
// endpoint returns HTTP 501 on every other language edition tested
// (es/de/ar/fr/ru/tr.wiktionary.org), so "one Wiktionary project per
// language" isn't viable today. English Wiktionary itself documents words
// from essentially every language, though: its /page/definition response
// is keyed by the *word's* language (e.g. looking up "سلام" returns an
// "ar"/Arabic block, "chat" returns "en"/English, "fr"/French, "nl"/Dutch,
// ... blocks for the same page), with English-language glosses regardless
// of which language's word it is. That's the source this adapter uses for
// every configured language — it's still exactly what Wiktionary's own API
// returns for that word in that language, not a translation of anything,
// so it satisfies "language-aware" without violating "never silently
// translate": a language with no matching block in the response is a
// provider miss (errProviderNotFound), never backfilled from another
// language's block.
package dictionary

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode"
)

const maxMediaWikiResponseBytes = 2 << 20 // 2MiB: definition pages are text, this is generous but bounded

var errHTTPNotFound = errors.New("mediawiki: not found")

type mediaWikiProvider struct {
	baseURL   string
	userAgent string
	http      *http.Client
	retryBase time.Duration
	attempts  int
}

func (p *mediaWikiProvider) Name() string { return "mediawiki" }

type wiktDefinition struct {
	Definition string   `json:"definition"`
	Examples   []string `json:"examples"`
}
type wiktBlock struct {
	PartOfSpeech string           `json:"partOfSpeech"`
	Language     string           `json:"language"`
	Definitions  []wiktDefinition `json:"definitions"`
}
type wiktResponse map[string][]wiktBlock

func (p *mediaWikiProvider) Lookup(ctx context.Context, wordDisplay, language string) ([]Entry, error) {
	displayName, ok := languageDisplayName(language)
	if !ok {
		return nil, errProviderNotFound
	}
	path := "/api/rest_v1/page/definition/" + url.PathEscape(wordDisplay)
	body, headers, err := p.getJSON(ctx, path)
	if err != nil {
		if errors.Is(err, errHTTPNotFound) {
			return nil, errProviderNotFound
		}
		return nil, err
	}
	var raw wiktResponse
	if err := json.Unmarshal(body, &raw); err != nil {
		return nil, fmt.Errorf("mediawiki: decode: %w", err)
	}

	revision := ""
	sourceURL := strings.TrimRight(p.baseURL, "/") + "/wiki/" + url.PathEscape(wordDisplay)
	if headers != nil {
		revision = extractRevision(headers.Get("Etag"))
	}
	wordKey := strings.ToLower(wordDisplay)

	var entries []Entry
	byPOS := make(map[string]int)
	for key, blocks := range raw {
		for _, blk := range blocks {
			// "other" blocks are accepted only by exact language
			// name; named blocks must match both key and name
			// (when a name is present). Never substitute.
			if strings.EqualFold(key, "other") {
				if !strings.EqualFold(blk.Language, displayName) {
					continue
				}
			} else if !strings.EqualFold(key, language) || (blk.Language != "" && !strings.EqualFold(blk.Language, displayName)) {
				continue
			}
			defs := make([]string, 0, len(blk.Definitions))
			var examples []string
			for _, d := range blk.Definitions {
				defs = append(defs, d.Definition)
				examples = append(examples, d.Examples...)
			}
			entry := Entry{
				Word: wordDisplay, WordKey: wordKey, Language: language,
				PartOfSpeech: strings.ToLower(strings.TrimSpace(blk.PartOfSpeech)),
				Definitions:  sanitizeList(defs, maxDefs),
				Examples:     sanitizeList(examples, maxExamples),
				Source:       p.Name(), SourceURL: validProviderURL(sourceURL), SourceRevision: revision,
				License:     "CC BY-SA 4.0",
				Attribution: fmt.Sprintf("Wiktionary contributors, %s (CC BY-SA 4.0)", sourceURL),
			}
			if len(entry.Definitions) == 0 {
				continue // sanitization left nothing usable — don't emit an empty sense
			}
			entry.ID = entryID(entry.Source, entry.Language, entry.WordKey, entry.PartOfSpeech)
			if idx, ok := byPOS[entry.PartOfSpeech]; ok {
				// Same part of speech from several blocks merges
				// instead of overwriting (D2-P2-23).
				entries[idx].Definitions = capStrings(dedupeStrings(append(entries[idx].Definitions, entry.Definitions...)), maxDefs)
				entries[idx].Examples = capStrings(dedupeStrings(append(entries[idx].Examples, entry.Examples...)), maxExamples)
				continue
			}
			byPOS[entry.PartOfSpeech] = len(entries)
			entries = append(entries, entry)
		}
	}
	if len(entries) == 0 {
		return nil, errProviderNotFound
	}
	return entries, nil
}

// Search returns candidate word titles matching a prefix, via MediaWiki's
// own list=search action — the sanctioned search API, not page scraping.
// skip pages through results via MediaWiki's own sroffset.
func (p *mediaWikiProvider) Search(ctx context.Context, query string, limit, skip int) ([]string, error) {
	query = sanitizeSearchQuery(query)
	if query == "" {
		return nil, nil
	}
	if limit <= 0 || limit > maxSearchHits {
		limit = maxSearchHits
	}
	if skip < 0 {
		skip = 0
	}
	v := url.Values{}
	v.Set("action", "query")
	v.Set("list", "search")
	v.Set("srsearch", "intitle:"+query+"*")
	v.Set("srnamespace", "0")
	v.Set("srlimit", strconv.Itoa(limit))
	if skip > 0 {
		v.Set("sroffset", strconv.Itoa(skip))
	}
	v.Set("format", "json")
	body, _, err := p.getJSON(ctx, "/w/api.php?"+v.Encode())
	if err != nil {
		if errors.Is(err, errHTTPNotFound) {
			return nil, nil
		}
		return nil, err
	}
	var parsed struct {
		Query struct {
			Search []struct {
				Title string `json:"title"`
			} `json:"search"`
		} `json:"query"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, fmt.Errorf("mediawiki: search decode: %w", err)
	}
	out := make([]string, 0, len(parsed.Query.Search))
	seen := make(map[string]bool, len(parsed.Query.Search))
	for _, r := range parsed.Query.Search {
		title := sanitizePlainText(r.Title)
		if title == "" || seen[title] {
			continue
		}
		seen[title] = true
		out = append(out, title)
		if len(out) >= limit {
			break
		}
	}
	return out, nil
}

// sanitizeSearchQuery strips characters CirrusSearch treats as query
// syntax (quotes, colons, wildcards, parens, ...) so a caller can't inject
// search operators, and bounds the length like normalizeWord does for
// lookups.
func sanitizeSearchQuery(raw string) string {
	raw = strings.TrimSpace(raw)
	var b strings.Builder
	for _, r := range raw {
		if unicode.IsLetter(r) || unicode.IsMark(r) || unicode.IsDigit(r) || r == ' ' || r == '-' || r == '\'' {
			b.WriteRune(r)
		}
		if b.Len() >= maxWordRunes*4 { // runes can be multi-byte; bound generously then re-cut below
			break
		}
	}
	out := []rune(strings.TrimSpace(b.String()))
	if len(out) > maxWordRunes {
		out = out[:maxWordRunes]
	}
	return string(out)
}

func extractRevision(etag string) string {
	etag = strings.TrimPrefix(strings.TrimSpace(etag), "W/")
	etag = strings.Trim(etag, `"`)
	if idx := strings.Index(etag, "/"); idx > 0 {
		return etag[:idx]
	}
	return etag
}

func (p *mediaWikiProvider) getJSON(ctx context.Context, path string) ([]byte, http.Header, error) {
	target := strings.TrimRight(p.baseURL, "/") + path
	var lastErr error
	for attempt := 0; attempt < p.maxAttempts(); attempt++ {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
		if err != nil {
			return nil, nil, fmt.Errorf("mediawiki: invalid request")
		}
		req.Header.Set("User-Agent", p.userAgent)
		req.Header.Set("Accept", "application/json")
		resp, doErr := p.http.Do(req)
		if doErr != nil {
			lastErr = fmt.Errorf("mediawiki: request failed")
		} else {
			body, readErr := io.ReadAll(io.LimitReader(resp.Body, maxMediaWikiResponseBytes+1))
			resp.Body.Close()
			if readErr != nil {
				return nil, nil, readErr
			}
			if len(body) > maxMediaWikiResponseBytes {
				return nil, nil, errors.New("mediawiki: response too large")
			}
			if resp.StatusCode == http.StatusNotFound {
				return nil, nil, errHTTPNotFound
			}
			if resp.StatusCode >= 200 && resp.StatusCode < 300 {
				return body, resp.Header, nil
			}
			lastErr = fmt.Errorf("mediawiki: unexpected status %d", resp.StatusCode)
			if resp.StatusCode != http.StatusTooManyRequests && resp.StatusCode < 500 {
				return nil, nil, lastErr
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
				return nil, nil, ctx.Err()
			case <-timer.C:
			}
		}
	}
	return nil, nil, lastErr
}

func (p *mediaWikiProvider) maxAttempts() int {
	if p.attempts <= 0 {
		return 4
	}
	if p.attempts > 10 {
		return 10
	}
	return p.attempts
}
