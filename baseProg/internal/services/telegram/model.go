// Package telegram posts currency price updates for a configured set of
// canonical symbols (dollar, gold, coins, ...) to a fixed Telegram
// channel whenever one changes — a narrow, single-purpose notifier, not
// a general Telegram integration. It never imports internal/services/currency
// directly (services stay decoupled from each other's internals, same as
// every other service in this platform); instead it decodes just the
// fields it needs from currency.symbol.price_changed.v1's public JSON
// wire shape.
package telegram

import (
	"html"
	"math"
	"strconv"
	"strings"
	"time"
)

// symbolPriceChangedEvent mirrors the subset of currency's
// symbolPriceChangedV1 JSON fields this service actually uses — see
// internal/services/currency/events.go (the JSON wire shape, not the Go
// type, is the real contract here). Already Toman-normalized, labeled,
// and direction-tagged by the time this arrives — this package does no
// unit conversion or rate lookup of its own.
//
// Deliberately reads OccurredAt (when this change was detected), not the
// event's own UpdatedAt: that field carries the OLDEST contributing
// source's timestamp (a data-quality signal /symbol uses to flag "this
// combined price might be based on data as old as X") — showing it here
// would make a just-sent message look like stale news whenever even one
// of a symbol's several sources hasn't ticked recently, which is common
// once a symbol blends multiple exchanges.
type symbolPriceChangedEvent struct {
	EventID    string    `json:"event_id"`
	Symbol     string    `json:"symbol"`
	Label      string    `json:"label"`
	Price      float64   `json:"price"`
	Currency   string    `json:"currency"`
	Direction  string    `json:"direction"` // "up" | "down"
	OccurredAt time.Time `json:"occurred_at"`
	// DailyMin/DailyMax are this symbol's lowest/highest recorded price
	// over the last 24h — both zero (the JSON field is omitted entirely
	// on the wire, see events.go) when there's no recorded range yet,
	// never guessed as "no change from the current price."
	DailyMin float64 `json:"daily_min"`
	DailyMax float64 `json:"daily_max"`
}

// hasDailyRange reports whether the event actually carries a daily
// range — both fields are omitted (unmarshal to the zero value) rather
// than sent as literal 0, so a real min/max of exactly 0 can't happen in
// practice (this service only ever sees Toman/USD-scale prices).
func (e symbolPriceChangedEvent) hasDailyRange() bool {
	return e.DailyMin != 0 || e.DailyMax != 0
}

// tehranLocation is used to show OccurredAt (always UTC on the wire) as
// a Tehran wall-clock time to a channel subscriber — same reasoning and
// fallback as internal/services/currency/quality.go's identical helper,
// duplicated rather than imported since this package deliberately never
// imports internal/services/currency (see the package doc comment).
var tehranLocation = func() *time.Location {
	loc, err := time.LoadLocation("Asia/Tehran")
	if err != nil {
		return time.FixedZone("+0330", 3*60*60+30*60)
	}
	return loc
}()

// currencyLabel turns "IRR"/"IRT"/"USD" into the Persian unit name a
// channel subscriber actually reads, per this session's own IRR≠IRT
// correction (Toman = Rial ÷ 10, never interchangeable).
func currencyLabel(code string) string {
	switch code {
	case "IRR":
		return "ریال"
	case "IRT":
		return "تومان"
	case "USD":
		return "دلار آمریکا"
	default:
		return code
	}
}

// formatMessage renders one price-change event as the HTML-parse-mode
// text SendMessage posts — the arrow reflects evt.Direction, and the
// label/unit come straight from the event rather than a separately
// configured name, since the same agent now watches any number of
// symbols, not just one hardcoded key.
// validEvent rejects malformed price events before formatting.
func validEvent(evt symbolPriceChangedEvent) bool {
	if evt.Price <= 0 || math.IsNaN(evt.Price) || math.IsInf(evt.Price, 0) {
		return false
	}
	if evt.Direction != "up" && evt.Direction != "down" {
		return false
	}
	if (evt.DailyMin == 0) != (evt.DailyMax == 0) {
		return false
	}
	if evt.DailyMin < 0 || evt.DailyMax < evt.DailyMin {
		return false
	}
	if len([]rune(evt.Label)) > 200 {
		return false
	}
	return true
}

func formatMessage(evt symbolPriceChangedEvent) string {
	var b strings.Builder
	if evt.Direction == "down" {
		b.WriteString("📉")
	} else {
		b.WriteString("📈")
	}
	b.WriteString(" قیمت به‌روزشده‌ی <b>")
	b.WriteString(html.EscapeString(evt.Label))
	b.WriteString("</b>\n")
	b.WriteString(formatThousands(evt.Price))
	unit := html.EscapeString(currencyLabel(evt.Currency))
	if unit != "" {
		b.WriteString(" ")
		b.WriteString(unit)
	}
	if evt.hasDailyRange() {
		b.WriteString("\n📊 امروز: ")
		b.WriteString(formatThousands(evt.DailyMin))
		b.WriteString(" تا ")
		b.WriteString(formatThousands(evt.DailyMax))
		if unit != "" {
			b.WriteString(" ")
			b.WriteString(unit)
		}
	}
	if !evt.OccurredAt.IsZero() {
		b.WriteString("\n🕒 ")
		b.WriteString(evt.OccurredAt.In(tehranLocation).Format("2006-01-02 15:04:05"))
	}
	return b.String()
}

// formatThousands renders a price with comma thousands separators —
// tgju's prices are integer-scale Rial/Toman amounts, but this handles a
// fractional remainder (e.g. a USD-quoted crypto price) too, trimming
// trailing zeros rather than always showing a fixed decimal count.
func formatThousands(v float64) string {
	s := strconv.FormatFloat(v, 'f', -1, 64)
	neg := strings.HasPrefix(s, "-")
	s = strings.TrimPrefix(s, "-")
	intPart, fracPart, hasFrac := strings.Cut(s, ".")

	var grouped strings.Builder
	for i, d := range []byte(intPart) {
		if i > 0 && (len(intPart)-i)%3 == 0 {
			grouped.WriteByte(',')
		}
		grouped.WriteByte(d)
	}
	out := grouped.String()
	if hasFrac {
		out += "." + fracPart
	}
	if neg {
		out = "-" + out
	}
	return out
}
