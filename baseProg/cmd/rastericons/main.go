// Command rastericons converts every SVG icon in config/chart-icons.yaml
// into a PNG and rewrites the file to point at the PNG copies.
//
// Why this exists: the icon URLs in that file do double duty. The chart
// service embeds them in the SVG it renders, where resvg reads an SVG
// icon perfectly well — and the bot hands the same URL to Telegram as an
// inline result's thumbnail, where it does not. Telegram's thumbnails are
// JPEG, GIF and PNG; an SVG one is fetched and then silently dropped, so
// the row appears with no icon at all. Roughly half the catalog's icons
// came from an upstream set that serves SVG, which is why "some icons
// don't load" rather than none of them.
//
// Converting at render time was the alternative and is worse: the icon
// would have to be rasterized on every inline query for every row, for a
// picture that never changes. Doing it once and storing the result is the
// same reasoning that put the hand-drawn commodity icons in as PNG.
//
// It reads the SVGs straight out of the CDN's own data directory rather
// than over HTTP — the id is right there in the URL — so it needs no
// network, no API key and no open port, and it is safe to re-run: an icon
// that is already a PNG is left exactly as it is.
//
// Usage (on the server, where the CDN data dir and resvg both live):
//
//	rastericons -data-dir /var/lib/baseprog/cdn -icons config/chart-icons.yaml
package main

import (
	"flag"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"

	"baseprog/internal/services/cdn"
)

func main() {
	var (
		dataDir   = flag.String("data-dir", "", "CDN data directory (required)")
		iconsPath = flag.String("icons", "config/chart-icons.yaml", "icon list to rewrite in place")
		baseURL   = flag.String("base-url", "https://cdn.ir404.site", "public CDN base URL")
		resvgBin  = flag.String("resvg", "resvg", "resvg binary")
		size      = flag.Int("size", 256, "output width and height in pixels")
		dryRun    = flag.Bool("dry-run", false, "report what would change and write nothing")
	)
	flag.Parse()

	if *dataDir == "" {
		log.Fatal("rastericons: -data-dir is required")
	}
	store, err := cdn.NewStore(*dataDir)
	if err != nil {
		log.Fatalf("rastericons: open cdn store: %v", err)
	}

	raw, err := os.ReadFile(*iconsPath)
	if err != nil {
		log.Fatalf("rastericons: read %s: %v", *iconsPath, err)
	}

	work, err := os.MkdirTemp("", "rastericons")
	if err != nil {
		log.Fatalf("rastericons: temp dir: %v", err)
	}
	defer os.RemoveAll(work)

	lines := strings.Split(string(raw), "\n")
	var converted, skipped, failed int
	for i, line := range lines {
		symbol, url, ok := parseEntry(line)
		if !ok || !strings.HasSuffix(strings.ToLower(url), ".svg") {
			continue
		}
		id, ok := idFromURL(url)
		if !ok {
			log.Printf("%s: cannot read a file id out of %q — left alone", symbol, url)
			failed++
			continue
		}
		newURL, err := convert(store, *resvgBin, work, id, symbol, *size, *baseURL, *dryRun)
		if err != nil {
			log.Printf("%s: %v — left alone", symbol, err)
			failed++
			continue
		}
		converted++
		if *dryRun {
			continue
		}
		lines[i] = strings.Replace(line, url, newURL, 1)
	}

	skipped = countEntries(lines) - converted - failed
	fmt.Printf("converted %d, already raster %d, failed %d\n", converted, skipped, failed)
	if *dryRun || converted == 0 {
		return
	}
	if err := os.WriteFile(*iconsPath, []byte(strings.Join(lines, "\n")), 0o644); err != nil {
		log.Fatalf("rastericons: write %s: %v", *iconsPath, err)
	}
	fmt.Printf("rewrote %s\n", *iconsPath)
}

// convert rasterizes one stored SVG and saves the PNG beside it.
func convert(store *cdn.Store, resvgBin, work, id, symbol string, size int, baseURL string, dryRun bool) (string, error) {
	path, meta, err := store.Open(id)
	if err != nil {
		return "", fmt.Errorf("open %s: %w", id, err)
	}
	if dryRun {
		return "", nil
	}

	pngPath := filepath.Join(work, symbol+".png")
	cmd := exec.Command(resvgBin, path, pngPath, "--width", fmt.Sprint(size), "--height", fmt.Sprint(size))
	if out, err := cmd.CombinedOutput(); err != nil {
		return "", fmt.Errorf("resvg: %v: %s", err, strings.TrimSpace(string(out)))
	}
	png, err := os.ReadFile(pngPath)
	if err != nil {
		return "", fmt.Errorf("read rasterized png: %w", err)
	}
	if len(png) == 0 {
		return "", fmt.Errorf("resvg produced an empty file")
	}

	filename := strings.TrimSuffix(meta.Filename, filepath.Ext(meta.Filename)) + ".png"
	// SourceURL is left empty on purpose: this is a derived file, not a
	// cached copy of an origin, and claiming the upstream SVG's URL would
	// make the pull-through cache hand a PNG to the next caller that asks
	// for that SVG.
	saved, err := store.Save(png, filename, "image/png", "")
	if err != nil {
		return "", fmt.Errorf("save png: %w", err)
	}
	return fmt.Sprintf("%s/f/%s/%s", strings.TrimSuffix(baseURL, "/"), saved.ID, saved.Filename), nil
}

// entryPattern matches one "  symbol:  <url>" line.
var entryPattern = regexp.MustCompile(`^(\s+)([A-Za-z0-9_.\-]+):\s+(https?://\S+)\s*$`)

func parseEntry(line string) (symbol, url string, ok bool) {
	m := entryPattern.FindStringSubmatch(line)
	if m == nil {
		return "", "", false
	}
	return m[2], m[3], true
}

func countEntries(lines []string) int {
	n := 0
	for _, line := range lines {
		if _, _, ok := parseEntry(line); ok {
			n++
		}
	}
	return n
}

// idFromURL pulls the file id out of a "<base>/f/<id>/<filename>" link.
func idFromURL(url string) (string, bool) {
	i := strings.Index(url, "/f/")
	if i < 0 {
		return "", false
	}
	rest := url[i+3:]
	j := strings.Index(rest, "/")
	if j <= 0 {
		return "", false
	}
	return rest[:j], true
}
