package news

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

type retentionFixture struct {
	db        *mongo.Database
	retention *mediaRetention
	now       time.Time
}

func newRetentionFixture(t *testing.T, days int) *retentionFixture {
	t.Helper()
	db := testMongoClient(t).Database("bp_ret_" + strings.ToLower(t.Name()[len("TestRetention"):][:3]))
	t.Cleanup(func() { db.Drop(context.Background()) })
	media := newMediaStore(db, nil, mediaOptions{})
	r := newMediaRetention(media, db.Collection("articles"), days)
	r.pause = 0
	r.batch = 2
	f := &retentionFixture{db: db, retention: r, now: time.Now()}
	r.now = func() time.Time { return f.now }
	return f
}

// addImage stores a file with the given age and an article that references it.
func (f *retentionFixture) addImage(t *testing.T, id string, ageDays int) {
	t.Helper()
	ctx := context.Background()
	if err := f.retention.bucket.UploadFromStreamWithID(ctx, id, id+".jpg", bytes.NewReader([]byte("12345")), options.GridFSUpload()); err != nil {
		t.Fatal(err)
	}
	uploaded := f.now.Add(-time.Duration(ageDays) * hoursPerDay)
	if _, err := f.retention.files.UpdateOne(ctx, bson.M{"_id": id}, bson.M{"$set": bson.M{"uploadDate": uploaded}}); err != nil {
		t.Fatal(err)
	}
	art := bson.M{"_id": "a-" + id, "title": "keep me", "image": bson.M{"id": id}}
	if _, err := f.retention.articles.InsertOne(ctx, art); err != nil {
		t.Fatal(err)
	}
}

func (f *retentionFixture) hasFile(t *testing.T, id string) bool {
	t.Helper()
	n, err := f.retention.files.CountDocuments(context.Background(), bson.M{"_id": id})
	if err != nil {
		t.Fatal(err)
	}
	return n == 1
}

func (f *retentionFixture) article(t *testing.T, id string) bson.M {
	t.Helper()
	var doc bson.M
	if err := f.retention.articles.FindOne(context.Background(), bson.M{"_id": "a-" + id}).Decode(&doc); err != nil {
		t.Fatal(err)
	}
	return doc
}

func TestRetentionDeletesOldImagesInBatchesAndClearsArticles(t *testing.T) {
	f := newRetentionFixture(t, 30)
	for _, id := range []string{"old1", "old2", "old3", "old4", "old5"} {
		f.addImage(t, id, 45)
	}
	f.addImage(t, "fresh", 3)
	stats, err := f.retention.Run(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if stats.Files != 5 || stats.Bytes != 25 || stats.Articles != 5 {
		t.Fatalf("stats = %+v", stats)
	}
	for _, id := range []string{"old1", "old5"} {
		if f.hasFile(t, id) {
			t.Fatalf("%s still stored", id)
		}
		art := f.article(t, id)
		if _, has := art["image"]; has || art["title"] != "keep me" {
			t.Fatalf("article not cleaned correctly: %v", art)
		}
	}
	if !f.hasFile(t, "fresh") {
		t.Fatal("recent file was deleted")
	}
	if _, has := f.article(t, "fresh")["image"]; !has {
		t.Fatal("recent article lost its image")
	}
	again, err := f.retention.Run(context.Background())
	if err != nil || again.Files != 0 {
		t.Fatalf("second run not idempotent: %+v %v", again, err)
	}
}

func TestRetentionDisabledAtZeroDays(t *testing.T) {
	f := newRetentionFixture(t, 0)
	f.addImage(t, "ancient", 4000)
	stats, err := f.retention.Run(context.Background())
	if err != nil || stats.Files != 0 || !f.hasFile(t, "ancient") {
		t.Fatalf("zero days must keep everything: %+v %v", stats, err)
	}
}

func TestRetentionStopsOnCancelledContext(t *testing.T) {
	f := newRetentionFixture(t, 30)
	f.addImage(t, "old", 60)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := f.retention.Run(ctx); err == nil || !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v", err)
	}
}
