package news

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"mime"
	"net/http"
	"sync"
	"time"

	"baseprog/internal/platform/diskcap"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

// mediaMu serializes the stored-image write of Save against
// retention deletion in this process so the winner is deterministic
// (D2-P2-04); it is never held across the download. Retention also
// rechecks uploadDate under the lock before deleting.
var mediaMu sync.Mutex

type mediaStore struct {
	http   *safeHTTPClient
	bucket *mongo.GridFSBucket
	files  *mongo.Collection
	opts   mediaOptions
	now    func() time.Time
}

func newMediaStore(db *mongo.Database, client *safeHTTPClient, opts mediaOptions) *mediaStore {
	return &mediaStore{
		http:   client,
		bucket: db.GridFSBucket(options.GridFSBucket().SetName("news_media")),
		files:  db.Collection("news_media.files"),
		opts:   opts,
		now:    time.Now,
	}
}

// Save downloads an image, shrinks it and stores it in GridFS keyed by the
// SHA-256 of the downloaded bytes, so the same picture is stored once.
func (s *mediaStore) Save(ctx context.Context, rawURL string) (MediaRef, error) {
	// Download and shrink run OUTSIDE mediaMu (NEWS-15 round-2
	// amendment): one slow download never serializes every Save
	// and retention. Only the existing-check, upload-date touch
	// and GridFS write below run under the shared lock.
	resp, err := s.http.Get(ctx, rawURL, maxImageBytes)
	if err != nil {
		return MediaRef{}, err
	}
	detected := http.DetectContentType(resp.Body)
	declared, _, _ := mime.ParseMediaType(resp.ContentType)
	if !acceptedImageType(detected) || (declared != "" && !acceptedImageType(declared)) {
		return MediaRef{}, fmt.Errorf("news media: unsupported content type declared=%q detected=%q", declared, detected)
	}
	digestBytes := sha256.Sum256(resp.Body)
	digest := hex.EncodeToString(digestBytes[:])
	img, err := s.opts.optimize(resp.Body, detected)
	if err != nil {
		return MediaRef{}, err
	}
	mediaMu.Lock()
	defer mediaMu.Unlock()
	if ref, found, err := s.existing(ctx, digest); err != nil || found {
		return ref, err
	}
	ref := MediaRef{ID: digest, OriginalURL: rawURL, ContentType: img.ContentType, Size: int64(len(img.Body)), Width: img.Width, Height: img.Height}
	// Extension comes only from the detected real type, never the URL
	// (D2-P1-05).
	ext := imageExtension(img.ContentType)
	// LAW-BASEPROG-DISK-01: fail-closed before the image write.
	if err := diskcap.CheckMongo(ctx, s.files.Database(), int64(len(img.Body))); err != nil {
		return MediaRef{}, fmt.Errorf("news media: %w", err)
	}
	opts := options.GridFSUpload().SetMetadata(ref)
	if err := s.bucket.UploadFromStreamWithID(ctx, digest, digest+ext, bytes.NewReader(img.Body), opts); err != nil {
		if mongo.IsDuplicateKeyError(err) {
			return ref, nil
		}
		return MediaRef{}, fmt.Errorf("news media: GridFS upload: %w", err)
	}
	return ref, nil
}

// existing returns the stored reference for digest. A reused file gets its
// upload date refreshed so retention keeps it while new articles still show it.
func (s *mediaStore) existing(ctx context.Context, digest string) (MediaRef, bool, error) {
	var found struct {
		Metadata MediaRef `bson:"metadata"`
	}
	err := s.files.FindOne(ctx, bson.M{"_id": digest}).Decode(&found)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return MediaRef{}, false, nil
	}
	if err != nil {
		return MediaRef{}, false, err
	}
	// Best effort: a failed touch only risks an earlier expiry of a reused image.
	_, _ = s.files.UpdateOne(ctx, bson.M{"_id": digest}, bson.M{"$set": bson.M{"uploadDate": s.now().UTC()}})
	return found.Metadata, true, nil
}

func acceptedImageType(contentType string) bool {
	return contentType == "image/jpeg" || contentType == "image/png" || contentType == "image/webp"
}
func imageExtension(contentType string) string {
	switch contentType {
	case "image/jpeg":
		return ".jpg"
	case "image/png":
		return ".png"
	case "image/webp":
		return ".webp"
	}
	return ""
}
