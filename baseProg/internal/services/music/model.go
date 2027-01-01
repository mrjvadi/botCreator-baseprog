package music

import "time"

type Artist struct {
	ID        string    `json:"id" bson:"_id"`
	Name      string    `json:"name" bson:"name"`
	SortName  string    `json:"sort_name,omitempty" bson:"sort_name,omitempty"`
	Country   string    `json:"country,omitempty" bson:"country,omitempty"`
	Type      string    `json:"type,omitempty" bson:"type,omitempty"`
	Source    string    `json:"source" bson:"source"`
	UpdatedAt time.Time `json:"updated_at" bson:"updated_at"`
}
type Recording struct {
	ID               string    `json:"id" bson:"_id"`
	Title            string    `json:"title" bson:"title"`
	ArtistMBIDsJSON  string    `json:"artist_mbids_json,omitempty" bson:"artist_mbids_json,omitempty"`
	ArtistNames      string    `json:"artist_names,omitempty" bson:"artist_names,omitempty"`
	ReleaseMBIDsJSON string    `json:"release_mbids_json,omitempty" bson:"release_mbids_json,omitempty"`
	AlbumTitle       string    `json:"album_title,omitempty" bson:"album_title,omitempty"`
	ISRCsJSON        string    `json:"isrcs_json,omitempty" bson:"isrcs_json,omitempty"`
	DurationMS       int64     `json:"duration_ms,omitempty" bson:"duration_ms,omitempty"`
	Source           string    `json:"source" bson:"source"`
	UpdatedAt        time.Time `json:"updated_at" bson:"updated_at"`
}
type Release struct {
	ID                string    `json:"id" bson:"_id"`
	Title             string    `json:"title" bson:"title"`
	ArtistCreditsJSON string    `json:"artist_credits_json,omitempty" bson:"artist_credits_json,omitempty"`
	ArtistNames       string    `json:"artist_names,omitempty" bson:"artist_names,omitempty"`
	Date              string    `json:"date,omitempty" bson:"date,omitempty"`
	Country           string    `json:"country,omitempty" bson:"country,omitempty"`
	Language          string    `json:"language,omitempty" bson:"language,omitempty"`
	LabelNames        string    `json:"label_names,omitempty" bson:"label_names,omitempty"`
	Status            string    `json:"status,omitempty" bson:"status,omitempty"`
	TrackIDsJSON      string    `json:"track_ids_json,omitempty" bson:"track_ids_json,omitempty"`
	CoverArtURL       string    `json:"cover_art_url,omitempty" bson:"cover_art_url,omitempty"`
	Source            string    `json:"source" bson:"source"`
	UpdatedAt         time.Time `json:"updated_at" bson:"updated_at"`
}
type ReleaseSummary struct {
	ID          string    `json:"id" bson:"_id"`
	Title       string    `json:"title" bson:"title"`
	ArtistNames string    `json:"artist_names,omitempty" bson:"artist_names,omitempty"`
	Date        string    `json:"date,omitempty" bson:"date,omitempty"`
	Country     string    `json:"country,omitempty" bson:"country,omitempty"`
	Language    string    `json:"language,omitempty" bson:"language,omitempty"`
	LabelNames  string    `json:"label_names,omitempty" bson:"label_names,omitempty"`
	Status      string    `json:"status,omitempty" bson:"status,omitempty"`
	CoverArtURL string    `json:"cover_art_url,omitempty" bson:"cover_art_url,omitempty"`
	Source      string    `json:"source" bson:"source"`
	UpdatedAt   time.Time `json:"updated_at" bson:"updated_at"`
}

func (r Release) Summary() ReleaseSummary {
	return ReleaseSummary{ID: r.ID, Title: r.Title, ArtistNames: r.ArtistNames, Date: r.Date, Country: r.Country, Language: r.Language, LabelNames: r.LabelNames, Status: r.Status, CoverArtURL: r.CoverArtURL, Source: r.Source, UpdatedAt: r.UpdatedAt}
}

type Filter struct {
	Query, Artist, Label, ISRC, Country, Language, From, To, Mode string
	Limit, Skip                                                   int
}
type Change struct {
	ID        string         `json:"id" bson:"_id"`
	Kind      string         `json:"kind" bson:"kind"`
	Release   ReleaseSummary `json:"release" bson:"release"`
	CreatedAt time.Time      `json:"created_at" bson:"created_at"`
}
