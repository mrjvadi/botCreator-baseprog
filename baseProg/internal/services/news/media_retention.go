package news

import (
	"context"
	"errors"
	"fmt"
	"log"
	"time"

	"github.com/redis/go-redis/v9"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

const (
	mediaRetentionInterval = 24 * time.Hour
	// mediaRetentionMinGap lets a restart inside the same day skip the run.
	mediaRetentionMinGap  = 20 * time.Hour
	mediaRetentionKey     = "news:media_retention:last_run"
	mediaRetentionBatch   = 500
	mediaRetentionPause   = 200 * time.Millisecond
	mediaRetentionTimeout = 2 * time.Hour
	mediaRetentionIndex   = "image_id_1"
	hoursPerDay           = 24 * time.Hour
)

// retentionStats is the one-line summary of a run.
type retentionStats struct {
	Files    int
	Bytes    int64
	Articles int64
}

// mediaRetention deletes stored images older than a number of days and clears
// the image field of every article that pointed at them. Article text stays.
type mediaRetention struct {
	bucket   *mongo.GridFSBucket
	files    *mongo.Collection
	articles *mongo.Collection
	days     int
	batch    int
	pause    time.Duration
	now      func() time.Time
}

func newMediaRetention(media *mediaStore, articles *mongo.Collection, days int) *mediaRetention {
	return &mediaRetention{
		bucket: media.bucket, files: media.files, articles: articles, days: days,
		batch: mediaRetentionBatch, pause: mediaRetentionPause, now: time.Now,
	}
}

type expiredFile struct {
	ID     string `bson:"_id"`
	Length int64  `bson:"length"`
}

// Run removes expired images in bounded batches until none are left. Articles
// are updated before their file is deleted, so an article never points at a
// missing file, and a crash between the two steps is repaired by the next run.
func (r *mediaRetention) Run(ctx context.Context) (retentionStats, error) {
	var stats retentionStats
	if r.days <= 0 {
		return stats, nil
	}
	r.ensureIndex(ctx)
	cutoff := r.now().UTC().Add(-time.Duration(r.days) * hoursPerDay)
	for {
		batch, err := r.expired(ctx, cutoff)
		if err != nil || len(batch) == 0 {
			return stats, err
		}
		if err := r.removeBatch(ctx, batch, &stats); err != nil {
			return stats, err
		}
		select {
		case <-ctx.Done():
			return stats, ctx.Err()
		case <-time.After(r.pause):
		}
	}
}

func (r *mediaRetention) expired(ctx context.Context, cutoff time.Time) ([]expiredFile, error) {
	opts := options.Find().SetProjection(bson.M{"_id": 1, "length": 1}).SetSort(bson.M{"uploadDate": 1}).SetLimit(int64(r.batch))
	cur, err := r.files.Find(ctx, bson.M{"uploadDate": bson.M{"$lt": cutoff}}, opts)
	if err != nil {
		return nil, fmt.Errorf("news media retention: list: %w", err)
	}
	var out []expiredFile
	if err := cur.All(ctx, &out); err != nil {
		return nil, fmt.Errorf("news media retention: read: %w", err)
	}
	return out, nil
}

func (r *mediaRetention) removeBatch(ctx context.Context, batch []expiredFile, stats *retentionStats) error {
	mediaMu.Lock()
	defer mediaMu.Unlock()
	// Recheck expiry under the lock: an image re-saved (touched)
	// after listing is no longer expired and must survive.
	cutoff := r.now().UTC().Add(-time.Duration(r.days) * hoursPerDay)
	live := batch[:0]
	for _, f := range batch {
		var doc struct {
			UploadDate time.Time `bson:"uploadDate"`
		}
		if err := r.files.FindOne(ctx, bson.M{"_id": f.ID}).Decode(&doc); err != nil {
			continue
		}
		if doc.UploadDate.Before(cutoff) {
			live = append(live, f)
		}
	}
	batch = live
	ids := make([]string, len(batch))
	for i, f := range batch {
		ids[i] = f.ID
	}
	res, err := r.articles.UpdateMany(ctx, bson.M{"image.id": bson.M{"$in": ids}}, bson.M{"$unset": bson.M{"image": ""}})
	if err != nil {
		return fmt.Errorf("news media retention: clear article images: %w", err)
	}
	stats.Articles += res.ModifiedCount
	for _, f := range batch {
		if err := r.bucket.Delete(ctx, f.ID); err != nil && !errors.Is(err, mongo.ErrFileNotFound) {
			return fmt.Errorf("news media retention: delete %s: %w", f.ID, err)
		}
		stats.Files++
		stats.Bytes += f.Length
	}
	return nil
}

// ensureIndex makes the per-batch article lookup an index scan. Failure only
// slows the run, so it is logged and ignored.
func (r *mediaRetention) ensureIndex(ctx context.Context) {
	model := mongo.IndexModel{
		Keys:    bson.D{{Key: "image.id", Value: 1}},
		Options: options.Index().SetName(mediaRetentionIndex).SetPartialFilterExpression(bson.M{"image.id": bson.M{"$exists": true}}),
	}
	if _, err := r.articles.Indexes().CreateOne(ctx, model); err != nil {
		log.Printf("news: media retention index: %v", err)
	}
}

const defaultArticleRetentionDays = 90

// articleRetention deletes articles older than a bounded number of
// days (by discovered_at, falling back to published_at for legacy
// documents) in bounded batches, so article storage cannot grow
// without limit under the 2 GB disk cap (NEWS-15, DISK-01).
type articleRetention struct {
	articles *mongo.Collection
	days     int
	batch    int
	now      func() time.Time
}

func newArticleRetention(articles *mongo.Collection, days int) *articleRetention {
	if days <= 0 {
		days = defaultArticleRetentionDays
	}
	return &articleRetention{articles: articles, days: days, batch: mediaRetentionBatch, now: time.Now}
}

func (r *articleRetention) Run(ctx context.Context) (int64, error) {
	cutoff := r.now().UTC().AddDate(0, 0, -r.days)
	filter := bson.M{"$or": []bson.M{
		{"discovered_at": bson.M{"$lt": cutoff}},
		{"discovered_at": bson.M{"$exists": false}, "published_at": bson.M{"$gt": "", "$lt": cutoff.Format("2006-01-02 15:04:05")}},
	}}
	var deleted int64
	for {
		cur, err := r.articles.Find(ctx, filter, options.Find().SetProjection(bson.M{"_id": 1}).SetLimit(int64(r.batch)))
		if err != nil {
			return deleted, err
		}
		var docs []struct {
			ID string `bson:"_id"`
		}
		err = cur.All(ctx, &docs)
		cur.Close(ctx)
		if err != nil {
			return deleted, err
		}
		if len(docs) == 0 {
			return deleted, nil
		}
		ids := make([]string, len(docs))
		for i, d := range docs {
			ids[i] = d.ID
		}
		res, err := r.articles.DeleteMany(ctx, bson.M{"_id": bson.M{"$in": ids}})
		if err != nil {
			return deleted, err
		}
		deleted += res.DeletedCount
		if len(docs) < r.batch {
			return deleted, nil
		}
	}
}

// mediaRetentionAgent is the daily trigger for media and article retention.
type mediaRetentionAgent struct {
	retention *mediaRetention // nil when media expiry is disabled
	articles  *articleRetention
	redis     *redis.Client // nil disables the restart guard
}

func (a *mediaRetentionAgent) Name() string            { return "media-retention" }
func (a *mediaRetentionAgent) Interval() time.Duration { return mediaRetentionInterval }

func (a *mediaRetentionAgent) Run(ctx context.Context) error {
	if a.redis != nil {
		if last, err := a.redis.Get(ctx, mediaRetentionKey).Time(); err == nil && time.Since(last) < mediaRetentionMinGap {
			return nil
		}
	}
	ctx, cancel := context.WithTimeout(ctx, mediaRetentionTimeout)
	defer cancel()
	if a.retention != nil {
		stats, err := a.retention.Run(ctx)
		log.Printf("news: media retention (%d days): deleted %d files, freed %d bytes, cleared %d article images", a.retention.days, stats.Files, stats.Bytes, stats.Articles)
		if err != nil {
			return err
		}
	}
	if a.articles != nil {
		deleted, err := a.articles.Run(ctx)
		log.Printf("news: article retention (%d days): deleted %d articles", a.articles.days, deleted)
		if err != nil {
			return err
		}
	}
	if a.redis != nil {
		a.redis.Set(ctx, mediaRetentionKey, time.Now().UTC().Format(time.RFC3339Nano), 0)
	}
	return nil
}
