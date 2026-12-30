package movies

import "time"

type Movie struct {
	ID               int64     `json:"id" bson:"_id"`
	Title            string    `json:"title" bson:"title"`
	OriginalTitle    string    `json:"original_title,omitempty" bson:"original_title,omitempty"`
	Overview         string    `json:"overview,omitempty" bson:"overview,omitempty"`
	ReleaseDate      string    `json:"release_date,omitempty" bson:"release_date,omitempty"`
	Status           string    `json:"status,omitempty" bson:"status,omitempty"`
	Language         string    `json:"language,omitempty" bson:"language,omitempty"`
	OriginalLanguage string    `json:"original_language,omitempty" bson:"original_language,omitempty"`
	Region           string    `json:"region,omitempty" bson:"region,omitempty"`
	Popularity       float64   `json:"popularity,omitempty" bson:"popularity,omitempty"`
	VoteAverage      float64   `json:"vote_average,omitempty" bson:"vote_average,omitempty"`
	VoteCount        int64     `json:"vote_count,omitempty" bson:"vote_count,omitempty"`
	PosterPath       string    `json:"poster_path,omitempty" bson:"poster_path,omitempty"`
	BackdropPath     string    `json:"backdrop_path,omitempty" bson:"backdrop_path,omitempty"`
	PosterURL        string    `json:"poster_url,omitempty" bson:"poster_url,omitempty"`
	BackdropURL      string    `json:"backdrop_url,omitempty" bson:"backdrop_url,omitempty"`
	Attribution      string    `json:"attribution,omitempty" bson:"attribution,omitempty"`
	GenresJSON       string    `json:"genres_json,omitempty" bson:"genres_json,omitempty"`
	CreditsJSON      string    `json:"credits_json,omitempty" bson:"credits_json,omitempty"`
	GenreTokens      string    `json:"-" bson:"genre_tokens,omitempty"`
	CastTokens       string    `json:"-" bson:"cast_tokens,omitempty"`
	CrewTokens       string    `json:"-" bson:"crew_tokens,omitempty"`
	Trending         bool      `json:"trending,omitempty" bson:"trending,omitempty"`
	Upcoming         bool      `json:"upcoming,omitempty" bson:"upcoming,omitempty"`
	NowPlaying       bool      `json:"now_playing,omitempty" bson:"now_playing,omitempty"`
	Source           string    `json:"source" bson:"source"`
	SourceFetchedAt  time.Time `json:"source_fetched_at" bson:"source_fetched_at"`
	UpdatedAt        time.Time `json:"updated_at" bson:"updated_at"`
}

type MovieSummary struct {
	ID               int64     `json:"id" bson:"_id"`
	Title            string    `json:"title" bson:"title"`
	OriginalTitle    string    `json:"original_title,omitempty" bson:"original_title,omitempty"`
	ReleaseDate      string    `json:"release_date,omitempty" bson:"release_date,omitempty"`
	Language         string    `json:"language,omitempty" bson:"language,omitempty"`
	OriginalLanguage string    `json:"original_language,omitempty" bson:"original_language,omitempty"`
	Region           string    `json:"region,omitempty" bson:"region,omitempty"`
	Popularity       float64   `json:"popularity,omitempty" bson:"popularity,omitempty"`
	VoteAverage      float64   `json:"vote_average,omitempty" bson:"vote_average,omitempty"`
	VoteCount        int64     `json:"vote_count,omitempty" bson:"vote_count,omitempty"`
	PosterPath       string    `json:"poster_path,omitempty" bson:"poster_path,omitempty"`
	BackdropPath     string    `json:"backdrop_path,omitempty" bson:"backdrop_path,omitempty"`
	PosterURL        string    `json:"poster_url,omitempty" bson:"poster_url,omitempty"`
	BackdropURL      string    `json:"backdrop_url,omitempty" bson:"backdrop_url,omitempty"`
	Attribution      string    `json:"attribution,omitempty" bson:"attribution,omitempty"`
	Trending         bool      `json:"trending,omitempty" bson:"trending,omitempty"`
	Upcoming         bool      `json:"upcoming,omitempty" bson:"upcoming,omitempty"`
	NowPlaying       bool      `json:"now_playing,omitempty" bson:"now_playing,omitempty"`
	Source           string    `json:"source" bson:"source"`
	SourceFetchedAt  time.Time `json:"source_fetched_at" bson:"source_fetched_at"`
}

func (m Movie) Summary() MovieSummary {
	return MovieSummary{ID: m.ID, Title: m.Title, OriginalTitle: m.OriginalTitle, ReleaseDate: m.ReleaseDate, Language: m.Language, OriginalLanguage: m.OriginalLanguage, Region: m.Region, Popularity: m.Popularity, VoteAverage: m.VoteAverage, VoteCount: m.VoteCount, PosterPath: m.PosterPath, BackdropPath: m.BackdropPath, PosterURL: m.PosterURL, BackdropURL: m.BackdropURL, Attribution: m.Attribution, Trending: m.Trending, Upcoming: m.Upcoming, NowPlaying: m.NowPlaying, Source: m.Source, SourceFetchedAt: m.SourceFetchedAt}
}

type Filter struct {
	Query, Language, Region, Genre, Person, Year, Mode string
	Limit, Skip                                        int
}

type ChangeRecord struct {
	ID        string       `json:"id" bson:"_id"`
	MovieID   int64        `json:"movie_id" bson:"movie_id"`
	Kind      string       `json:"kind" bson:"kind"`
	Movie     MovieSummary `json:"movie" bson:"movie"`
	CreatedAt time.Time    `json:"created_at" bson:"created_at"`
}
