package music

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

type Batch struct {
	Releases   map[string]Release
	Recordings map[string]Recording
	Artists    map[string]Artist
}
type MusicProvider interface {
	Name() string
	FetchWindow(context.Context, time.Time, time.Time) (Batch, error)
}
type musicBrainzClient struct {
	baseURL, userAgent, releaseScope string
	http                             *http.Client
	maxPages                         int
	minInterval, retryBase           time.Duration
	mu                               sync.Mutex
	lastRequest                      time.Time
	// coverArt resolves cover-art metadata URLs for releases (Cover Art
	// Archive). Optional: nil leaves Release.CoverArtURL empty rather than
	// guessing a URL that might 404.
	coverArt *coverArtClient
}

func (c *musicBrainzClient) Name() string { return "musicbrainz" }

var mbidPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

type mbArtist struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	SortName string `json:"sort-name"`
	Country  string `json:"country"`
	Type     string `json:"type"`
}
type mbCredit struct {
	Name   string   `json:"name"`
	Artist mbArtist `json:"artist"`
}
type mbRecording struct {
	ID           string     `json:"id"`
	Title        string     `json:"title"`
	Length       int64      `json:"length"`
	ISRCs        []string   `json:"isrcs"`
	ArtistCredit []mbCredit `json:"artist-credit"`
}
type mbRelease struct {
	ID                 string `json:"id"`
	Title              string `json:"title"`
	Date               string `json:"date"`
	Country            string `json:"country"`
	Status             string `json:"status"`
	TextRepresentation struct {
		Language string `json:"language"`
	} `json:"text-representation"`
	ArtistCredit []mbCredit `json:"artist-credit"`
	LabelInfo    []struct {
		Label struct {
			Name string `json:"name"`
		} `json:"label"`
	} `json:"label-info"`
	Media []struct {
		Tracks []struct {
			Recording mbRecording `json:"recording"`
		} `json:"tracks"`
	} `json:"media"`
}

func (c *musicBrainzClient) FetchWindow(ctx context.Context, from, to time.Time) (Batch, error) {
	batch := Batch{Releases: map[string]Release{}, Recordings: map[string]Recording{}, Artists: map[string]Artist{}}
	pages := c.maxPages
	if pages <= 0 {
		pages = 1
	}
	for page := 0; page < pages; page++ {
		query := fmt.Sprintf("date:[%s TO %s]", from.UTC().Format("2006-01-02"), to.UTC().Format("2006-01-02"))
		if strings.TrimSpace(c.releaseScope) != "" {
			query += " AND (" + strings.TrimSpace(c.releaseScope) + ")"
		}
		var result struct {
			Count    int         `json:"release-count"`
			Releases []mbRelease `json:"releases"`
		}
		if err := c.getJSON(ctx, "/release", url.Values{"query": {query}, "fmt": {"json"}, "limit": {"100"}, "offset": {strconv.Itoa(page * 100)}}, &result); err != nil {
			return Batch{}, err
		}
		for _, summary := range result.Releases {
			if !mbidPattern.MatchString(summary.ID) {
				continue
			}
			detail, err := c.fetchRelease(ctx, summary.ID)
			if err != nil {
				continue
			}
			normalizeRelease(detail, &batch)
			c.attachCoverArt(ctx, &batch, strings.ToLower(detail.ID))
		}
		if (page+1)*100 >= result.Count {
			break
		}
	}
	return batch, nil
}
func (c *musicBrainzClient) fetchRelease(ctx context.Context, id string) (mbRelease, error) {
	if !mbidPattern.MatchString(id) {
		return mbRelease{}, errors.New("invalid release MBID")
	}
	var out mbRelease
	err := c.getJSON(ctx, "/release/"+strings.ToLower(id), url.Values{"inc": {"recordings+artist-credits+labels+isrcs"}, "fmt": {"json"}}, &out)
	return out, err
}
func normalizeRelease(raw mbRelease, b *Batch) {
	if !mbidPattern.MatchString(raw.ID) || strings.TrimSpace(raw.Title) == "" {
		return
	}
	now := time.Now().UTC()
	credits := append([]mbCredit(nil), raw.ArtistCredit...)
	sort.Slice(credits, func(i, j int) bool { return credits[i].Artist.ID < credits[j].Artist.ID })
	creditJSON, _ := json.Marshal(credits)
	artistNames := make([]string, 0, len(credits))
	for _, credit := range credits {
		artistNames = append(artistNames, credit.Name)
		if mbidPattern.MatchString(credit.Artist.ID) {
			b.Artists[strings.ToLower(credit.Artist.ID)] = Artist{ID: strings.ToLower(credit.Artist.ID), Name: credit.Artist.Name, SortName: credit.Artist.SortName, Country: credit.Artist.Country, Type: credit.Artist.Type, Source: "musicbrainz", UpdatedAt: now}
		}
	}
	labels := make([]string, 0, len(raw.LabelInfo))
	for _, info := range raw.LabelInfo {
		if info.Label.Name != "" {
			labels = append(labels, info.Label.Name)
		}
	}
	sort.Strings(labels)
	trackIDs := []string{}
	for _, medium := range raw.Media {
		for _, track := range medium.Tracks {
			recording := track.Recording
			if !mbidPattern.MatchString(recording.ID) {
				continue
			}
			id := strings.ToLower(recording.ID)
			trackIDs = append(trackIDs, id)
			artistIDs := []string{}
			names := []string{}
			for _, credit := range recording.ArtistCredit {
				if mbidPattern.MatchString(credit.Artist.ID) {
					artistIDs = append(artistIDs, strings.ToLower(credit.Artist.ID))
					b.Artists[strings.ToLower(credit.Artist.ID)] = Artist{ID: strings.ToLower(credit.Artist.ID), Name: credit.Artist.Name, SortName: credit.Artist.SortName, Country: credit.Artist.Country, Type: credit.Artist.Type, Source: "musicbrainz", UpdatedAt: now}
				}
				names = append(names, credit.Name)
			}
			sort.Strings(artistIDs)
			sort.Strings(recording.ISRCs)
			artistJSON, _ := json.Marshal(artistIDs)
			releaseJSON, _ := json.Marshal([]string{strings.ToLower(raw.ID)})
			isrcJSON, _ := json.Marshal(recording.ISRCs)
			b.Recordings[id] = Recording{ID: id, Title: recording.Title, ArtistMBIDsJSON: string(artistJSON), ArtistNames: strings.Join(names, " "), ReleaseMBIDsJSON: string(releaseJSON), AlbumTitle: raw.Title, ISRCsJSON: string(isrcJSON), DurationMS: recording.Length, Source: "musicbrainz", UpdatedAt: now}
		}
	}
	sort.Strings(trackIDs)
	tracksJSON, _ := json.Marshal(trackIDs)
	id := strings.ToLower(raw.ID)
	b.Releases[id] = Release{ID: id, Title: raw.Title, ArtistCreditsJSON: string(creditJSON), ArtistNames: strings.Join(artistNames, " "), Date: normalizeDate(raw.Date), Country: raw.Country, Language: raw.TextRepresentation.Language, LabelNames: strings.Join(labels, " "), Status: raw.Status, TrackIDsJSON: string(tracksJSON), Source: "musicbrainz", UpdatedAt: now}
}

// attachCoverArt resolves the front-cover reference for the release just
// added to the batch (id) and fills in its CoverArtURL. Best-effort: a
// lookup failure or missing cover art leaves the field empty rather than
// failing the whole ingestion cycle.
func (c *musicBrainzClient) attachCoverArt(ctx context.Context, b *Batch, id string) {
	if c.coverArt == nil {
		return
	}
	release, ok := b.Releases[id]
	if !ok {
		return
	}
	ref, err := c.coverArt.FrontArt(ctx, id)
	if err != nil || (ref.URL == "" && ref.ThumbnailURL == "") {
		return
	}
	if ref.ThumbnailURL != "" {
		release.CoverArtURL = ref.ThumbnailURL
	} else {
		release.CoverArtURL = ref.URL
	}
	b.Releases[id] = release
}
func normalizeDate(raw string) string {
	for _, layout := range []string{"2006-01-02", "2006-01", "2006"} {
		if t, err := time.Parse(layout, raw); err == nil {
			return t.Format(layout)
		}
	}
	return ""
}
func (c *musicBrainzClient) waitRate(ctx context.Context) error {
	c.mu.Lock()
	wait := c.minInterval - time.Since(c.lastRequest)
	c.mu.Unlock()
	if wait > 0 {
		timer := time.NewTimer(wait)
		defer timer.Stop()
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-timer.C:
		}
	}
	c.mu.Lock()
	c.lastRequest = time.Now()
	c.mu.Unlock()
	return nil
}
func (c *musicBrainzClient) getJSON(ctx context.Context, path string, q url.Values, out any) error {
	if strings.TrimSpace(c.userAgent) == "" {
		return errors.New("MusicBrainz User-Agent is required")
	}
	base, err := url.Parse(c.baseURL)
	if err != nil {
		return errors.New("invalid MusicBrainz URL")
	}
	base.Path = strings.TrimRight(base.Path, "/") + path
	base.RawQuery = q.Encode()
	var last error
	for attempt := 0; attempt < 4; attempt++ {
		if err := c.waitRate(ctx); err != nil {
			return err
		}
		req, _ := http.NewRequestWithContext(ctx, http.MethodGet, base.String(), nil)
		req.Header.Set("User-Agent", c.userAgent)
		req.Header.Set("Accept", "application/json")
		resp, err := c.http.Do(req)
		if err != nil {
			var ue *url.Error
			if errors.As(err, &ue) {
				err = ue.Err
			}
			last = fmt.Errorf("musicbrainz request failed: %w", err)
		} else {
			body, readErr := io.ReadAll(io.LimitReader(resp.Body, (5<<20)+1))
			resp.Body.Close()
			if readErr != nil {
				return readErr
			}
			if len(body) > 5<<20 {
				return errors.New("musicbrainz response too large")
			}
			if resp.StatusCode >= 200 && resp.StatusCode < 300 {
				if err := json.Unmarshal(body, out); err != nil {
					return fmt.Errorf("musicbrainz decode: %w", err)
				}
				return nil
			}
			last = fmt.Errorf("musicbrainz unexpected status %d", resp.StatusCode)
			if resp.StatusCode != 429 && resp.StatusCode < 500 {
				return last
			}
			if seconds, parseErr := strconv.Atoi(resp.Header.Get("Retry-After")); parseErr == nil && seconds > 0 {
				if err := waitCtx(ctx, time.Duration(seconds)*time.Second); err != nil {
					return err
				}
			}
		}
		if attempt < 3 {
			delay := c.retryBase
			if delay <= 0 {
				delay = 250 * time.Millisecond
			}
			if err := waitCtx(ctx, delay*time.Duration(1<<attempt)); err != nil {
				return err
			}
		}
	}
	return last
}
func waitCtx(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}
