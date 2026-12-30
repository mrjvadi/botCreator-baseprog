package news

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"math/rand"
	"testing"
)

func noisyImage(w, h int, alpha uint8) *image.NRGBA {
	rng := rand.New(rand.NewSource(1))
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for i := 0; i < len(img.Pix); i += 4 {
		img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = uint8(rng.Intn(256)), uint8(rng.Intn(256)), uint8(rng.Intn(256)), alpha
	}
	return img
}

func encodePNG(t *testing.T, img image.Image) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestOptimizeDownscalesBigJPEG(t *testing.T) {
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, noisyImage(3000, 2000, 255), &jpeg.Options{Quality: 95}); err != nil {
		t.Fatal(err)
	}
	got, err := mediaOptions{}.optimize(buf.Bytes(), "image/jpeg")
	if err != nil {
		t.Fatal(err)
	}
	if got.ContentType != "image/jpeg" || got.Width != 1280 || got.Height != 853 {
		t.Fatalf("unexpected result: %s %dx%d", got.ContentType, got.Width, got.Height)
	}
	if len(got.Body) >= buf.Len() {
		t.Fatalf("not smaller: %d >= %d", len(got.Body), buf.Len())
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(got.Body))
	if err != nil || cfg.Width != got.Width || cfg.Height != got.Height {
		t.Fatalf("stored bytes disagree with metadata: %+v %v", cfg, err)
	}
}

func TestOptimizeKeepsOriginalWhenNotSmaller(t *testing.T) {
	original := encodePNG(t, image.NewNRGBA(image.Rect(0, 0, 2, 3)))
	got, err := mediaOptions{}.optimize(original, "image/png")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got.Body, original) || got.ContentType != "image/png" || got.Width != 2 || got.Height != 3 {
		t.Fatalf("small image was changed: %s %dx%d", got.ContentType, got.Width, got.Height)
	}
}

func TestOptimizeKeepsPNGTransparency(t *testing.T) {
	img := noisyImage(1600, 800, 255)
	img.SetNRGBA(0, 0, color.NRGBA{R: 1, G: 2, B: 3, A: 0})
	got, err := mediaOptions{}.optimize(encodePNG(t, img), "image/png")
	if err != nil {
		t.Fatal(err)
	}
	if got.ContentType != "image/png" || got.Width != 1280 || got.Height != 640 {
		t.Fatalf("unexpected result: %s %dx%d", got.ContentType, got.Width, got.Height)
	}
}

func TestOptimizeConvertsOpaquePNGToJPEG(t *testing.T) {
	original := encodePNG(t, noisyImage(1500, 1000, 255))
	got, err := mediaOptions{MaxSide: 800, JPEGQuality: 70}.optimize(original, "image/png")
	if err != nil {
		t.Fatal(err)
	}
	if got.ContentType != "image/jpeg" || got.Width != 800 || got.Height != 533 || len(got.Body) >= len(original) {
		t.Fatalf("unexpected result: %s %dx%d %d bytes", got.ContentType, got.Width, got.Height, len(got.Body))
	}
}

func TestOptimizeRefusesDecompressionBomb(t *testing.T) {
	// 8000x6000 = 48 MP, all one colour so the file itself is tiny.
	bomb := encodePNG(t, image.NewGray(image.Rect(0, 0, 8000, 6000)))
	if len(bomb) > maxImageBytes {
		t.Fatalf("fixture too large: %d", len(bomb))
	}
	if _, err := (mediaOptions{}).optimize(bomb, "image/png"); !errors.Is(err, errImageTooLarge) {
		t.Fatalf("bomb accepted: %v", err)
	}
}

func TestOptimizeStoresUndecodableAsReceived(t *testing.T) {
	junk := []byte("RIFF\x00\x00\x00\x00WEBPVP8X junk")
	got, err := mediaOptions{}.optimize(junk, "image/webp")
	if err != nil || !bytes.Equal(got.Body, junk) || got.ContentType != "image/webp" {
		t.Fatalf("got %+v err=%v", got, err)
	}
}
