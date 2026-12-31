package chart

import (
	"context"
	"encoding/xml"
	"fmt"
	"math"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

// renderPNG turns one quote into a finished PNG. It writes the SVG and the
// PNG to temp files, hands them to resvg, reads the result back and then
// removes both files — nothing rendered here is ever left on disk, which
// is the same rule the consuming bots follow for the images they send.
//
// A quote with fewer than two candles still renders: the card shows the
// price, the ticker and the change, just without a line. Refusing to draw
// would mean a newly-listed symbol has no chart at all, which is worse
// than a chart with no history in it.
func (s *Service) renderPNG(ctx context.Context, q Quote) ([]byte, error) {
	// The icon is fetched (once per symbol, then cached) rather than
	// referenced: resvg will not follow an external href, so it has to be
	// inlined. Best-effort — "" just means a card without one.
	icon := ""
	if s.icons != nil {
		icon = s.icons.dataURI(ctx, q.Symbol)
	}
	svg := buildSVG(cardFor(q, s.cfg.Width, s.cfg.Height, icon, s.cfg.Brand))

	svgFile, err := os.CreateTemp("", "chart-*.svg")
	if err != nil {
		return nil, fmt.Errorf("chart: temp svg: %w", err)
	}
	svgPath := svgFile.Name()
	defer os.Remove(svgPath)
	_, werr := svgFile.WriteString(svg)
	svgFile.Close()
	if werr != nil {
		return nil, fmt.Errorf("chart: write svg: %w", werr)
	}

	pngFile, err := os.CreateTemp("", "chart-*.png")
	if err != nil {
		return nil, fmt.Errorf("chart: temp png: %w", err)
	}
	pngPath := pngFile.Name()
	pngFile.Close()
	defer os.Remove(pngPath)

	if out, err := s.rasterize(ctx, svgPath, pngPath, s.cfg.Width, s.cfg.Height); err != nil {
		return nil, fmt.Errorf("chart: rasterize %s: %w (%s)", q.Symbol, err, strings.TrimSpace(out))
	}
	png, err := os.ReadFile(pngPath)
	if err != nil {
		return nil, fmt.Errorf("chart: read png: %w", err)
	}
	if len(png) == 0 {
		return nil, fmt.Errorf("chart: rasterize %s produced an empty file", q.Symbol)
	}
	return png, nil
}

// runResvg shells out to the rasterizer. It is a field on Service (set
// from Config.ResvgPath in New) rather than a package-level function so
// tests can substitute a stub and never need the real binary — the same
// seam every other shell-out in this platform uses.
func runResvg(bin string) func(ctx context.Context, svgPath, pngPath string, w, h int) (string, error) {
	return func(ctx context.Context, svgPath, pngPath string, w, h int) (string, error) {
		cmd := exec.CommandContext(ctx, bin, svgPath, pngPath,
			"--width", strconv.Itoa(w), "--height", strconv.Itoa(h))
		out, err := cmd.CombinedOutput()
		return string(out), err
	}
}

// card is the fully-prepared, already-formatted content of one image —
// buildSVG does layout and nothing else, so every decision about what a
// number looks like is made here, once, and is directly testable.
type card struct {
	Title     string
	Ticker    string
	Price     string
	Change    string
	Up        bool
	HasChange bool
	// Flat marks a change that rounds to zero at the precision the card
	// prints. It is its own state, not a small Up: see cardFor.
	Flat  bool
	RTL   bool
	Stamp string
	// IconURI is the symbol's icon, already inlined as a data URI (see
	// icons.go) — empty when there isn't one, which every layout below
	// handles by simply not reserving the space.
	IconURI string
	Brand   string
	Vals    []float64
	Width   int
	Height  int
}

func cardFor(q Quote, w, h int, iconURI, brand string) card {
	c := card{
		Title:  strings.TrimSpace(q.Label),
		Ticker: strings.ToUpper(q.Symbol),
		Price:  formatNumber(q.Price),
		Width:  w,
		Height: h,
	}
	if c.Title == "" {
		c.Title = c.Ticker
	}
	c.RTL = containsRTL(c.Title)
	if q.Currency != "" {
		c.Ticker += " / " + strings.ToUpper(q.Currency)
	}
	// The stamp follows the label's language, so a Persian card is dated in
	// the calendar and zone its reader actually uses.
	when := q.UpdatedAt
	if when.IsZero() {
		when = time.Now()
	}
	c.Stamp = formatStamp(when, c.RTL)
	if pct, up, ok := changePercent(q); ok {
		c.HasChange, c.Up = true, up
		c.Flat = pct == 0
		c.Change = formatPercent(pct)
	}
	c.IconURI, c.Brand = iconURI, brand
	for _, candle := range q.History {
		if candle.Close > 0 {
			c.Vals = append(c.Vals, candle.Close)
		}
	}
	// The live price is the newest point on the line: the candle series
	// ends at the last completed bucket, so without this the chart would
	// visibly disagree with the number printed above it.
	if q.Price > 0 && (len(c.Vals) == 0 || c.Vals[len(c.Vals)-1] != q.Price) {
		c.Vals = append(c.Vals, q.Price)
	}
	return c
}

// candlesPerDay is how many points the currency service records per day
// in the history it publishes (7 days as 49 candles).
const candlesPerDay = 7

// changePercent is the change over the last day.
//
// It is measured from the recorded history — the price roughly 24 hours
// back against the price now — and nothing else, because nothing else on
// the event describes a period:
//
//   - previous_price is the price at the PREVIOUS TICK. For a symbol that
//     updates every few seconds that is a number about the last few
//     seconds, not about a day.
//   - history[0] is seven days back, so using it as the fallback made the
//     same badge mean "since the last tick" on one card and "over a week"
//     on the next.
//
// Both were in use here, and the consumer's own caption said "24h" beside
// the result. One basis, stated once, is the only way the picture and the
// words can agree.
//
// Reports ok=false rather than 0% when there is no history to measure
// against: "unchanged" and "unknown" are different things.
func changePercent(q Quote) (pct float64, up bool, ok bool) {
	if len(q.History) < 2 || q.Price == 0 {
		return 0, false, false
	}
	i := len(q.History) - 1 - candlesPerDay
	if i < 0 {
		i = 0
	}
	base := q.History[i].Close
	if base == 0 {
		return 0, false, false
	}
	pct = (q.Price - base) / base * 100
	return pct, pct >= 0, true
}

// formatPercent prints a change so that a real movement is never shown as
// no movement.
//
// Two decimals is right for almost everything, but a price can move by
// less than a hundredth of a percent and still have moved — and printing
// "0.00%" for it is simply false. So when two decimals would round the
// change away, this widens the precision until the number survives.
//
// Only an exactly unchanged price prints a flat zero. That distinction is
// the whole point: "0.00%" must mean "this did not move", not "this moved
// by less than I chose to show you".
func formatPercent(pct float64) string {
	if pct == 0 {
		return "0.00%"
	}
	digits := 2
	for digits < 8 {
		if v, _ := strconv.ParseFloat(strconv.FormatFloat(pct, 'f', digits, 64), 64); v != 0 {
			break
		}
		digits++
	}
	s := strconv.FormatFloat(pct, 'f', digits, 64)
	if pct > 0 {
		s = "+" + s
	}
	return s + "%"
}

// formatNumber prints a price the way a reader expects to see it:
// thousands separated, and for sub-1 values two significant digits after
// the leading zeros (0.012, 0.0000012) instead of either a rounded-away
// 0.00 or a full float expansion.
func formatNumber(v float64) string {
	if v == 0 {
		return "0"
	}
	neg := v < 0
	abs := math.Abs(v)
	digits := 0
	switch {
	case abs >= 1000:
		digits = 0
	case abs >= 1:
		digits = 2
	default:
		// -floor(log10(abs)) is the count of leading zeros after the
		// decimal point; +1 gives two significant digits.
		digits = int(math.Ceil(-math.Log10(abs))) + 1
		if digits > 12 {
			digits = 12
		}
	}
	s := strconv.FormatFloat(abs, 'f', digits, 64)
	if strings.Contains(s, ".") {
		s = strings.TrimRight(strings.TrimRight(s, "0"), ".")
	}
	s = groupThousands(s)
	if neg {
		return "-" + s
	}
	return s
}

func groupThousands(s string) string {
	intPart, frac, hasFrac := strings.Cut(s, ".")
	var b strings.Builder
	for i, r := range intPart {
		if i > 0 && (len(intPart)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(r)
	}
	if hasFrac {
		b.WriteByte('.')
		b.WriteString(frac)
	}
	return b.String()
}

// containsRTL decides text direction from the label itself rather than
// from a locale parameter: the currency service hands out Persian labels
// for most symbols and Latin ones for others, in the same field.
func containsRTL(s string) bool {
	for _, r := range s {
		if (r >= 0x0590 && r <= 0x08FF) || (r >= 0xFB50 && r <= 0xFDFF) || (r >= 0xFE70 && r <= 0xFEFF) {
			return true
		}
	}
	return false
}

type point struct{ X, Y float64 }

// smoothPath converts the point series into cubic Beziers via Catmull-Rom,
// so a week of candles reads as a curve instead of a tick-to-tick zigzag.
func smoothPath(p []point, tension float64) string {
	if len(p) == 0 {
		return ""
	}
	var b strings.Builder
	fmt.Fprintf(&b, "M %.2f %.2f", p[0].X, p[0].Y)
	if len(p) == 1 {
		return b.String()
	}
	at := func(i int) point {
		if i < 0 {
			i = 0
		}
		if i > len(p)-1 {
			i = len(p) - 1
		}
		return p[i]
	}
	for i := 0; i < len(p)-1; i++ {
		p0, p1, p2, p3 := at(i-1), p[i], p[i+1], at(i+2)
		c1 := point{p1.X + (p2.X-p0.X)*tension, p1.Y + (p2.Y-p0.Y)*tension}
		c2 := point{p2.X - (p3.X-p1.X)*tension, p2.Y - (p3.Y-p1.Y)*tension}
		fmt.Fprintf(&b, " C %.2f %.2f, %.2f %.2f, %.2f %.2f", c1.X, c1.Y, c2.X, c2.Y, p2.X, p2.Y)
	}
	return b.String()
}

// Colours: one dark card, one accent that flips with direction. Kept as
// constants rather than config — this is a house visual identity, and a
// per-deployment palette would be a feature nobody has asked for.
const (
	colBackground = "#0b0e14"
	colPanel      = "#12171f"
	colPanelEdge  = "#1e2530"
	colGrid       = "#1c232e"
	colText       = "#e9eef5"
	colMuted      = "#8b949e"
	colUp         = "#3fb950"
	colDown       = "#f85149"
	// colFlat is for a change too small to print — neither direction, and
	// deliberately not a shade of either.
	colFlat = "#8b949e"
)

// textWidth estimates a rendered string's width at the given font size.
// Rough on purpose: its only job is sizing the change pill around its own
// text, where being a few pixels wide is invisible and being narrow would
// clip a digit. Latin digits and punctuation only — that is all the pill
// ever contains.
func textWidth(s string, fontSize float64) float64 {
	w := 0.0
	for _, r := range s {
		switch {
		case r == '.' || r == ',':
			w += 0.28
		case r == '%':
			w += 0.85
		case r == '+' || r == '-' || r == '\u2212':
			w += 0.55
		case r == '1':
			w += 0.50
		case r == ' ':
			w += 0.30
		default:
			w += 0.60
		}
	}
	return w * fontSize
}

// layout resolves the one thing that actually differs between a Persian
// card and an English one: which edge is the "start" of a line. Everything
// textual hangs off startX/startAnchor and its counterpart, so the whole
// card mirrors from these four values and nothing else needs to know.
//
// The chart itself is deliberately NOT mirrored. Time runs left to right
// on a price chart in every market, Persian ones included — flipping it
// would make a rising line look like a falling one to anyone who has seen
// a chart before.
type layout struct {
	left, right            float64
	startX, endX           float64
	startAnchor, endAnchor string
	dir                    string
}

func newLayout(c card) layout {
	l := layout{left: 40, right: float64(c.Width) - 40}
	l.startX, l.endX = l.left, l.right
	l.startAnchor, l.endAnchor = "start", "end"
	if c.RTL {
		l.startX, l.endX = l.right, l.left
		l.startAnchor, l.endAnchor = "end", "start"
		l.dir = ` direction="rtl"`
	}
	return l
}

func buildSVG(c card) string {
	w, h := float64(c.Width), float64(c.Height)
	l := newLayout(c)
	accent := colUp
	switch {
	case c.Flat:
		accent = colFlat
	case c.HasChange && !c.Up:
		accent = colDown
	}

	// The plot occupies the lower half, inset so the line never runs into
	// the rounded border or under the price.
	top, bottom := h*0.545, h-76

	var b strings.Builder
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" width="%d" height="%d" viewBox="0 0 %d %d">`,
		c.Width, c.Height, c.Width, c.Height)

	fmt.Fprintf(&b, `<defs>`+
		`<linearGradient id="panel" x1="0" y1="0" x2="0" y2="1">`+
		`<stop offset="0%%" stop-color="%s"/><stop offset="100%%" stop-color="%s"/></linearGradient>`+
		`<linearGradient id="fill" x1="0" y1="0" x2="0" y2="1">`+
		`<stop offset="0%%" stop-color="%s" stop-opacity="0.38"/>`+
		`<stop offset="100%%" stop-color="%s" stop-opacity="0"/></linearGradient>`+
		`</defs>`, colPanel, colBackground, accent, accent)

	fmt.Fprintf(&b, `<rect width="%.0f" height="%.0f" fill="%s"/>`, w, h, colBackground)
	fmt.Fprintf(&b, `<rect x="10" y="10" width="%.0f" height="%.0f" rx="22" fill="url(#panel)" stroke="%s" stroke-width="1"/>`,
		w-20, h-20, colPanelEdge)

	// Header: the symbol's icon, then the name with the ticker under it.
	// The icon takes the starting edge and the text block shifts over by
	// exactly what it occupies, so the two-line block stays a clean column
	// in either direction — and when there is no icon, nothing shifts.
	textX := l.startX
	if c.IconURI != "" {
		const iconSize, iconGap = 42.0, 14.0
		iconX := l.startX
		if c.RTL {
			iconX = l.startX - iconSize
			textX = l.startX - iconSize - iconGap
		} else {
			textX = l.startX + iconSize + iconGap
		}
		const iconY = 54.0
		r := iconSize / 2
		cx, cy := iconX+r, iconY+r
		// Clipped to a circle: the source images are a mix of square coin
		// art and rectangular flags, and a circle is the one shape that
		// makes both sit together without looking like a mistake.
		fmt.Fprintf(&b, `<defs><clipPath id="iconclip"><circle cx="%.1f" cy="%.1f" r="%.1f"/></clipPath></defs>`, cx, cy, r)
		fmt.Fprintf(&b, `<image x="%.1f" y="%.1f" width="%.1f" height="%.1f" href="%s" preserveAspectRatio="xMidYMid slice" clip-path="url(#iconclip)"/>`,
			iconX, iconY, iconSize, iconSize, escape(c.IconURI))
		fmt.Fprintf(&b, `<circle cx="%.1f" cy="%.1f" r="%.1f" fill="none" stroke="%s" stroke-width="1"/>`, cx, cy, r, colPanelEdge)
	}
	fmt.Fprintf(&b, `<text x="%.0f" y="74" fill="%s" font-family="%s" font-size="29" font-weight="600" text-anchor="%s"%s>%s</text>`,
		textX, colText, fontStack, l.startAnchor, l.dir, escape(c.Title))
	fmt.Fprintf(&b, `<text x="%.0f" y="99" fill="%s" font-family="%s" font-size="14" font-weight="600" letter-spacing="1.5" text-anchor="%s">%s</text>`,
		textX, colMuted, fontStack, l.startAnchor, escape(c.Ticker))

	// The number itself.
	fmt.Fprintf(&b, `<text x="%.0f" y="181" fill="%s" font-family="%s" font-size="56" font-weight="700" letter-spacing="-1" text-anchor="%s">%s</text>`,
		l.startX, colText, fontStack, l.startAnchor, escape(c.Price))

	// The change, as a filled pill on the opposite edge — a bare coloured
	// number read as part of the price at a glance.
	if c.HasChange {
		const pillFont = 21.0
		const chevronBox = 17.0 // width the drawn mark occupies, plus its gap
		pw := textWidth(c.Change, pillFont) + chevronBox + 40
		px := l.endX
		if l.endAnchor == "end" {
			px = l.endX - pw
		}
		fmt.Fprintf(&b, `<rect x="%.1f" y="58" width="%.1f" height="42" rx="21" fill="%s" fill-opacity="0.14" stroke="%s" stroke-opacity="0.35" stroke-width="1"/>`,
			px, pw, accent, accent)
		// No chevron on a flat card: there is no direction to point in, and
		// a mark pointing somewhere would be the same false claim the
		// colour used to make.
		if c.Flat {
			fmt.Fprintf(&b, `<line x1="%.1f" y1="79" x2="%.1f" y2="79" stroke="%s" stroke-width="2.2" stroke-linecap="round"/>`,
				px+20-6, px+20+6, accent)
		} else {
			b.WriteString(doubleChevron(px+20, 79, accent, c.Up))
		}
		fmt.Fprintf(&b, `<text x="%.1f" y="86" fill="%s" font-family="%s" font-size="%.0f" font-weight="700" text-anchor="start">%s</text>`,
			px+20+chevronBox+7, accent, fontStack, pillFont, escape(c.Change))
	}

	// Plot frame: two hairlines rather than a full grid — enough to give
	// the line a floor and a ceiling to be read against.
	fmt.Fprintf(&b, `<line x1="%.0f" y1="%.1f" x2="%.0f" y2="%.1f" stroke="%s" stroke-width="1" stroke-dasharray="3 5"/>`,
		l.left, top, l.right, top, colGrid)
	fmt.Fprintf(&b, `<line x1="%.0f" y1="%.1f" x2="%.0f" y2="%.1f" stroke="%s" stroke-width="1"/>`,
		l.left, bottom, l.right, bottom, colGrid)

	if pts := plot(c.Vals, l.left, l.right, top+6, bottom-4); len(pts) > 0 {
		path := smoothPath(pts, 0.16)
		fmt.Fprintf(&b, `<path d="%s L %.2f %.2f L %.2f %.2f Z" fill="url(#fill)"/>`,
			path, pts[len(pts)-1].X, bottom, pts[0].X, bottom)
		fmt.Fprintf(&b, `<path d="%s" fill="none" stroke="%s" stroke-width="3" stroke-linecap="round" stroke-linejoin="round"/>`,
			path, accent)
		last := pts[len(pts)-1]
		fmt.Fprintf(&b, `<circle cx="%.2f" cy="%.2f" r="11" fill="%s" fill-opacity="0.18"/>`, last.X, last.Y, accent)
		fmt.Fprintf(&b, `<circle cx="%.2f" cy="%.2f" r="5.5" fill="%s" stroke="%s" stroke-width="2.5"/>`,
			last.X, last.Y, accent, colPanel)

		loLabel, hiLabel := axisLabels(minMax(c.Vals))
		fmt.Fprintf(&b, `<text x="%.0f" y="%.1f" fill="%s" font-family="%s" font-size="13" text-anchor="%s">%s</text>`,
			l.startX, top-9, colMuted, fontStack, l.startAnchor, escape(hiLabel))
		fmt.Fprintf(&b, `<text x="%.0f" y="%.1f" fill="%s" font-family="%s" font-size="13" text-anchor="%s">%s</text>`,
			l.startX, bottom+20, colMuted, fontStack, l.startAnchor, escape(loLabel))
	} else {
		fmt.Fprintf(&b, `<text x="%.0f" y="%.1f" fill="%s" font-family="%s" font-size="15" text-anchor="middle">no price history yet</text>`,
			(l.left+l.right)/2, (top+bottom)/2, colMuted, fontStack)
	}

	// Footer: who made the card on the starting edge, when it was priced on
	// the other. The brand is configured, not hardcoded — this service
	// renders for more than one consumer.
	if c.Brand != "" {
		fmt.Fprintf(&b, `<text x="%.0f" y="%.0f" fill="%s" font-family="%s" font-size="13" font-weight="600" letter-spacing="0.4" text-anchor="%s" fill-opacity="0.75">%s</text>`,
			l.startX, h-26, colMuted, fontStack, l.startAnchor, escape(c.Brand))
	}
	fmt.Fprintf(&b, `<text x="%.0f" y="%.0f" fill="%s" font-family="%s" font-size="12" text-anchor="%s"%s>%s</text>`,
		l.endX, h-26, colMuted, fontStack, l.endAnchor, l.dir, escape(c.Stamp))
	b.WriteString(`</svg>`)
	return b.String()
}

// doubleChevron draws the direction mark: two chevrons stacked one above
// the other, centred on (cx, cy).
//
// Drawn rather than typed. There is no Unicode character for two stacked
// chevrons — "^^" and every paired-arrow codepoint put them side by side,
// not above each other — and a text glyph would also be at the mercy of
// whichever font the rasterizer happened to fall back to. Two paths are
// exact, identical on every machine, and scale with the pill.
func doubleChevron(cx, cy float64, colour string, up bool) string {
	const (
		halfWidth = 6.0 // horizontal reach from the centre to each arm
		rise      = 3.8 // how far each chevron's point sits above its arms
		gap       = 6.2 // vertical distance between the two chevrons
	)
	dir := 1.0
	if !up {
		dir = -1 // pointing down is the same shape, flipped
	}
	chevron := func(yCentre float64) string {
		tip := yCentre - rise/2*dir
		arm := yCentre + rise/2*dir
		return fmt.Sprintf(`<path d="M %.2f %.2f L %.2f %.2f L %.2f %.2f" fill="none" stroke="%s" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round"/>`,
			cx-halfWidth, arm, cx, tip, cx+halfWidth, arm, colour)
	}
	return chevron(cy-gap/2) + chevron(cy+gap/2)
}

// fontStack lists what the rasterizer should try, widest coverage last:
// the container image ships DejaVu, which covers both Latin and Arabic
// script, so a Persian label never renders as boxes even where the nicer
// faces are absent.
const fontStack = "Vazirmatn, Inter, DejaVu Sans, sans-serif"

// plot maps values onto the drawing area. A perfectly flat series (every
// value identical, which happens for a pegged symbol) is drawn as a line
// down the middle rather than divided by a zero range.
func plot(vals []float64, left, right, top, bottom float64) []point {
	if len(vals) < 2 {
		return nil
	}
	lo, hi := minMax(vals)
	span := hi - lo
	pts := make([]point, len(vals))
	for i, v := range vals {
		x := left + (right-left)*float64(i)/float64(len(vals)-1)
		y := (top + bottom) / 2
		if span > 0 {
			y = bottom - (v-lo)/span*(bottom-top)
		}
		pts[i] = point{X: x, Y: y}
	}
	return pts
}

// axisLabels formats the plot's floor and ceiling so they can actually be
// told apart. formatNumber rounds to two significant digits, which is
// right for the headline price but collapses a narrow range into one
// number twice — a Shiba-sized value gave "0.000012" for both ends, an
// axis that says nothing. So when the two round to the same string, this
// widens the precision until they differ. A genuinely flat series still
// returns the same string twice, correctly.
func axisLabels(lo, hi float64) (loLabel, hiLabel string) {
	loLabel, hiLabel = formatNumber(lo), formatNumber(hi)
	if loLabel != hiLabel || lo == hi {
		return loLabel, hiLabel
	}
	for digits := 1; digits <= 12; digits++ {
		l := strconv.FormatFloat(lo, 'f', digits, 64)
		h := strconv.FormatFloat(hi, 'f', digits, 64)
		if l != h {
			return groupThousands(l), groupThousands(h)
		}
	}
	return loLabel, hiLabel
}

func minMax(vals []float64) (lo, hi float64) {
	lo, hi = vals[0], vals[0]
	for _, v := range vals {
		lo = math.Min(lo, v)
		hi = math.Max(hi, v)
	}
	return lo, hi
}

// escape runs label text through the XML encoder — symbol labels come
// from a live, editable catalog, so an ampersand in one must not be able
// to produce an SVG resvg refuses to parse.
func escape(s string) string {
	var b strings.Builder
	xml.EscapeText(&b, []byte(s))
	return b.String()
}
