package music

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"regexp"
	"strings"
	"time"

	"baseprog/internal/platform/diskcap"
)

type Store struct{ releases, recordings, artists, changes, cursors *mongo.Collection }

func NewStore(ctx context.Context, db *mongo.Database) (*Store, error) {
	s := &Store{releases: db.Collection("music_releases"), recordings: db.Collection("music_recordings"), artists: db.Collection("music_artists"), changes: db.Collection("music_changes"), cursors: db.Collection("music_cursors")}
	if _, err := s.releases.Indexes().CreateMany(ctx, []mongo.IndexModel{{Keys: bson.D{{Key: "date", Value: -1}}}, {Keys: bson.D{{Key: "country", Value: 1}, {Key: "date", Value: -1}}}, {Keys: bson.D{{Key: "artist_names", Value: "text"}, {Key: "title", Value: "text"}, {Key: "label_names", Value: "text"}, {Key: "cover_art_url", Value: "text"}}, Options: options.Index().SetDefaultLanguage("none").SetLanguageOverride("text_index_language")}}); err != nil {
		return nil, fmt.Errorf("music store indexes: %w", err)
	}
	if _, err := s.recordings.Indexes().CreateMany(ctx, []mongo.IndexModel{{Keys: bson.D{{Key: "title", Value: "text"}, {Key: "artist_names", Value: "text"}, {Key: "album_title", Value: "text"}, {Key: "isrcs_json", Value: "text"}}, Options: options.Index().SetDefaultLanguage("none").SetLanguageOverride("text_index_language")}, {Keys: bson.D{{Key: "updated_at", Value: -1}}}}); err != nil {
		return nil, err
	}
	if _, err := s.changes.Indexes().CreateMany(ctx, []mongo.IndexModel{{Keys: bson.D{{Key: "created_at", Value: -1}}}, {Keys: bson.D{{Key: "created_at", Value: 1}}, Options: options.Index().SetName("music_changes_ttl").SetExpireAfterSeconds(90 * 24 * 3600)}}); err != nil {
		return nil, err
	}
	if _, err := s.artists.Indexes().CreateMany(ctx, []mongo.IndexModel{{Keys: bson.D{{Key: "name", Value: "text"}, {Key: "sort_name", Value: "text"}}, Options: options.Index().SetDefaultLanguage("none").SetLanguageOverride("text_index_language")}, {Keys: bson.D{{Key: "updated_at", Value: -1}}}}); err != nil {
		return nil, err
	}
	return s, nil
}
func upsert[T any](ctx context.Context, coll *mongo.Collection, items map[string]T, equal func(T, T) bool) (map[string]T, map[string]bool, error) {
	// LAW-BASEPROG-DISK-01: reject before writing past the cap.
	if err := diskcap.CheckMongoCached(ctx, coll.Database(), diskcap.EstimateMapBytes(items)); err != nil {
		return nil, nil, err
	}
	changed := make(map[string]T)
	created := make(map[string]bool)
	opts := options.FindOneAndReplace().SetUpsert(true).SetReturnDocument(options.Before)
	for id, item := range items {
		var before T
		err := coll.FindOneAndReplace(ctx, bson.M{"_id": id}, item, opts).Decode(&before)
		if errors.Is(err, mongo.ErrNoDocuments) {
			changed[id] = item
			created[id] = true
		} else if err != nil {
			return changed, created, fmt.Errorf("music upsert %s: %w", id, err)
		} else if !equal(before, item) {
			changed[id] = item
		}
	}
	return changed, created, nil
}
func (s *Store) UpsertReleases(ctx context.Context, items map[string]Release) (map[string]Release, map[string]bool, error) {
	return upsert(ctx, s.releases, items, func(a, b Release) bool { a.UpdatedAt = time.Time{}; b.UpdatedAt = time.Time{}; return a == b })
}
func (s *Store) UpsertRecordings(ctx context.Context, items map[string]Recording) error {
	_, _, err := upsert(ctx, s.recordings, items, func(a, b Recording) bool { a.UpdatedAt = time.Time{}; b.UpdatedAt = time.Time{}; return a == b })
	return err
}
func (s *Store) UpsertArtists(ctx context.Context, items map[string]Artist) error {
	_, _, err := upsert(ctx, s.artists, items, func(a, b Artist) bool { a.UpdatedAt = time.Time{}; b.UpdatedAt = time.Time{}; return a == b })
	return err
}
func (s *Store) GetRelease(ctx context.Context, id string) (Release, bool, error) {
	var item Release
	err := s.releases.FindOne(ctx, bson.M{"_id": id}).Decode(&item)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return Release{}, false, nil
	}
	return item, err == nil, err
}
func (s *Store) GetRecording(ctx context.Context, id string) (Recording, bool, error) {
	var item Recording
	err := s.recordings.FindOne(ctx, bson.M{"_id": id}).Decode(&item)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return Recording{}, false, nil
	}
	return item, err == nil, err
}
func (s *Store) GetRecordingsByIDs(ctx context.Context, ids []string) ([]Recording, error) {
	if len(ids) == 0 {
		return []Recording{}, nil
	}
	cur, err := s.recordings.Find(ctx, bson.M{"_id": bson.M{"$in": ids}})
	if err != nil {
		return nil, err
	}
	defer cur.Close(ctx)
	var found []Recording
	if err := cur.All(ctx, &found); err != nil {
		return nil, err
	}
	byID := make(map[string]Recording, len(found))
	for _, r := range found {
		byID[r.ID] = r
	}
	out := []Recording{}
	for _, id := range ids {
		if r, ok := byID[id]; ok {
			out = append(out, r)
		}
	}
	return out, nil
}
func (s *Store) GetArtist(ctx context.Context, id string) (Artist, bool, error) {
	var item Artist
	err := s.artists.FindOne(ctx, bson.M{"_id": id}).Decode(&item)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return Artist{}, false, nil
	}
	return item, err == nil, err
}
func (s *Store) QueryReleases(ctx context.Context, f Filter) ([]ReleaseSummary, error) {
	if f.Limit <= 0 {
		f.Limit = 100
	}
	if f.Limit > 200 {
		f.Limit = 200
	}
	q := bson.M{}
	if f.Mode == "latest" {
		q["date"] = bson.M{"$lte": time.Now().UTC().Format("2006-01-02"), "$ne": ""}
	}
	if f.Query != "" {
		q["$text"] = bson.M{"$search": strings.TrimSpace(f.Query)}
	}
	if f.Artist != "" {
		q["artist_names"] = bson.M{"$regex": quote(f.Artist), "$options": "i"}
	}
	if f.Label != "" {
		q["label_names"] = bson.M{"$regex": quote(f.Label), "$options": "i"}
	}
	if f.Country != "" {
		q["country"] = f.Country
	}
	if f.Language != "" {
		q["language"] = f.Language
	}
	if f.ISRC != "" {
		cur, err := s.recordings.Find(ctx, bson.M{"isrcs_json": bson.M{"$regex": `"` + regexp.QuoteMeta(normalizeISRC(f.ISRC)) + `"`}}, options.Find().SetProjection(bson.M{"release_mbids_json": 1}).SetLimit(500))
		if err != nil {
			return nil, err
		}
		var recordings []Recording
		if err := cur.All(ctx, &recordings); err != nil {
			cur.Close(ctx)
			return nil, err
		}
		cur.Close(ctx)
		ids := make([]string, 0)
		seen := map[string]bool{}
		for _, recording := range recordings {
			var releaseIDs []string
			if json.Unmarshal([]byte(recording.ReleaseMBIDsJSON), &releaseIDs) == nil {
				for _, id := range releaseIDs {
					if !seen[id] {
						seen[id] = true
						ids = append(ids, id)
					}
				}
			}
		}
		if len(ids) == 0 {
			return []ReleaseSummary{}, nil
		}
		q["_id"] = bson.M{"$in": ids}
	}
	date := bson.M{}
	if f.Mode == "latest" {
		date["$lte"] = time.Now().UTC().Format("2006-01-02")
		date["$ne"] = ""
	}
	if f.From != "" {
		date["$gte"] = f.From
	}
	if f.To != "" && f.Mode != "latest" {
		date["$lte"] = f.To
	}
	if len(date) > 0 {
		q["date"] = date
	}
	cur, err := s.releases.Find(ctx, q, options.Find().SetProjection(bson.M{"artist_credits_json": 0, "track_ids_json": 0}).SetSort(bson.D{{Key: "date", Value: -1}}).SetSkip(int64(max(f.Skip, 0))).SetLimit(int64(f.Limit)))
	if err != nil {
		return nil, err
	}
	defer cur.Close(ctx)
	out := []ReleaseSummary{}
	if err := cur.All(ctx, &out); err != nil {
		return nil, err
	}
	return out, nil
}
func quote(s string) string {
	return regexp.QuoteMeta(strings.TrimSpace(s))
}

func normalizeISRC(s string) string {
	return strings.ToUpper(strings.NewReplacer("-", "", " ", "").Replace(strings.TrimSpace(s)))
}
func (s *Store) RecordChanges(ctx context.Context, items map[string]Release, created map[string]bool) error {
	if len(items) == 0 {
		return nil
	}
	now := time.Now().UTC()
	docs := make([]any, 0, len(items))
	for id, item := range items {
		kind := "updated"
		if created[id] {
			kind = "created"
		}
		docs = append(docs, Change{ID: id + ":" + fmt.Sprint(now.UnixNano()), Kind: kind, Release: item.Summary(), CreatedAt: now})
	}
	if err := diskcap.CheckMongoCached(ctx, s.changes.Database(), int64(len(docs))*1024); err != nil {
		return err
	}
	_, err := s.changes.InsertMany(ctx, docs)
	return err
}
func (s *Store) Changes(ctx context.Context, limit, skip int) ([]Change, error) {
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
	out := []Change{}
	err = cur.All(ctx, &out)
	return out, err
}
func (s *Store) Cursor(ctx context.Context) (time.Time, bool, error) {
	var d struct {
		At time.Time `bson:"at"`
	}
	err := s.cursors.FindOne(ctx, bson.M{"_id": "musicbrainz"}).Decode(&d)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return time.Time{}, false, nil
	}
	return d.At, err == nil, err
}
func (s *Store) SetCursor(ctx context.Context, at time.Time) error {
	if err := diskcap.CheckMongoCached(ctx, s.cursors.Database(), 512); err != nil {
		return err
	}
	_, err := s.cursors.UpdateOne(ctx, bson.M{"_id": "musicbrainz"}, bson.M{"$set": bson.M{"at": at.UTC()}}, options.UpdateOne().SetUpsert(true))
	return err
}
func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}
