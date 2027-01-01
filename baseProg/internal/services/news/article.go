package news

import "time"

const (
	ExtractionMetadataOnly = "metadata_only"
	ExtractionExtracted    = "extracted"
	ExtractionRobotsDenied = "robots_denied"
	ExtractionUnsupported  = "unsupported"
	ExtractionFailed       = "failed"
)

type MediaRef struct {
	ID          string `json:"id,omitempty" bson:"id,omitempty"`
	OriginalURL string `json:"original_url,omitempty" bson:"original_url,omitempty"`
	ContentType string `json:"content_type,omitempty" bson:"content_type,omitempty"`
	Size        int64  `json:"size,omitempty" bson:"size,omitempty"`
	Width       int    `json:"width,omitempty" bson:"width,omitempty"`
	Height      int    `json:"height,omitempty" bson:"height,omitempty"`
}

// Article remains comparable so Store.UpsertAll can atomically replace and
// compare the previous document without a second read.
type Article struct {
	ID           string `json:"id" bson:"_id"`
	Title        string `json:"title" bson:"title"`
	URL          string `json:"url" bson:"url"`
	CanonicalURL string `json:"canonical_url,omitempty" bson:"canonical_url,omitempty"`
	DiscoveryURL string `json:"discovery_url,omitempty" bson:"discovery_url,omitempty"`
	Source       string `json:"source" bson:"source"`
	Publisher    string `json:"publisher,omitempty" bson:"publisher,omitempty"`
	Country      string `json:"country,omitempty" bson:"country,omitempty"`
	Language     string `json:"language,omitempty" bson:"language,omitempty"`
	Feed         string `json:"feed,omitempty" bson:"feed,omitempty"`
	Summary      string `json:"summary,omitempty" bson:"summary,omitempty"`
	// LicenseMode/Attribution travel with every view and event
	// (LAW-BASEPROG-NEWS-22). FullTextAllowed/ImageAllowed record the
	// explicit per-feed grant; without them content and image are
	// stripped on write and on read.
	LicenseMode     string `json:"license_mode" bson:"license_mode"`
	Attribution     string `json:"attribution,omitempty" bson:"attribution,omitempty"`
	FullTextAllowed bool   `json:"full_text_allowed,omitempty" bson:"full_text_allowed,omitempty"`
	ImageAllowed    bool   `json:"image_allowed,omitempty" bson:"image_allowed,omitempty"`
	ContentText     string `json:"content_text,omitempty" bson:"content_text,omitempty"`
	// ContentHTML is derived from ContentText on read, never stored:
	// one stored copy of the body, not two (D2-P2-17).
	ContentHTML      string    `json:"content_html,omitempty" bson:"-"`
	ExtractionStatus string    `json:"extraction_status" bson:"extraction_status"`
	ExtractionError  string    `json:"-" bson:"extraction_error,omitempty"`
	Image            MediaRef  `json:"image,omitempty" bson:"image,omitempty"`
	PublishedAt      string    `json:"published_at" bson:"published_at"`
	DiscoveredAt     time.Time `json:"discovered_at,omitempty" bson:"discovered_at,omitempty"`
	FetchedAt        time.Time `json:"fetched_at,omitempty" bson:"fetched_at,omitempty"`
}

type ArticleSummary struct {
	ID               string    `json:"id" bson:"_id"`
	Title            string    `json:"title" bson:"title"`
	URL              string    `json:"url" bson:"url"`
	Source           string    `json:"source" bson:"source"`
	Publisher        string    `json:"publisher,omitempty" bson:"publisher,omitempty"`
	Country          string    `json:"country,omitempty" bson:"country,omitempty"`
	Language         string    `json:"language,omitempty" bson:"language,omitempty"`
	Summary          string    `json:"summary,omitempty" bson:"summary,omitempty"`
	LicenseMode      string    `json:"license_mode" bson:"license_mode"`
	Attribution      string    `json:"attribution,omitempty" bson:"attribution,omitempty"`
	FullTextAllowed  bool      `json:"full_text_allowed,omitempty" bson:"full_text_allowed,omitempty"`
	ImageAllowed     bool      `json:"image_allowed,omitempty" bson:"image_allowed,omitempty"`
	ExtractionStatus string    `json:"extraction_status" bson:"extraction_status"`
	Image            MediaRef  `json:"image,omitempty" bson:"image,omitempty"`
	PublishedAt      string    `json:"published_at" bson:"published_at"`
	DiscoveredAt     time.Time `json:"discovered_at,omitempty" bson:"discovered_at,omitempty"`
}

func (a Article) SummaryView() ArticleSummary {
	a = enforceLicense(a)
	return ArticleSummary{
		ID: a.ID, Title: a.Title, URL: a.URL, Source: a.Source,
		Publisher: a.Publisher, Country: a.Country, Language: a.Language,
		Summary: a.Summary, LicenseMode: a.LicenseMode, Attribution: a.Attribution,
		FullTextAllowed: a.FullTextAllowed, ImageAllowed: a.ImageAllowed,
		ExtractionStatus: a.ExtractionStatus,
		Image:            a.Image, PublishedAt: a.PublishedAt, DiscoveredAt: a.DiscoveredAt,
	}
}

type SearchFilter struct {
	Query      string
	Language   string
	Country    string
	Publisher  string
	Status     string
	From       string
	To         string
	Limit      int
	Skip       int
	HasContent *bool
}
