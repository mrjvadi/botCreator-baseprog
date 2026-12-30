package chart

import (
	"context"
	"encoding/xml"
	"errors"
	"math"
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"
)

// TestFormatNumber_KeepsSmallValuesReadable is the rule the price cards
// are held to: two significant digits after the leading zeros, so a cheap
// token reads as 0.0000012 rather than either a rounded-away 0.00 or a
// full float expansion.
func TestFormatNumber_KeepsSmallValuesReadable(t *testing.T) {
	cases := []struct {
		in   float64
		want string
	}{
		{0, "0"},
		{98000, "98,000"},
		{1234567.891, "1,234,568"}, // rounds at the whole number: above 1000 the decimals are noise
		{12.5, "12.5"},
		{1.005, "1"},
		{0.12345, "0.12"},
		{0.012345, "0.012"},
		{0.0000012345, "0.0000012"},
		{-0.012345, "-0.012"},
		{-98000, "-98,000"},
	}
	for _, tc := range cases {
		if got := formatNumber(tc.in); got != tc.want {
			t.Errorf("formatNumber(%v) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

// TestCardFor_AppendsTheLivePriceToTheLine: the candle series ends at the
// last completed bucket, so without this the drawn line would visibly
// disagree with the number printed above it.
func TestCardFor_AppendsTheLivePriceToTheLine(t *testing.T) {
	c := cardFor(Quote{
		Symbol: "usd", Label: "دلار", Price: 99000, Currency: "IRT",
		History: []Candle{{Close: 97000}, {Close: 98000}},
	}, 800, 450, "", "")

	if got := c.Vals; len(got) != 3 || got[2] != 99000 {
		t.Errorf("Vals = %v, want the history with the live price appended", got)
	}
	if c.Ticker != "USD / IRT" {
		t.Errorf("Ticker = %q, want %q", c.Ticker, "USD / IRT")
	}
	if !c.RTL {
		t.Error("a Persian label should be laid out right-to-left")
	}
	// A candle that already equals the live price must not be duplicated.
	c = cardFor(Quote{Symbol: "usd", Price: 98000, History: []Candle{{Close: 97000}, {Close: 98000}}}, 800, 450, "", "")
	if len(c.Vals) != 2 {
		t.Errorf("Vals = %v, want no duplicate final point", c.Vals)
	}
}

// TestCardFor_FallsBackToTheTickerWhenUnlabelled — a symbol the catalog
// has no label for still gets a readable card.
func TestCardFor_FallsBackToTheTickerWhenUnlabelled(t *testing.T) {
	c := cardFor(Quote{Symbol: "xyz", Price: 1}, 800, 450, "", "")
	if c.Title != "XYZ" {
		t.Errorf("Title = %q, want the ticker as a fallback", c.Title)
	}
	if c.RTL {
		t.Error("a Latin ticker should not be laid out right-to-left")
	}
	if c.Stamp == "" {
		t.Error("a quote with no timestamp should still be stamped with now")
	}
}

// TestBuildSVG_IsWellFormedAndEscapesLabels: symbol labels come from a
// live, editable catalog, so an ampersand in one must not be able to
// produce an SVG the rasterizer refuses to parse.
func TestBuildSVG_IsWellFormedAndEscapesLabels(t *testing.T) {
	svg := buildSVG(cardFor(Quote{
		Symbol: "usd", Label: `Gold & "Silver" <b>`, Price: 98000, PreviousPrice: 97000, Currency: "IRT",
		History: []Candle{{Close: 97000}, {Close: 97500}, {Close: 98000}},
	}, 800, 450, "", ""))

	if err := xml.Unmarshal([]byte(svg), new(any)); err != nil {
		t.Fatalf("produced malformed SVG: %v", err)
	}
	if strings.Contains(svg, "<b>") {
		t.Error("the label's markup was not escaped")
	}
	for _, want := range []string{"98,000", "+1.03%", "USD / IRT", colUp} {
		if !strings.Contains(svg, want) {
			t.Errorf("SVG is missing %q", want)
		}
	}
	if !strings.Contains(svg, `width="800"`) || !strings.Contains(svg, `height="450"`) {
		t.Error("SVG does not carry the configured dimensions")
	}
}

// TestBuildSVG_FallingPriceUsesTheDownColour.
func TestBuildSVG_FallingPriceUsesTheDownColour(t *testing.T) {
	svg := buildSVG(cardFor(Quote{
		Symbol: "btc", Price: 90, PreviousPrice: 100,
		History: []Candle{{Close: 100}, {Close: 95}},
	}, 800, 450, "", ""))
	if !strings.Contains(svg, colDown) {
		t.Error("a falling price should be drawn in the down colour")
	}
	if !strings.Contains(svg, "-10.00%") {
		t.Error("the change pill is missing")
	}
}

// TestBuildSVG_NoHistoryStillRenders: refusing to draw would leave a
// newly-listed symbol with no chart at all, which is worse than a chart
// with no line in it.
func TestBuildSVG_NoHistoryStillRenders(t *testing.T) {
	svg := buildSVG(cardFor(Quote{Symbol: "new", Price: 5, Currency: "USD"}, 800, 450, "", ""))
	if err := xml.Unmarshal([]byte(svg), new(any)); err != nil {
		t.Fatalf("malformed SVG: %v", err)
	}
	if !strings.Contains(svg, "no price history yet") {
		t.Error("expected the empty-history note")
	}
	if !strings.Contains(svg, "NEW / USD") {
		t.Error("the price and ticker should still be shown")
	}
}

// TestPlot_FlatSeriesDoesNotDivideByZero — a pegged symbol's week is a
// straight line, not a NaN.
func TestPlot_FlatSeriesDoesNotDivideByZero(t *testing.T) {
	pts := plot([]float64{100, 100, 100}, 0, 300, 0, 100)
	if len(pts) != 3 {
		t.Fatalf("got %d points, want 3", len(pts))
	}
	for _, p := range pts {
		if math.IsNaN(p.Y) || math.IsInf(p.Y, 0) {
			t.Fatalf("flat series produced %v", p)
		}
		if p.Y != 50 {
			t.Errorf("flat series should sit mid-plot, got y=%v", p.Y)
		}
	}
	if plot([]float64{1}, 0, 1, 0, 1) != nil {
		t.Error("a single point is not a line")
	}
}

func TestSmoothPath_ShapeAndEdgeCases(t *testing.T) {
	if got := smoothPath(nil, 0.2); got != "" {
		t.Errorf("got %q, want empty for no points", got)
	}
	if got := smoothPath([]point{{X: 1, Y: 2}}, 0.2); got != "M 1.00 2.00" {
		t.Errorf("got %q, want a lone move-to", got)
	}
	got := smoothPath([]point{{X: 0, Y: 0}, {X: 10, Y: 10}, {X: 20, Y: 0}}, 0.2)
	if !strings.HasPrefix(got, "M 0.00 0.00") || strings.Count(got, " C ") != 2 {
		t.Errorf("got %q, want a move-to and one cubic per segment", got)
	}
}

// TestRenderPNG_LeavesNothingOnDisk is the standing rule for every image
// this family generates: the temp files are removed whether the render
// worked or not.
func TestRenderPNG_LeavesNothingOnDisk(t *testing.T) {
	s, _ := newTestService(t, &fakeCDN{}, nil)

	var seen []string
	s.rasterize = func(ctx context.Context, svgPath, pngPath string, w, h int) (string, error) {
		seen = append(seen, svgPath, pngPath)
		if w != 400 || h != 225 {
			t.Errorf("rasterized at %dx%d, want the configured 400x225", w, h)
		}
		return "", os.WriteFile(pngPath, []byte("\x89PNG fake"), 0o644)
	}
	png, err := s.renderPNG(context.Background(), Quote{Symbol: "usd", Price: 1, History: []Candle{{Close: 1}, {Close: 2}}})
	if err != nil {
		t.Fatal(err)
	}
	if len(png) == 0 {
		t.Fatal("no bytes returned")
	}
	for _, p := range seen {
		if _, err := os.Stat(p); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("%s was left behind", p)
		}
	}

	// Same guarantee on the failure path.
	seen = nil
	s.rasterize = func(ctx context.Context, svgPath, pngPath string, w, h int) (string, error) {
		seen = append(seen, svgPath, pngPath)
		return "resvg: boom", errors.New("exit status 1")
	}
	if _, err := s.renderPNG(context.Background(), Quote{Symbol: "usd", Price: 1}); err == nil {
		t.Error("expected an error")
	}
	for _, p := range seen {
		if _, err := os.Stat(p); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("%s was left behind after a failed render", p)
		}
	}
}

// TestRenderPNG_EmptyOutputIsAnError — resvg exiting 0 with nothing
// written must not become a zero-byte "image" on the CDN.
func TestRenderPNG_EmptyOutputIsAnError(t *testing.T) {
	s, _ := newTestService(t, &fakeCDN{}, nil)
	s.rasterize = func(ctx context.Context, svgPath, pngPath string, w, h int) (string, error) {
		return "", nil // wrote nothing
	}
	if _, err := s.renderPNG(context.Background(), Quote{Symbol: "usd", Price: 1}); err == nil {
		t.Error("an empty output file should be an error")
	}
}

func TestContainsRTL(t *testing.T) {
	for _, s := range []string{"دلار آمریکا", "طلای ۱۸ عیار", "الذهب"} {
		if !containsRTL(s) {
			t.Errorf("%q should be detected as RTL", s)
		}
	}
	for _, s := range []string{"US Dollar", "Bitcoin", "", "黄金"} {
		if containsRTL(s) {
			t.Errorf("%q should not be detected as RTL", s)
		}
	}
}

func TestCardFor_UsesTheQuoteTimestamp(t *testing.T) {
	when := time.Date(2026, 9, 18, 10, 30, 0, 0, time.UTC)
	c := cardFor(Quote{Symbol: "usd", Price: 1, UpdatedAt: when}, 800, 450, "", "")
	if c.Stamp != "2026-09-18 10:30 UTC" {
		t.Errorf("Stamp = %q, want the quote's own time", c.Stamp)
	}
}

// TestAxisLabels_StayDistinguishable: two significant digits is right for
// the headline price but collapses a narrow range into the same string
// twice — a Shiba-sized value printed "0.000012" at both ends of the plot,
// an axis that says nothing.
func TestAxisLabels_StayDistinguishable(t *testing.T) {
	cases := []struct{ lo, hi float64 }{
		{0.00001240, 0.00001259}, // both round to 0.000012
		{100.4, 100.6},           // both round to 100
		{23208600, 23698500},     // already distinct, must be left alone
		{0.012, 0.019},
	}
	for _, tc := range cases {
		lo, hi := axisLabels(tc.lo, tc.hi)
		if lo == hi {
			t.Errorf("axisLabels(%v, %v) = %q twice — the axis carries no information", tc.lo, tc.hi, lo)
		}
	}

	// A genuinely flat series is the one case where the same string twice
	// is the truth, not a rounding artefact.
	lo, hi := axisLabels(100, 100)
	if lo != hi || lo != "100" {
		t.Errorf("axisLabels(100, 100) = %q, %q; want both \"100\"", lo, hi)
	}
}

// TestBuildSVG_MirrorsForRTL: a Persian card is laid out from the right —
// name, ticker, price and the axis labels all hang off the right edge,
// with the change pill on the left.
func TestBuildSVG_MirrorsForRTL(t *testing.T) {
	q := Quote{
		Symbol: "gold18", Label: "طلای ۱۸ عیار", Currency: "IRT",
		Price: 23363000, PreviousPrice: 23600000,
		History: []Candle{{Close: 23600000}, {Close: 23400000}, {Close: 23363000}},
	}
	rtl := buildSVG(cardFor(q, 800, 450, "", ""))
	if err := xml.Unmarshal([]byte(rtl), new(any)); err != nil {
		t.Fatalf("malformed SVG: %v", err)
	}

	// The title anchors to the end of the line and carries an explicit
	// direction, which is what makes a mixed Persian/Latin label order
	// correctly rather than by luck.
	if !strings.Contains(rtl, `text-anchor="end" direction="rtl"`) {
		t.Error("the RTL title should be end-anchored and marked rtl")
	}

	en := q
	en.Label = "Gold 18k"
	ltr := buildSVG(cardFor(en, 800, 450, "", ""))
	if strings.Contains(ltr, `direction="rtl"`) {
		t.Error("a Latin label must not be laid out right-to-left")
	}

	// The one thing that must NOT mirror: time runs left to right on a
	// price chart in every market, so the line's own geometry is identical
	// in both. Compare the path data, which is the line itself.
	rtlPath, ltrPath := chartPath(t, rtl), chartPath(t, ltr)
	if rtlPath != ltrPath {
		t.Error("the chart line differs between RTL and LTR — the time axis must never be mirrored")
	}
}

// chartPath pulls out the chart line's own geometry — specifically the
// filled area path, identified by its gradient, so it can't be confused
// with the chevrons or anything else drawn with a path.
var chartPathRE = regexp.MustCompile(`<path d="([^"]*)" fill="url\(#fill\)"`)

func chartPath(t *testing.T, svg string) string {
	t.Helper()
	m := chartPathRE.FindStringSubmatch(svg)
	if m == nil {
		t.Fatal("no chart line in the SVG")
	}
	return m[1]
}

// chevronPoints parses one chevron path into its three points.
var chevronRE = regexp.MustCompile(`M (-?[\d.]+) (-?[\d.]+) L (-?[\d.]+) (-?[\d.]+) L (-?[\d.]+) (-?[\d.]+)`)

func chevronPoints(t *testing.T, d string) (leftY, tipY, rightY float64) {
	t.Helper()
	m := chevronRE.FindStringSubmatch(d)
	if m == nil {
		t.Fatalf("not a chevron path: %q", d)
	}
	f := func(s string) float64 {
		v, err := strconv.ParseFloat(s, 64)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	return f(m[2]), f(m[4]), f(m[6])
}

// TestDoubleChevron_PointsTheRightWay: the mark is drawn, not typed (no
// Unicode character stacks two chevrons), so its direction is geometry and
// worth asserting as geometry — an up mark's tip must sit above its arms,
// a down mark's below.
func TestDoubleChevron_PointsTheRightWay(t *testing.T) {
	for _, tc := range []struct {
		name string
		up   bool
	}{{"up", true}, {"down", false}} {
		t.Run(tc.name, func(t *testing.T) {
			svg := doubleChevron(100, 50, colUp, tc.up)
			paths := chevronRE.FindAllString(svg, -1)
			if len(paths) != 2 {
				t.Fatalf("drew %d chevrons, want 2 stacked", len(paths))
			}
			for i, d := range paths {
				leftY, tipY, rightY := chevronPoints(t, d)
				if leftY != rightY {
					t.Errorf("chevron %d is lopsided: arms at %v and %v", i, leftY, rightY)
				}
				if tc.up && tipY >= leftY {
					t.Errorf("chevron %d points down on a rising card (tip %v, arms %v)", i, tipY, leftY)
				}
				if !tc.up && tipY <= leftY {
					t.Errorf("chevron %d points up on a falling card (tip %v, arms %v)", i, tipY, leftY)
				}
			}
			// Stacked, not side by side — that is the whole shape.
			_, tip0, _ := chevronPoints(t, paths[0])
			_, tip1, _ := chevronPoints(t, paths[1])
			if tip0 == tip1 {
				t.Error("both chevrons are at the same height; they must be stacked")
			}
		})
	}

	// Up and down are the same shape flipped, nothing else.
	if doubleChevron(100, 50, colUp, true) == doubleChevron(100, 50, colUp, false) {
		t.Error("up and down produced identical geometry")
	}
}

// TestBuildSVG_ChangePillShowsDirectionAndAmount — the pill is the one
// element read at a glance, so it says which way before it says how much.
func TestBuildSVG_ChangePillShowsDirectionAndAmount(t *testing.T) {
	up := buildSVG(cardFor(Quote{Symbol: "x", Price: 110, History: []Candle{{Close: 100}, {Close: 110}}}, 800, 450, "", ""))
	if !strings.Contains(up, "+10.00%") {
		t.Error("the rising card is missing its change")
	}
	if n := len(chevronRE.FindAllString(up, -1)); n != 2 {
		t.Errorf("drew %d chevrons on the pill, want 2", n)
	}

	down := buildSVG(cardFor(Quote{Symbol: "x", Price: 90, History: []Candle{{Close: 100}, {Close: 90}}}, 800, 450, "", ""))
	if !strings.Contains(down, "-10.00%") {
		t.Error("the falling card is missing its change")
	}
	if !strings.Contains(down, colDown) {
		t.Error("a falling card should be drawn in the down colour")
	}

	// No pill at all when there is no earlier number to compare against:
	// "unchanged" and "unknown" are different things.
	none := buildSVG(cardFor(Quote{Symbol: "x", Price: 100}, 800, 450, "", ""))
	if n := len(chevronRE.FindAllString(none, -1)); n != 0 {
		t.Errorf("drew %d chevrons for an unknown change, want none", n)
	}
}

func TestTextWidth_GrowsWithContent(t *testing.T) {
	if textWidth("", 20) != 0 {
		t.Error("an empty string has no width")
	}
	if textWidth("▲ +10.00%", 20) <= textWidth("+1%", 20) {
		t.Error("a longer label must size a wider pill")
	}
}

// TestCardFor_ZeroChangeIsNeitherUpNorDown covers a reported bug: "0.00%"
// appeared green on one card and red on another. Both were correct by the
// old rule — the colour followed the sign — and both were useless to a
// reader, who sees one value in two colours.
//
// Only a genuinely unchanged price is flat. A price that moved is never
// flat, however small the move; see TestFormatPercent_NeverRoundsARealMoveAway.
func TestCardFor_ZeroChangeIsNeitherUpNorDown(t *testing.T) {
	c := cardFor(Quote{Symbol: "x", Price: 100, History: []Candle{{Close: 100}, {Close: 100}}}, 800, 450, "", "")
	if !c.Flat {
		t.Errorf("an unchanged price printed %q but was not marked flat", c.Change)
	}
	if c.Change != "0.00%" {
		t.Errorf("change = %q, want a plain \"0.00%%\" with no sign", c.Change)
	}

	svg := buildSVG(c)
	if strings.Contains(svg, colUp) || strings.Contains(svg, colDown) {
		t.Error("a flat card must not be drawn in a direction colour")
	}
	if !strings.Contains(svg, colFlat) {
		t.Error("expected the neutral colour")
	}
	if n := len(chevronRE.FindAllString(svg, -1)); n != 0 {
		t.Errorf("drew %d chevrons on a flat card, want none", n)
	}

	// A change that does print keeps its direction and its colour.
	rising := cardFor(Quote{Symbol: "x", Price: 100.01, History: []Candle{{Close: 100}, {Close: 100.01}}}, 800, 450, "", "")
	if rising.Flat || rising.Change != "+0.01%" {
		t.Errorf("got flat=%v change=%q, want a real +0.01%% rise", rising.Flat, rising.Change)
	}
	falling := cardFor(Quote{Symbol: "x", Price: 99.99, History: []Candle{{Close: 100}, {Close: 99.99}}}, 800, 450, "", "")
	if falling.Flat || falling.Change != "-0.01%" {
		t.Errorf("got flat=%v change=%q, want a real -0.01%% fall", falling.Flat, falling.Change)
	}
}

// TestFormatPercent_NeverRoundsARealMoveAway is the rule that matters:
// "0.00%" must mean the price did not move, not that it moved by less than
// two decimals could show. A price that ticked is a price that ticked.
func TestFormatPercent_NeverRoundsARealMoveAway(t *testing.T) {
	if got := formatPercent(0); got != "0.00%" {
		t.Errorf("formatPercent(0) = %q, want the flat zero", got)
	}

	for _, pct := range []float64{0.004, -0.004, 0.0001, -0.0001, 0.0000009, -0.0000009} {
		got := formatPercent(pct)
		if strings.Trim(got, "+-%") == "0.00" {
			t.Errorf("formatPercent(%v) = %q — a real move was printed as no move", pct, got)
		}
		if strings.HasPrefix(got, "+") != (pct > 0) {
			t.Errorf("formatPercent(%v) = %q, wrong sign", pct, got)
		}
	}

	// Ordinary changes keep the plain two decimals everyone expects.
	for pct, want := range map[float64]string{
		1.234: "+1.23%",
		-2.5:  "-2.50%",
		10:    "+10.00%",
		-0.01: "-0.01%",
	} {
		if got := formatPercent(pct); got != want {
			t.Errorf("formatPercent(%v) = %q, want %q", pct, got, want)
		}
	}
}

// TestCardFor_TinyMoveIsStillAMove: the card for a price that crept up by
// a hair shows a direction and a number, not a flat zero.
func TestCardFor_TinyMoveIsStillAMove(t *testing.T) {
	c := cardFor(Quote{Symbol: "x", Price: 100.001, History: []Candle{{Close: 100}, {Close: 100.001}}}, 800, 450, "", "")
	if c.Flat {
		t.Errorf("a price that moved was marked flat (change %q)", c.Change)
	}
	if !c.Up {
		t.Error("a price that rose should be marked up")
	}
	if strings.Trim(c.Change, "+-%") == "0.00" {
		t.Errorf("change = %q, want the actual movement", c.Change)
	}
	if n := len(chevronRE.FindAllString(buildSVG(c), -1)); n != 2 {
		t.Errorf("drew %d chevrons, want a direction on a real move", n)
	}
}

// TestChangePercent_IsAlwaysTheSamePeriod. Two bases were in use here —
// previous_price, which is the price at the PREVIOUS TICK, and history[0],
// which is seven days back — so the same badge meant "since the last few
// seconds" on one card and "over a week" on the next, while the caption
// beside it said "24h". One basis, stated once, is the only way the
// picture and the words can agree.
func TestChangePercent_IsAlwaysTheSamePeriod(t *testing.T) {
	// previous_price is ignored entirely: it describes a tick, not a day.
	if _, _, ok := changePercent(Quote{Price: 110, PreviousPrice: 100}); ok {
		t.Error("a previous-tick price is not a 24h change and must not be reported as one")
	}
	if _, _, ok := changePercent(Quote{Price: 100}); ok {
		t.Error("no history should report unknown, not 0%")
	}
	if _, _, ok := changePercent(Quote{Price: 0, History: []Candle{{Close: 100}, {Close: 110}}}); ok {
		t.Error("no current price should report unknown")
	}

	// A day back is candlesPerDay points back, not the start of the series.
	week := make([]Candle, 0, 15)
	for i := range 15 {
		week = append(week, Candle{Close: float64(100 + i)}) // 100..114
	}
	pct, up, ok := changePercent(Quote{Price: 114, History: week})
	if !ok || !up {
		t.Fatalf("got (%v, %v, %v)", pct, up, ok)
	}
	if want := (114.0 - 107) / 107 * 100; math.Abs(pct-want) > 1e-9 {
		t.Errorf("pct = %v, want %v — measured a day back, not a week", pct, want)
	}

	// A series shorter than a day measures from the oldest point it has.
	pct, _, ok = changePercent(Quote{Price: 110, History: []Candle{{Close: 100}, {Close: 110}}})
	if !ok || math.Abs(pct-10) > 1e-9 {
		t.Errorf("got (%v, %v), want a 10%% rise", pct, ok)
	}
}
