package news

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestMediaRejectsNonImageBeforeStorage(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		w.Write([]byte("<html>not an image</html>"))
	}))
	defer server.Close()
	client := fixtureSafeClient(t, server, mapResolver{"image.test": net.ParseIP("93.184.216.34")})
	store := &mediaStore{http: client}
	if _, err := store.Save(context.Background(), "http://image.test/not-image"); err == nil {
		t.Fatal("HTML payload was accepted as an image")
	}
}

func TestMediaGridFSDeduplicatesByDigest(t *testing.T) {
	client := testMongoClient(t)
	db := client.Database("baseprog_media_test")
	t.Cleanup(func() { db.Drop(context.Background()) })
	img := image.NewRGBA(image.Rect(0, 0, 2, 3))
	img.Set(0, 0, color.RGBA{R: 255, A: 255})
	var payload bytes.Buffer
	if err := png.Encode(&payload, img); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		w.Write(payload.Bytes())
	}))
	defer server.Close()
	httpClient := fixtureSafeClient(t, server, mapResolver{"image.test": net.ParseIP("93.184.216.34")})
	store := newMediaStore(db, httpClient, mediaOptions{})
	first, err := store.Save(context.Background(), "http://image.test/image.png")
	if err != nil {
		t.Fatalf("first Save: %v", err)
	}
	second, err := store.Save(context.Background(), "http://image.test/image.png")
	if err != nil {
		t.Fatalf("second Save: %v", err)
	}
	if first.ID == "" || first.ID != second.ID || first.Width != 2 || first.Height != 3 {
		t.Fatalf("unexpected refs: first=%+v second=%+v", first, second)
	}
	count, err := db.Collection("news_media.files").CountDocuments(context.Background(), map[string]any{})
	if err != nil || count != 1 {
		t.Fatalf("files count=%d err=%v", count, err)
	}
}

func TestMediaSaveShrinksAndRefreshesReusedFile(t *testing.T) {
	client := testMongoClient(t)
	db := client.Database("bp_media_shrink")
	t.Cleanup(func() { db.Drop(context.Background()) })
	var payload bytes.Buffer
	if err := jpeg.Encode(&payload, noisyImage(2400, 1200, 255), &jpeg.Options{Quality: 95}); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/jpeg")
		w.Write(payload.Bytes())
	}))
	defer server.Close()
	store := newMediaStore(db, fixtureSafeClient(t, server, mapResolver{"image.test": net.ParseIP("93.184.216.34")}), mediaOptions{})
	ref, err := store.Save(context.Background(), "http://image.test/big.png")
	if err != nil {
		t.Fatal(err)
	}
	if ref.Width != 1280 || ref.Height != 640 || ref.ContentType != "image/jpeg" || ref.Size >= int64(payload.Len()) {
		t.Fatalf("ref not shrunk: %+v (original %d bytes)", ref, payload.Len())
	}
	var stored struct {
		Filename string `bson:"filename"`
		Length   int64  `bson:"length"`
	}
	if err := store.files.FindOne(context.Background(), map[string]any{"_id": ref.ID}).Decode(&stored); err != nil {
		t.Fatal(err)
	}
	if stored.Length != ref.Size || !strings.HasSuffix(stored.Filename, ".jpg") {
		t.Fatalf("stored file disagrees with ref: %+v", stored)
	}
	later := time.Now().Add(48 * time.Hour)
	store.now = func() time.Time { return later }
	if _, err := store.Save(context.Background(), "http://image.test/big.png"); err != nil {
		t.Fatal(err)
	}
	var touched struct {
		UploadDate time.Time `bson:"uploadDate"`
	}
	if err := store.files.FindOne(context.Background(), map[string]any{"_id": ref.ID}).Decode(&touched); err != nil {
		t.Fatal(err)
	}
	if touched.UploadDate.Before(later.Add(-time.Minute)) {
		t.Fatalf("reused file keeps old upload date %v", touched.UploadDate)
	}
}
