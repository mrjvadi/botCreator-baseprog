package music

// Cover Art Archive client. This only resolves metadata URLs (full image and
// thumbnail) for a release's front cover — it never downloads or persists
// binary artwork, matching plan 008's rights contract. A release legitimately
// has no cover art (a 404 from the Archive), which is not an error.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"baseprog/internal/platform/providerhttp"
)

type coverArtImage struct {
	Front      bool   `json:"front"`
	Approved   bool   `json:"approved"`
	Image      string `json:"image"`
	Thumbnails struct {
		Small string `json:"small"`
		Large string `json:"large"`
	} `json:"thumbnails"`
}
type coverArtResponse struct {
	Images []coverArtImage `json:"images"`
}

// coverArtRef is the metadata reference this plan is allowed to persist:
// URLs only, no image bytes.
type coverArtRef struct {
	URL          string
	ThumbnailURL string
}

type coverArtClient struct {
	baseURL, userAgent string
	http               *http.Client
	retryBase          time.Duration
	mu                 sync.Mutex
	lastRequest        time.Time
}

func (c *coverArtClient) waitRate(ctx context.Context) error {
	c.mu.Lock()
	now := time.Now()
	slot := c.lastRequest.Add(time.Second)
	if slot.Before(now) {
		slot = now
	}
	c.lastRequest = slot
	c.mu.Unlock()
	return providerhttp.Wait(ctx, time.Until(slot))
}

// FrontArt looks up the Cover Art Archive index for a release and returns
// the front cover's URLs. A release with no cover art returns a zero
// coverArtRef and a nil error.
func (c *coverArtClient) FrontArt(ctx context.Context, releaseID string) (coverArtRef, error) {
	id := strings.ToLower(strings.TrimSpace(releaseID))
	if !mbidPattern.MatchString(id) {
		return coverArtRef{}, errors.New("invalid release MBID")
	}
	if !providerhttp.ValidBase(c.baseURL, "coverartarchive.org") {
		return coverArtRef{}, errors.New("coverartarchive base URL is not https on a known host")
	}
	base, err := url.Parse(c.baseURL)
	if err != nil {
		return coverArtRef{}, errors.New("invalid Cover Art Archive URL")
	}
	base.Path = strings.TrimRight(base.Path, "/") + "/release/" + id

	var last error
	for attempt := 0; attempt < 4; attempt++ {
		if err := c.waitRate(ctx); err != nil {
			return coverArtRef{}, err
		}
		req, _ := http.NewRequestWithContext(ctx, http.MethodGet, base.String(), nil)
		if c.userAgent != "" {
			req.Header.Set("User-Agent", c.userAgent)
		}
		req.Header.Set("Accept", "application/json")
		resp, err := providerhttp.Client(c.http).Do(req)
		if err != nil {
			var ue *url.Error
			if errors.As(err, &ue) {
				err = ue.Err
			}
			last = fmt.Errorf("coverartarchive request failed: %w", err)
		} else {
			body, readErr := io.ReadAll(io.LimitReader(resp.Body, (1<<20)+1))
			resp.Body.Close()
			if readErr != nil {
				return coverArtRef{}, readErr
			}
			if len(body) > 1<<20 {
				return coverArtRef{}, errors.New("coverartarchive response too large")
			}
			switch {
			case resp.StatusCode == http.StatusNotFound:
				return coverArtRef{}, nil
			case resp.StatusCode >= 200 && resp.StatusCode < 300:
				var parsed coverArtResponse
				if err := json.Unmarshal(body, &parsed); err != nil {
					return coverArtRef{}, fmt.Errorf("coverartarchive decode: %w", err)
				}
				return frontFromImages(parsed.Images), nil
			default:
				last = fmt.Errorf("coverartarchive unexpected status %d", resp.StatusCode)
				if resp.StatusCode != http.StatusTooManyRequests && resp.StatusCode < 500 {
					return coverArtRef{}, last
				}
				if attempt < 3 {
					if err := providerhttp.Wait(ctx, providerhttp.RetryAfter(resp.Header)); err != nil {
						return coverArtRef{}, err
					}
				}
			}
		}
		if attempt < 3 {
			delay := c.retryBase
			if delay <= 0 {
				delay = 250 * time.Millisecond
			}
			if err := waitCtx(ctx, delay*time.Duration(1<<attempt)); err != nil {
				return coverArtRef{}, err
			}
		}
	}
	return coverArtRef{}, last
}

// frontFromImages picks the image explicitly marked "front"; if none is
// marked (some releases only have approved miscellaneous scans), it falls
// back to the first approved image so a reference is still usable.
func frontFromImages(images []coverArtImage) coverArtRef {
	for _, img := range images {
		if img.Front {
			return refFromImage(img)
		}
	}
	for _, img := range images {
		if img.Approved {
			return refFromImage(img)
		}
	}
	return coverArtRef{}
}

func refFromImage(img coverArtImage) coverArtRef {
	ref := coverArtRef{URL: providerhttp.ValidURL(img.Image, "coverartarchive.org", ".archive.org")}
	switch {
	case img.Thumbnails.Small != "":
		ref.ThumbnailURL = providerhttp.ValidURL(img.Thumbnails.Small, "coverartarchive.org", ".archive.org")
	case img.Thumbnails.Large != "":
		ref.ThumbnailURL = providerhttp.ValidURL(img.Thumbnails.Large, "coverartarchive.org", ".archive.org")
	}
	return ref
}
