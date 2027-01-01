package movies

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"baseprog/internal/platform/providerhttp"
)

type movieProvider interface {
	Name() string
	Snapshot(context.Context) (map[int64]Movie, []int64, error)
	Changed(context.Context, time.Time, time.Time) (map[int64]Movie, error)
}

type tmdbClient struct {
	baseURL, token, region, language string
	http                             *http.Client
	pageLimit                        int
	retryBase                        time.Duration
}

func (c *tmdbClient) Name() string { return "tmdb" }

type tmdbListMovie struct {
	ID               int64   `json:"id"`
	Title            string  `json:"title"`
	OriginalTitle    string  `json:"original_title"`
	Overview         string  `json:"overview"`
	ReleaseDate      string  `json:"release_date"`
	OriginalLanguage string  `json:"original_language"`
	Popularity       float64 `json:"popularity"`
	VoteAverage      float64 `json:"vote_average"`
	VoteCount        int64   `json:"vote_count"`
	PosterPath       string  `json:"poster_path"`
	BackdropPath     string  `json:"backdrop_path"`
}
type tmdbPage struct {
	Page       int             `json:"page"`
	TotalPages int             `json:"total_pages"`
	Results    []tmdbListMovie `json:"results"`
}

func (c *tmdbClient) Snapshot(ctx context.Context) (map[int64]Movie, []int64, error) {
	out := make(map[int64]Movie)
	for _, source := range []struct{ path, mode string }{{"/trending/movie/day", "trending"}, {"/movie/now_playing", "now_playing"}, {"/movie/upcoming", "upcoming"}} {
		for page := 1; page <= c.pages(); page++ {
			var response tmdbPage
			if err := c.getJSON(ctx, source.path, url.Values{"page": {strconv.Itoa(page)}, "region": {c.region}, "language": {c.language}}, &response); err != nil {
				return nil, nil, fmt.Errorf("tmdb %s page %d: %w", source.mode, page, err)
			}
			for _, raw := range response.Results {
				if raw.ID <= 0 || strings.TrimSpace(raw.Title) == "" {
					continue
				}
				movie := normalizeListMovie(raw, c.region, c.language)
				previous := out[movie.ID]
				mergeFlags(&movie, previous)
				setMode(&movie, source.mode)
				out[movie.ID] = movie
			}
			if response.TotalPages > 0 && page >= response.TotalPages {
				break
			}
		}
	}
	enriched, failed := c.enrich(ctx, out)
	return enriched, failed, nil
}

func (c *tmdbClient) Changed(ctx context.Context, from, to time.Time) (map[int64]Movie, error) {
	ids := make(map[int64]struct{})
	for page := 1; page <= c.pages(); page++ {
		var response struct {
			Page       int `json:"page"`
			TotalPages int `json:"total_pages"`
			Results    []struct {
				ID int64 `json:"id"`
			} `json:"results"`
		}
		q := url.Values{"page": {strconv.Itoa(page)}, "start_date": {from.UTC().Format("2006-01-02")}, "end_date": {to.UTC().Format("2006-01-02")}}
		if err := c.getJSON(ctx, "/movie/changes", q, &response); err != nil {
			return nil, fmt.Errorf("tmdb changes: %w", err)
		}
		for _, item := range response.Results {
			if item.ID > 0 {
				ids[item.ID] = struct{}{}
			}
		}
		if response.TotalPages > 0 && page >= response.TotalPages {
			break
		}
		if page == c.pages() && response.TotalPages > page {
			return nil, fmt.Errorf("tmdb changes incomplete: %d pages over limit %d", response.TotalPages, c.pages())
		}
	}
	out := make(map[int64]Movie, len(ids))
	for id := range ids {
		movie, err := c.fetchMovie(ctx, id)
		if err != nil {
			return nil, fmt.Errorf("tmdb movie %d: %w", id, err)
		}
		out[id] = movie
	}
	return out, nil
}

func (c *tmdbClient) enrich(ctx context.Context, movies map[int64]Movie) (map[int64]Movie, []int64) {
	var failed []int64
	for id, base := range movies {
		detailed, err := c.fetchMovie(ctx, id)
		if err != nil {
			failed = append(failed, id)
			continue
		}
		mergeFlags(&detailed, base)
		movies[id] = detailed
	}
	sort.Slice(failed, func(i, j int) bool { return failed[i] < failed[j] })
	return movies, failed
}

type tmdbPerson struct {
	ID        int64  `json:"id"`
	Name      string `json:"name"`
	Character string `json:"character,omitempty"`
	Job       string `json:"job,omitempty"`
}
type tmdbGenre struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}
type tmdbDetail struct {
	tmdbListMovie
	Status  string      `json:"status"`
	Genres  []tmdbGenre `json:"genres"`
	Credits struct {
		Cast []tmdbPerson `json:"cast"`
		Crew []tmdbPerson `json:"crew"`
	} `json:"credits"`
}

func (c *tmdbClient) fetchMovie(ctx context.Context, id int64) (Movie, error) {
	if id <= 0 {
		return Movie{}, errors.New("invalid movie id")
	}
	var detail tmdbDetail
	if err := c.getJSON(ctx, fmt.Sprintf("/movie/%d", id), url.Values{"append_to_response": {"credits"}, "language": {c.language}}, &detail); err != nil {
		return Movie{}, err
	}
	if detail.ID != id || strings.TrimSpace(detail.Title) == "" {
		return Movie{}, errors.New("malformed movie detail")
	}
	movie := normalizeListMovie(detail.tmdbListMovie, c.region, c.language)
	movie.Status = detail.Status
	sort.Slice(detail.Genres, func(i, j int) bool { return detail.Genres[i].ID < detail.Genres[j].ID })
	sort.Slice(detail.Credits.Cast, func(i, j int) bool { return detail.Credits.Cast[i].ID < detail.Credits.Cast[j].ID })
	sort.Slice(detail.Credits.Crew, func(i, j int) bool {
		if detail.Credits.Crew[i].ID == detail.Credits.Crew[j].ID {
			return detail.Credits.Crew[i].Job < detail.Credits.Crew[j].Job
		}
		return detail.Credits.Crew[i].ID < detail.Credits.Crew[j].ID
	})
	genres, _ := json.Marshal(detail.Genres)
	credits, _ := json.Marshal(detail.Credits)
	movie.GenresJSON = string(genres)
	movie.CreditsJSON = string(credits)
	movie.GenreTokens = joinGenreNames(detail.Genres)
	movie.CastTokens = joinPersonNames(detail.Credits.Cast)
	movie.CrewTokens = joinPersonNames(detail.Credits.Crew)
	return movie, nil
}

func normalizeListMovie(raw tmdbListMovie, region, language string) Movie {
	now := time.Now().UTC()
	const imageBase = "https://image.tmdb.org/t/p/original"
	const attribution = "This product uses the TMDB API but is not endorsed or certified by TMDB."
	poster := validImagePath(raw.PosterPath)
	backdrop := validImagePath(raw.BackdropPath)
	popularity, voteAverage, voteCount := raw.Popularity, raw.VoteAverage, raw.VoteCount
	if popularity < 0 {
		popularity = 0
	}
	if voteAverage < 0 {
		voteAverage = 0
	}
	if voteCount < 0 {
		voteCount = 0
	}
	movie := Movie{ID: raw.ID, Title: strings.TrimSpace(raw.Title), OriginalTitle: strings.TrimSpace(raw.OriginalTitle), Overview: strings.TrimSpace(raw.Overview), ReleaseDate: normalizeDate(raw.ReleaseDate), Language: language, OriginalLanguage: raw.OriginalLanguage, Region: region, Popularity: popularity, VoteAverage: voteAverage, VoteCount: voteCount, PosterPath: poster, BackdropPath: backdrop, Attribution: attribution, Source: "tmdb", SourceFetchedAt: now, UpdatedAt: now}
	if poster != "" {
		movie.PosterURL = imageBase + poster
	}
	if backdrop != "" {
		movie.BackdropURL = imageBase + backdrop
	}
	return movie
}
func normalizeDate(raw string) string {
	if raw == "" {
		return ""
	}
	parsed, err := time.Parse("2006-01-02", raw)
	if err != nil {
		return ""
	}
	return parsed.UTC().Format("2006-01-02")
}
func mergeFlags(target *Movie, source Movie) {
	target.Trending = target.Trending || source.Trending
	target.Upcoming = target.Upcoming || source.Upcoming
	target.NowPlaying = target.NowPlaying || source.NowPlaying
}
func setMode(m *Movie, mode string) {
	switch mode {
	case "trending":
		m.Trending = true
	case "upcoming":
		m.Upcoming = true
	case "now_playing":
		m.NowPlaying = true
	}
}
func joinGenreNames(items []tmdbGenre) string {
	names := make([]string, 0, len(items))
	for _, item := range items {
		if item.Name != "" {
			names = append(names, item.Name)
		}
	}
	return strings.Join(names, " ")
}
func joinPersonNames(items []tmdbPerson) string {
	names := make([]string, 0, len(items))
	for _, item := range items {
		if item.Name != "" {
			names = append(names, item.Name)
		}
	}
	return strings.Join(names, " ")
}
func (c *tmdbClient) pages() int {
	if c.pageLimit <= 0 {
		return 3
	}
	if c.pageLimit > 20 {
		return 20
	}
	return c.pageLimit
}

func (c *tmdbClient) getJSON(ctx context.Context, path string, q url.Values, out any) error {
	if c.token == "" {
		return errors.New("TMDB access token is not configured")
	}
	if !providerhttp.ValidBase(c.baseURL, "api.themoviedb.org") {
		return errors.New("tmdb base URL is not https on a known host")
	}
	base, err := url.Parse(c.baseURL)
	if err != nil {
		return errors.New("invalid TMDB base URL")
	}
	base.Path = strings.TrimRight(base.Path, "/") + path
	base.RawQuery = q.Encode()
	var last error
	for attempt := 0; attempt < 4; attempt++ {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, base.String(), nil)
		if err != nil {
			return err
		}
		req.Header.Set("Authorization", "Bearer "+c.token)
		req.Header.Set("Accept", "application/json")
		resp, err := providerhttp.Client(c.http).Do(req)
		if err != nil {
			var ue *url.Error
			if errors.As(err, &ue) {
				err = ue.Err
			}
			last = fmt.Errorf("tmdb request failed: %w", err)
		} else {
			body, readErr := io.ReadAll(io.LimitReader(resp.Body, (5<<20)+1))
			resp.Body.Close()
			if readErr != nil {
				return readErr
			}
			if len(body) > 5<<20 {
				return errors.New("tmdb response too large")
			}
			if resp.StatusCode >= 200 && resp.StatusCode < 300 {
				if err := json.Unmarshal(body, out); err != nil {
					return fmt.Errorf("tmdb decode: %w", err)
				}
				return nil
			}
			last = fmt.Errorf("tmdb unexpected status %d", resp.StatusCode)
			if resp.StatusCode != http.StatusTooManyRequests && resp.StatusCode < 500 {
				return last
			}
			if attempt < 3 {
				if err := providerhttp.Wait(ctx, providerhttp.RetryAfter(resp.Header)); err != nil {
					return err
				}
			}
		}
		if attempt < 3 {
			delay := c.retryBase
			if delay <= 0 {
				delay = 100 * time.Millisecond
			}
			delay *= time.Duration(1 << attempt)
			if err := waitContext(ctx, delay); err != nil {
				return err
			}
		}
	}
	return last
}
func waitContext(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

// validImagePath accepts only a plain TMDB image path: one leading
// slash, no scheme, host, traversal or whitespace (E2-P2-02).
func validImagePath(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" || !strings.HasPrefix(raw, "/") || strings.HasPrefix(raw, "//") ||
		strings.Contains(raw, "..") || strings.ContainsAny(raw, " \t\r\n<>\"'@\\") {
		return ""
	}
	return raw
}

func fillImageURLs(m *Movie) {
	const imageBase = "https://image.tmdb.org/t/p/original"
	if p := validImagePath(m.PosterPath); p != "" {
		m.PosterPath = p
		m.PosterURL = imageBase + p
	} else {
		m.PosterPath, m.PosterURL = "", ""
	}
	if p := validImagePath(m.BackdropPath); p != "" {
		m.BackdropPath = p
		m.BackdropURL = imageBase + p
	} else {
		m.BackdropPath, m.BackdropURL = "", ""
	}
}
