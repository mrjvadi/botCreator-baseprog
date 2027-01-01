package movies

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"

	"baseprog/internal/platform/diskcap"
)

type Store struct{ movies, changes, cursors *mongo.Collection }

func NewStore(ctx context.Context, db *mongo.Database) (*Store, error) {
	s := &Store{movies: db.Collection("movies"), changes: db.Collection("movie_changes"), cursors: db.Collection("movie_cursors")}
	indexes := []mongo.IndexModel{
		{Keys: bson.D{{Key: "title", Value: "text"}, {Key: "original_title", Value: "text"}, {Key: "cast_tokens", Value: "text"}, {Key: "crew_tokens", Value: "text"}, {Key: "genre_tokens", Value: "text"}}, Options: options.Index().SetName("movie_text").SetDefaultLanguage("none").SetLanguageOverride("text_index_language")},
		{Keys: bson.D{{Key: "release_date", Value: -1}}}, {Keys: bson.D{{Key: "region", Value: 1}, {Key: "release_date", Value: -1}}}, {Keys: bson.D{{Key: "updated_at", Value: -1}}},
		{Keys: bson.D{{Key: "trending", Value: 1}, {Key: "popularity", Value: -1}}}, {Keys: bson.D{{Key: "upcoming", Value: 1}, {Key: "release_date", Value: 1}}},
	}
	if _, err := s.movies.Indexes().CreateMany(ctx, indexes); err != nil {
		return nil, fmt.Errorf("movies store: indexes: %w", err)
	}
	if _, err := s.changes.Indexes().CreateOne(ctx, mongo.IndexModel{Keys: bson.D{{Key: "created_at", Value: -1}}}); err != nil {
		return nil, fmt.Errorf("movies store: changes index: %w", err)
	}
	return s, nil
}

func (s *Store) UpsertAll(ctx context.Context, movies map[int64]Movie) (map[int64]Movie, error) {
	// LAW-BASEPROG-DISK-01: reject before writing past the cap.
	var incoming int64
	for _, m := range movies {
		incoming += diskcap.EstimateBytes(m)
	}
	if err := diskcap.CheckMongoCached(ctx, s.movies.Database(), incoming); err != nil {
		return nil, err
	}
	changed := make(map[int64]Movie, len(movies))
	opts := options.FindOneAndReplace().SetUpsert(true).SetReturnDocument(options.Before)
	for id, movie := range movies {
		var before Movie
		err := s.movies.FindOneAndReplace(ctx, bson.M{"_id": id}, movie, opts).Decode(&before)
		switch {
		case errors.Is(err, mongo.ErrNoDocuments):
			changed[id] = movie
		case err != nil:
			return nil, fmt.Errorf("movies store: upsert %d: %w", id, err)
		case !equivalentMovie(before, movie):
			changed[id] = movie
		}
	}
	return changed, nil
}

func equivalentMovie(a, b Movie) bool {
	a.SourceFetchedAt, a.UpdatedAt = time.Time{}, time.Time{}
	b.SourceFetchedAt, b.UpdatedAt = time.Time{}, time.Time{}
	return a == b
}

func (s *Store) Get(ctx context.Context, id int64) (Movie, bool, error) {
	var m Movie
	err := s.movies.FindOne(ctx, bson.M{"_id": id}).Decode(&m)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return Movie{}, false, nil
	}
	if err != nil {
		return Movie{}, false, fmt.Errorf("movies store: get %d: %w", id, err)
	}
	return m, true, nil
}

func (s *Store) Query(ctx context.Context, f Filter) ([]MovieSummary, error) {
	if f.Limit <= 0 {
		f.Limit = 100
	}
	if f.Limit > 200 {
		f.Limit = 200
	}
	q := bson.M{}
	if strings.TrimSpace(f.Query) != "" {
		q["$text"] = bson.M{"$search": strings.TrimSpace(f.Query)}
	}
	if f.Language != "" {
		q["language"] = f.Language
	}
	if f.Region != "" {
		q["region"] = f.Region
	}
	if f.Genre != "" {
		q["genre_tokens"] = bson.M{"$regex": regexpQuoteToken(f.Genre), "$options": "i"}
	}
	if f.Person != "" {
		q["$or"] = []bson.M{{"cast_tokens": bson.M{"$regex": regexpQuoteToken(f.Person), "$options": "i"}}, {"crew_tokens": bson.M{"$regex": regexpQuoteToken(f.Person), "$options": "i"}}}
	}
	if f.Year != "" {
		q["release_date"] = bson.M{"$regex": "^" + regexpQuoteToken(f.Year)}
	}
	if f.Mode == "trending" {
		q["trending"] = true
	}
	if f.Mode == "upcoming" {
		q["upcoming"] = true
	}
	if f.Mode == "now_playing" {
		q["now_playing"] = true
	}
	sort := bson.D{{Key: "release_date", Value: -1}}
	if f.Mode == "trending" {
		sort = bson.D{{Key: "popularity", Value: -1}}
	}
	if f.Mode == "upcoming" {
		sort = bson.D{{Key: "release_date", Value: 1}}
	}
	projection := bson.M{"overview": 0, "genres_json": 0, "credits_json": 0, "genre_tokens": 0, "cast_tokens": 0, "crew_tokens": 0}
	cur, err := s.movies.Find(ctx, q, options.Find().SetProjection(projection).SetSort(sort).SetSkip(int64(max(f.Skip, 0))).SetLimit(int64(f.Limit)))
	if err != nil {
		return nil, fmt.Errorf("movies store: query: %w", err)
	}
	defer cur.Close(ctx)
	var out []MovieSummary
	if err := cur.All(ctx, &out); err != nil {
		return nil, fmt.Errorf("movies store: decode: %w", err)
	}
	return out, nil
}

// ModeResets returns existing dynamic-list movies that disappeared from the
// current snapshot, with their list flags cleared. The caller includes these
// documents in the same atomic per-document UpsertAll batch as the snapshot.
func (s *Store) ModeResets(ctx context.Context, snapshot map[int64]Movie) (map[int64]Movie, error) {
	q := bson.M{"$or": []bson.M{{"trending": true}, {"upcoming": true}, {"now_playing": true}}}
	cur, err := s.movies.Find(ctx, q)
	if err != nil {
		return nil, fmt.Errorf("movies store: mode resets: %w", err)
	}
	defer cur.Close(ctx)
	var current []Movie
	if err := cur.All(ctx, &current); err != nil {
		return nil, fmt.Errorf("movies store: mode resets decode: %w", err)
	}
	out := make(map[int64]Movie)
	for _, movie := range current {
		if _, stillPresent := snapshot[movie.ID]; stillPresent {
			continue
		}
		movie.Trending, movie.Upcoming, movie.NowPlaying = false, false, false
		movie.UpdatedAt = time.Now().UTC()
		out[movie.ID] = movie
	}
	return out, nil
}

func regexpQuoteToken(s string) string {
	replacer := strings.NewReplacer(`\`, `\\`, `.`, `\.`, `+`, `\+`, `*`, `\*`, `?`, `\?`, `(`, `\(`, `)`, `\)`, `[`, `\[`, `]`, `\]`, `{`, `\{`, `}`, `\}`, `^`, `\^`, `$`, `\$`, `|`, `\|`)
	return replacer.Replace(strings.TrimSpace(s))
}

func (s *Store) RecordChanges(ctx context.Context, changed map[int64]Movie) error {
	if len(changed) == 0 {
		return nil
	}
	docs := make([]any, 0, len(changed))
	now := time.Now().UTC()
	for id, m := range changed {
		kind := "updated"
		docs = append(docs, ChangeRecord{ID: fmt.Sprintf("%d:%d", id, now.UnixNano()), MovieID: id, Kind: kind, Movie: m.Summary(), CreatedAt: now})
	}
	if err := diskcap.CheckMongoCached(ctx, s.changes.Database(), int64(len(docs))*1024); err != nil {
		return err
	}
	_, err := s.changes.InsertMany(ctx, docs)
	if err != nil {
		return fmt.Errorf("movies store: record changes: %w", err)
	}
	return nil
}
func (s *Store) Changes(ctx context.Context, limit, skip int) ([]ChangeRecord, error) {
	if limit <= 0 {
		limit = 100
	}
	if limit > 200 {
		limit = 200
	}
	cur, err := s.changes.Find(ctx, bson.M{}, options.Find().SetSort(bson.D{{Key: "created_at", Value: -1}}).SetSkip(int64(max(skip, 0))).SetLimit(int64(limit)))
	if err != nil {
		return nil, err
	}
	defer cur.Close(ctx)
	var out []ChangeRecord
	if err := cur.All(ctx, &out); err != nil {
		return nil, err
	}
	return out, nil
}

func (s *Store) Cursor(ctx context.Context) (time.Time, bool, error) {
	var doc struct {
		At time.Time `bson:"at"`
	}
	err := s.cursors.FindOne(ctx, bson.M{"_id": "tmdb"}).Decode(&doc)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return time.Time{}, false, nil
	}
	if err != nil {
		return time.Time{}, false, err
	}
	return doc.At, true, nil
}
func (s *Store) SetCursor(ctx context.Context, at time.Time) error {
	if err := diskcap.CheckMongoCached(ctx, s.cursors.Database(), 512); err != nil {
		return err
	}
	_, err := s.cursors.UpdateOne(ctx, bson.M{"_id": "tmdb"}, bson.M{"$set": bson.M{"at": at.UTC()}}, options.UpdateOne().SetUpsert(true))
	return err
}
