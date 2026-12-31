package news

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"image/png"

	xdraw "golang.org/x/image/draw"
	_ "golang.org/x/image/webp" // registers the WebP decoder for image.Decode
)

const (
	defaultMediaMaxSide     = 1280
	defaultMediaJPEGQuality = 80
	// maxDecodePixels bounds the memory a hostile image header can make us
	// allocate: 40 megapixels is about 160 MB of RGBA.
	maxDecodePixels = 40_000_000
)

var errImageTooLarge = errors.New("news media: image dimensions exceed the decode limit")

// mediaOptions tunes how stored images are shrunk. Zero values mean defaults.
type mediaOptions struct {
	MaxSide     int
	JPEGQuality int
}

func (o mediaOptions) maxSide() int {
	if o.MaxSide <= 0 {
		return defaultMediaMaxSide
	}
	return o.MaxSide
}

func (o mediaOptions) quality() int {
	if o.JPEGQuality < 1 || o.JPEGQuality > 100 {
		return defaultMediaJPEGQuality
	}
	return o.JPEGQuality
}

// optimizedImage is the bytes that will be stored plus their real metadata.
type optimizedImage struct {
	Body        []byte
	ContentType string
	Width       int
	Height      int
}

// optimize downscales body so its longest side is at most MaxSide and
// re-encodes it (JPEG, or PNG when the picture really has transparency).
// An undecodable image is rejected, never stored as received (D2-P1-05):
// stored bytes always decode, with real dimensions. When re-encoding is
// not smaller, the original (decodable) bytes are kept.
func (o mediaOptions) optimize(body []byte, contentType string) (optimizedImage, error) {
	original := optimizedImage{Body: body, ContentType: contentType}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(body))
	if err != nil {
		return optimizedImage{}, fmt.Errorf("news media: undecodable image: %w", err)
	}
	if cfg.Width <= 0 || cfg.Height <= 0 {
		return optimizedImage{}, fmt.Errorf("news media: image has zero dimensions")
	}
	original.Width, original.Height = cfg.Width, cfg.Height
	if int64(cfg.Width)*int64(cfg.Height) > maxDecodePixels {
		return optimizedImage{}, fmt.Errorf("%w: %dx%d", errImageTooLarge, cfg.Width, cfg.Height)
	}
	src, _, err := image.Decode(bytes.NewReader(body))
	if err != nil {
		return optimizedImage{}, fmt.Errorf("news media: undecodable image: %w", err)
	}
	scaled := downscale(src, o.maxSide())
	encoded, encodedType, err := encodeImage(scaled, o.quality())
	if err != nil || len(encoded) >= len(body) {
		return original, nil //nolint:nilerr // keep the original when re-encoding does not help
	}
	b := scaled.Bounds()
	return optimizedImage{Body: encoded, ContentType: encodedType, Width: b.Dx(), Height: b.Dy()}, nil
}

func downscale(src image.Image, maxSide int) image.Image {
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= maxSide && h <= maxSide {
		return src
	}
	if w >= h {
		h = max(1, h*maxSide/w)
		w = maxSide
	} else {
		w = max(1, w*maxSide/h)
		h = maxSide
	}
	dst := image.NewNRGBA(image.Rect(0, 0, w, h))
	xdraw.CatmullRom.Scale(dst, dst.Bounds(), src, b, xdraw.Over, nil)
	return dst
}

// encodeImage writes PNG when the picture has genuinely transparent pixels
// (JPEG would turn them black) and JPEG otherwise.
func encodeImage(img image.Image, quality int) ([]byte, string, error) {
	var buf bytes.Buffer
	if hasTransparency(img) {
		err := png.Encode(&buf, img)
		return buf.Bytes(), "image/png", err
	}
	flat := image.NewRGBA(img.Bounds())
	draw.Draw(flat, flat.Bounds(), image.NewUniform(color.White), image.Point{}, draw.Src)
	draw.Draw(flat, flat.Bounds(), img, img.Bounds().Min, draw.Over)
	err := jpeg.Encode(&buf, flat, &jpeg.Options{Quality: quality})
	return buf.Bytes(), "image/jpeg", err
}

func hasTransparency(img image.Image) bool {
	if o, ok := img.(interface{ Opaque() bool }); ok && o.Opaque() {
		return false
	}
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if _, _, _, a := img.At(x, y).RGBA(); a < 0xffff {
				return true
			}
		}
	}
	return false
}
