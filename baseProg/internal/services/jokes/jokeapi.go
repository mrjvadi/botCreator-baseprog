package jokes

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

	"baseprog/internal/platform/providerhttp"
)

// jokeAPISupportedLanguages is JokeAPI's actual joke-language set (see
// GET /languages) — notably it does NOT include Persian/fa, which is
// exactly why plan 009 requires a curated local corpus for fa instead of
// relying on this provider. Any configured language outside this set is
// silently skipped rather than sent to the API (which would just 400/404).
var jokeAPISupportedLanguages = map[string]bool{"cs": true, "de": true, "en": true, "es": true, "fr": true, "pt": true}

// jokeAPILicense documents this provider's actual terms rather than
// claiming a specific SPDX identifier we can't verify — same approach
// movies.go takes for the TMDB attribution string.
const jokeAPILicense = "JokeAPI (https://jokeapi.dev) — free, unauthenticated public joke API; see https://github.com/Sv443-Network/JokeAPI for usage terms."

// jokeAPIProvider fetches from JokeAPI v2 (https://jokeapi.dev). Response
// shapes were verified empirically: requesting amount=1 returns a flat
// object (no "jokes" wrapper); amount>=2 wraps results in a "jokes" array
// with a top-level "amount" — this adapter always requests the capped
// max (10) so it only ever has to parse the wrapped shape.
type jokeAPIProvider struct {
	baseURL   string
	http      *http.Client
	languages []string
	amount    int
	safeMode  bool // when true, always request JokeAPI's own safe-mode filter
}

func (p *jokeAPIProvider) Name() string { return "jokeapi" }

func jokeCategory(raw string) string {
	if c := strings.ToLower(strings.TrimSpace(raw)); c != "" {
		return c
	}
	return "general"
}

type jokeAPIEntry struct {
	Category string `json:"category"`
	Type     string `json:"type"`
	Joke     string `json:"joke"`
	Setup    string `json:"setup"`
	Delivery string `json:"delivery"`
	Safe     bool   `json:"safe"`
	Lang     string `json:"lang"`
}

type jokeAPIResponse struct {
	Error   bool           `json:"error"`
	Message string         `json:"message"`
	Amount  int            `json:"amount"`
	Jokes   []jokeAPIEntry `json:"jokes"`
}

func (p *jokeAPIProvider) FetchAll(ctx context.Context) (map[string]Joke, error) {
	langs := p.languages
	if len(langs) == 0 {
		langs = []string{"en"}
	}
	amount := p.amount
	if amount <= 0 || amount > 10 {
		amount = 10 // JokeAPI's own cap
	}

	out := make(map[string]Joke)
	now := time.Now().UTC()
	for _, raw := range langs {
		lang := strings.ToLower(strings.TrimSpace(raw))
		if !jokeAPISupportedLanguages[lang] {
			continue
		}
		q := url.Values{"amount": {strconv.Itoa(amount)}, "lang": {lang}}
		if p.safeMode {
			q.Set("safe-mode", "")
		}
		reqURL := strings.TrimRight(p.baseURL, "/") + "/joke/Any?" + q.Encode()

		var resp jokeAPIResponse
		if err := p.getJSON(ctx, reqURL, &resp); err != nil {
			return nil, fmt.Errorf("jokeapi lang %q: %w", lang, err)
		}
		if resp.Error {
			// e.g. "no matching joke found" for this lang/safe-mode
			// combination — not a fetch failure, just nothing to add.
			continue
		}
		for _, entry := range resp.Jokes {
			if entry.Lang != "" && !strings.EqualFold(entry.Lang, lang) {
				continue
			}
			text, setup, delivery := strings.TrimSpace(entry.Joke), strings.TrimSpace(entry.Setup), strings.TrimSpace(entry.Delivery)
			if text != "" {
				setup, delivery = "", ""
			}
			var id string
			switch {
			case text != "":
				id = contentID(lang, text)
			case setup != "" && delivery != "":
				id = contentID(lang, setup, delivery)
			default:
				continue
			}
			putJoke(out, Joke{
				ID: id, Text: text, Setup: setup, Delivery: delivery,
				Language: lang, Category: jokeCategory(entry.Category),
				Safe: entry.Safe, Source: "jokeapi", License: jokeAPILicense, UpdatedAt: now,
			})
		}
	}
	return out, nil
}

// getJSON checks HTTP status (E2-P2-11): JokeAPI answers application
// errors with 400 and {"error":true}, which the caller treats as "no
// jokes"; 429/5xx is a provider failure and is retried, never counted
// as an empty result.
func (p *jokeAPIProvider) getJSON(ctx context.Context, rawURL string, out any) error {
	if !providerhttp.ValidBase(p.baseURL, "v2.jokeapi.dev") {
		return fmt.Errorf("jokeapi: base URL is not https on a known host")
	}
	var last error
	for attempt := 0; attempt < 3; attempt++ {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
		if err != nil {
			return err
		}
		req.Header.Set("Accept", "application/json")
		resp, err := providerhttp.Client(p.http).Do(req)
		if err != nil {
			var ue *url.Error
			if errors.As(err, &ue) {
				err = ue.Err
			}
			last = fmt.Errorf("jokeapi request failed: %w", err)
		} else {
			body, readErr := io.ReadAll(io.LimitReader(resp.Body, (2<<20)+1))
			resp.Body.Close()
			if readErr != nil {
				return readErr
			}
			if len(body) > 2<<20 {
				return fmt.Errorf("jokeapi response too large")
			}
			if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500 {
				last = fmt.Errorf("jokeapi unexpected status %d", resp.StatusCode)
				if attempt < 2 {
					if err := providerhttp.Wait(ctx, providerhttp.RetryAfter(resp.Header)); err != nil {
						return err
					}
				}
			} else {
				if err := json.Unmarshal(body, out); err != nil {
					return fmt.Errorf("jokeapi unexpected status %d: decode: %w", resp.StatusCode, err)
				}
				return nil
			}
		}
		if attempt < 2 {
			if err := providerhttp.Wait(ctx, 200*time.Millisecond*time.Duration(1<<attempt)); err != nil {
				return err
			}
		}
	}
	return last
}
