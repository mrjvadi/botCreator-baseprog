// Package toolkit is the deterministic Iranian toolkit and Jalali
// calendar of LAW-BASEPROG-API-07, built locally in wave 1 of the
// API court and not deployed. Everything is own computation: no
// provider, no key, no stored input. Offline checksum validation
// is explicitly not identity verification. Holidays are only the
// fixed solar table maintained here; lunar holidays and prayer
// times are reported unavailable until the owner supplies an
// official table, never fabricated.
package toolkit

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/redis/go-redis/v9"

	"baseprog/internal/core"
	platformconfig "baseprog/internal/platform/config"
	"baseprog/internal/platform/unitquota"
)

type Config struct {
	platformconfig.ToolkitConfig
	Redis *redis.Client
}

type Service struct {
	cfg   platformconfig.ToolkitConfig
	quota *unitquota.Quota
	now   func() time.Time
}

func New(cfg Config) *Service {
	return &Service{cfg: cfg.ToolkitConfig, quota: unitquota.New(cfg.Redis), now: time.Now}
}

func (s *Service) Name() string    { return "toolkit" }
func (s *Service) Version() string { return "v1" }
func (s *Service) Agents() []core.Agent {
	return nil
}

func (s *Service) Endpoints() []core.Endpoint {
	return []core.Endpoint{
		{Name: "validate", Handler: s.validate},
		{Name: "calendar", Handler: s.calendar},
		{Name: "normalize", Handler: s.normalize},
		{Name: "number-words", Handler: s.numberWords},
	}
}

// charge reserves one daily unit for the credential instance.
// Operator probes are platform work and uncharged.
func (s *Service) charge(ctx context.Context) error {
	caller, _ := core.CallerFromContext(ctx)
	_, err := s.quota.Reserve(ctx, "toolkit", caller, 1, s.cfg.DailyUnitCap)
	if err != nil {
		return unitquota.Coded(err)
	}
	return nil
}

func decode(req []byte, dst any) error {
	if len(req) == 0 {
		return fmt.Errorf("%w: empty request", core.ErrBadRequest)
	}
	dec := json.NewDecoder(strings.NewReader(string(req)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return fmt.Errorf("%w: invalid request", core.ErrBadRequest)
	}
	return nil
}

// --- digit and text normalization ---

// NormalizeDigits maps Persian and Arabic-Indic digits to English
// digits (owner rule: numbers are always English digits).
func NormalizeDigits(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r >= '۰' && r <= '۹':
			b.WriteRune('0' + (r - '۰'))
		case r >= '٠' && r <= '٩':
			b.WriteRune('0' + (r - '٠'))
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

// NormalizePersian normalizes Arabic letter forms to Persian,
// removes tatweel and Arabic diacritics, maps digits to English,
// and collapses whitespace while keeping ZWNJ.
func NormalizePersian(s string) string {
	s = NormalizeDigits(s)
	var b strings.Builder
	lastSpace := false
	for _, r := range s {
		switch r {
		case 'ي', 'ى':
			r = 'ی'
		case 'ك':
			r = 'ک'
		case 'ة':
			r = 'ه'
		case 'ؤ':
			r = 'و'
		case 'إ', 'أ':
			r = 'ا'
		case 'ـ': // tatweel
			continue
		}
		if r >= 'ً' && r <= 'ٟ' { // Arabic diacritics
			continue
		}
		if unicode.IsSpace(r) {
			if lastSpace {
				continue
			}
			r = ' '
			lastSpace = true
		} else {
			lastSpace = false
		}
		b.WriteRune(r)
	}
	return strings.TrimSpace(b.String())
}

type normalizeRequest struct {
	Text string `json:"text"`
}

func (s *Service) normalize(ctx context.Context, req []byte) ([]byte, error) {
	var in normalizeRequest
	if len(req) > 0 {
		if err := decode(req, &in); err != nil {
			return nil, err
		}
	}
	if len(in.Text) > 10000 {
		return nil, fmt.Errorf("%w: text too long", core.ErrBadRequest)
	}
	if err := s.charge(ctx); err != nil {
		return nil, err
	}
	return json.Marshal(map[string]any{
		"text":       NormalizePersian(in.Text),
		"normalized": true,
	})
}

// --- offline validation (never identity verification) ---

// digitsOnly extracts digits strictly (round 2): only digits
// (English, Persian or Arabic-Indic) and space and hyphen
// separators are allowed. Any other character makes the value
// invalid instead of being silently dropped, so a national
// code with a trailing letter is not counted valid. A leading
// + is a country-code marker for mobile numbers only
// (round 3): national code, card and postal code reject it.
func digitsOnly(s string) string {
	d, _ := strictDigits(s, false)
	return d
}

func strictDigits(s string, allowPlus bool) (string, bool) {
	s = NormalizeDigits(strings.TrimSpace(s))
	var b strings.Builder
	for i, r := range s {
		switch {
		case r >= '0' && r <= '9':
			b.WriteRune(r)
		case r == ' ' || r == '-':
			// separator
		case r == '+' && i == 0 && allowPlus:
			// leading country-code marker, mobile only
		default:
			return "", false
		}
	}
	return b.String(), true
}

// ValidNationalCode checks the 10-digit checksum only.
func ValidNationalCode(s string) bool {
	d, ok := strictDigits(s, false)
	if !ok {
		return false
	}
	if len(d) != 10 {
		return false
	}
	same := true
	for i := 1; i < 10; i++ {
		if d[i] != d[0] {
			same = false
		}
	}
	if same {
		return false
	}
	sum := 0
	for i := 0; i < 9; i++ {
		sum += int(d[i]-'0') * (10 - i)
	}
	rem := sum % 11
	check := int(d[9] - '0')
	if rem < 2 {
		return check == rem
	}
	return check == 11-rem
}

// ValidIBAN checks ISO 13616 mod-97; Iranian IBANs are IR + 24 digits.
func ValidIBAN(s string) bool {
	v := strings.ToUpper(strings.ReplaceAll(NormalizeDigits(s), " ", ""))
	if len(v) < 15 || len(v) > 34 {
		return false
	}
	for _, r := range v {
		if !(r >= '0' && r <= '9' || r >= 'A' && r <= 'Z') {
			return false
		}
	}
	if strings.HasPrefix(v, "IR") && len(v) != 26 {
		return false
	}
	rearranged := v[4:] + v[:4]
	rem := 0
	for _, r := range rearranged {
		if r >= '0' && r <= '9' {
			rem = (rem*10 + int(r-'0')) % 97
		} else {
			n := int(r-'A') + 10
			rem = (rem*10 + n/10) % 97
			rem = (rem*10 + n%10) % 97
		}
	}
	return rem == 1
}

// ValidCard checks the Luhn checksum of a 16-digit card number.
func ValidCard(s string) bool {
	d, ok := strictDigits(s, false)
	if !ok {
		return false
	}
	if len(d) != 16 {
		return false
	}
	sum := 0
	for i := 0; i < 16; i++ {
		n := int(d[15-i] - '0')
		if i%2 == 1 {
			n *= 2
			if n > 9 {
				n -= 9
			}
		}
		sum += n
	}
	return sum%10 == 0
}

// NormalizeMobile returns the +98 form of an Iranian mobile number.
func NormalizeMobile(s string) (string, bool) {
	d, ok := strictDigits(s, true)
	if !ok {
		return "", false
	}
	switch {
	case len(d) == 11 && strings.HasPrefix(d, "09"):
		return "+98" + d[1:], true
	case len(d) == 12 && strings.HasPrefix(d, "989"):
		return "+" + d, true
	case len(d) == 10 && strings.HasPrefix(d, "9"):
		return "+98" + d, true
	}
	return "", false
}

// ValidPostalCode checks the 10-digit Iranian postal code shape.
func ValidPostalCode(s string) bool {
	d, ok := strictDigits(s, false)
	return ok && len(d) == 10 && d[0] != '0'
}

type validateRequest struct {
	Kind  string `json:"kind"` // national_code|iban|card|mobile|postal_code
	Value string `json:"value"`
}

func (s *Service) validate(ctx context.Context, req []byte) ([]byte, error) {
	var in validateRequest
	if err := decode(req, &in); err != nil {
		return nil, err
	}
	if len(in.Value) > 128 {
		return nil, fmt.Errorf("%w: value too long", core.ErrBadRequest)
	}
	var valid bool
	normalized := ""
	switch in.Kind {
	case "national_code":
		valid = ValidNationalCode(in.Value)
		normalized = digitsOnly(in.Value)
	case "iban":
		valid = ValidIBAN(in.Value)
		normalized = strings.ToUpper(strings.ReplaceAll(NormalizeDigits(in.Value), " ", ""))
	case "card":
		valid = ValidCard(in.Value)
		// Never echo a full card number back.
		d := digitsOnly(in.Value)
		if len(d) == 16 {
			normalized = d[:6] + "******" + d[12:]
		}
	case "mobile":
		normalized, valid = NormalizeMobile(in.Value)
	case "postal_code":
		valid = ValidPostalCode(in.Value)
		normalized = digitsOnly(in.Value)
	default:
		return nil, fmt.Errorf("%w: unknown kind", core.ErrBadRequest)
	}
	if err := s.charge(ctx); err != nil {
		return nil, err
	}
	return json.Marshal(map[string]any{
		"kind":              in.Kind,
		"valid":             valid,
		"normalized":        normalized,
		"identity_verified": false,
		"note":              "offline checksum/format only; this is not an identity inquiry",
	})
}

// --- Jalali calendar (own arithmetic conversion) ---

var jalaliMonthDays = []int{31, 31, 31, 31, 31, 31, 30, 30, 30, 30, 30, 29}

// IsJalaliLeap uses the 33-year cycle arithmetic rule.
func IsJalaliLeap(year int) bool {
	r := ((year % 33) + 33) % 33
	switch r {
	case 1, 5, 9, 13, 17, 22, 26, 30:
		return true
	}
	return false
}

func jalaliDaysBeforeYear(year int) int {
	days := 0
	for y := 1; y < year; y++ {
		days += 365
		if IsJalaliLeap(y) {
			days++
		}
	}
	return days
}

// JalaliToGregorian converts a Jalali date. The epoch anchor is
// 1 Farvardin 1 = 21 March 622 (arithmetic calendar).
func JalaliToGregorian(jy, jm, jd int) (time.Time, bool) {
	if jy < 1 || jy > 3000 || jm < 1 || jm > 12 {
		return time.Time{}, false
	}
	maxDay := jalaliMonthDays[jm-1]
	if jm == 12 && IsJalaliLeap(jy) {
		maxDay = 30
	}
	if jd < 1 || jd > maxDay {
		return time.Time{}, false
	}
	days := jalaliDaysBeforeYear(jy)
	for m := 1; m < jm; m++ {
		days += jalaliMonthDays[m-1]
	}
	days += jd - 1
	epoch := time.Date(622, 3, 21, 0, 0, 0, 0, time.UTC)
	return epoch.AddDate(0, 0, days), true
}

// julianDayNumber is the standard arithmetic day count.
func julianDayNumber(y, m, d int) int {
	a := (14 - m) / 12
	yy := y + 4800 - a
	mm := m + 12*a - 3
	return d + (153*mm+2)/5 + 365*yy + yy/4 - yy/100 + yy/400 - 32045
}

// GregorianToJalali converts a Gregorian date to Jalali.
func GregorianToJalali(t time.Time) (jy, jm, jd int) {
	// Julian day number difference (time.Duration would overflow
	// over 14 centuries).
	days := julianDayNumber(t.Year(), int(t.Month()), t.Day()) - julianDayNumber(622, 3, 21)
	jy = 1
	for {
		yearDays := 365
		if IsJalaliLeap(jy) {
			yearDays = 366
		}
		if days < yearDays {
			break
		}
		days -= yearDays
		jy++
	}
	jm = 1
	for jm <= 12 {
		md := jalaliMonthDays[jm-1]
		if jm == 12 && IsJalaliLeap(jy) {
			md = 30
		}
		if days < md {
			break
		}
		days -= md
		jm++
	}
	return jy, jm, days + 1
}

// fixedSolarHolidays is our own maintained table of fixed Jalali
// (solar) holidays: month -> day -> name. Lunar holidays move
// every year and are not in this table.
var fixedSolarHolidays = map[int]map[int]string{
	1:  {1: "Nowruz", 2: "Nowruz", 3: "Nowruz", 4: "Nowruz", 12: "Islamic Republic Day", 13: "Nature Day"},
	3:  {14: "Death of Imam Khomeini", 15: "15 Khordad uprising"},
	11: {22: "Islamic Revolution victory"},
	12: {29: "Oil nationalization day"},
}

type calendarRequest struct {
	Jalali    string `json:"jalali"`    // YYYY-MM-DD
	Gregorian string `json:"gregorian"` // YYYY-MM-DD
}

func parseDate(s string) (y, m, d int, ok bool) {
	parts := strings.Split(NormalizeDigits(strings.TrimSpace(s)), "-")
	if len(parts) != 3 {
		return 0, 0, 0, false
	}
	var err error
	if y, err = strconv.Atoi(parts[0]); err != nil {
		return 0, 0, 0, false
	}
	if m, err = strconv.Atoi(parts[1]); err != nil {
		return 0, 0, 0, false
	}
	if d, err = strconv.Atoi(parts[2]); err != nil {
		return 0, 0, 0, false
	}
	return y, m, d, true
}

func (s *Service) calendar(ctx context.Context, req []byte) ([]byte, error) {
	var in calendarRequest
	if len(req) > 0 {
		if err := decode(req, &in); err != nil {
			return nil, err
		}
	}
	var jy, jm, jd int
	var greg time.Time
	switch {
	case in.Jalali != "" && in.Gregorian != "":
		return nil, fmt.Errorf("%w: send jalali or gregorian, not both", core.ErrBadRequest)
	case in.Jalali != "":
		var ok bool
		jy, jm, jd, ok = parseDate(in.Jalali)
		if !ok {
			return nil, fmt.Errorf("%w: jalali must be YYYY-MM-DD", core.ErrBadRequest)
		}
		greg, ok = JalaliToGregorian(jy, jm, jd)
		if !ok {
			return nil, fmt.Errorf("%w: invalid jalali date", core.ErrBadRequest)
		}
	case in.Gregorian != "":
		y, m, d, ok := parseDate(in.Gregorian)
		if !ok || y < 622 || y > 4000 {
			return nil, fmt.Errorf("%w: gregorian must be YYYY-MM-DD", core.ErrBadRequest)
		}
		greg = time.Date(y, time.Month(m), d, 0, 0, 0, 0, time.UTC)
		if greg.Year() != y || int(greg.Month()) != m || greg.Day() != d {
			return nil, fmt.Errorf("%w: invalid gregorian date", core.ErrBadRequest)
		}
		jy, jm, jd = GregorianToJalali(greg)
	default:
		tehran := time.FixedZone("+0330", 3*3600+30*60)
		now := s.now().In(tehran)
		greg = time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
		jy, jm, jd = GregorianToJalali(greg)
	}
	if err := s.charge(ctx); err != nil {
		return nil, err
	}
	holiday := ""
	if days, ok := fixedSolarHolidays[jm]; ok {
		holiday = days[jd]
	}
	return json.Marshal(map[string]any{
		"jalali":         fmt.Sprintf("%04d-%02d-%02d", jy, jm, jd),
		"gregorian":      greg.Format("2006-01-02"),
		"weekday":        greg.Weekday().String(),
		"jalali_leap":    IsJalaliLeap(jy),
		"holiday":        holiday,
		"holiday_source": "own_fixed_solar_table",
		"lunar_holidays": "unavailable_official_table_missing",
		"prayer_times":   "unavailable_official_table_missing",
	})
}

// --- Persian number to words ---

var (
	ones    = []string{"", "یک", "دو", "سه", "چهار", "پنج", "شش", "هفت", "هشت", "نه"}
	teens   = []string{"ده", "یازده", "دوازده", "سیزده", "چهارده", "پانزده", "شانزده", "هفده", "هجده", "نوزده"}
	tens    = []string{"", "", "بیست", "سی", "چهل", "پنجاه", "شصت", "هفتاد", "هشتاد", "نود"}
	hundred = []string{"", "صد", "دویست", "سیصد", "چهارصد", "پانصد", "ششصد", "هفتصد", "هشتصد", "نهصد"}
	scales  = []string{"", "هزار", "میلیون", "میلیارد", "تریلیون", "کوادریلیون"}
)

func threeDigits(n int) string {
	var parts []string
	if h := n / 100; h > 0 {
		parts = append(parts, hundred[h])
	}
	rest := n % 100
	switch {
	case rest >= 10 && rest < 20:
		parts = append(parts, teens[rest-10])
	case rest > 0:
		if t := rest / 10; t > 0 {
			parts = append(parts, tens[t])
		}
		if o := rest % 10; o > 0 {
			parts = append(parts, ones[o])
		}
	}
	return strings.Join(parts, " و ")
}

// NumberToWords renders an integer in Persian words.
func NumberToWords(n int64) (string, bool) {
	if n == 0 {
		return "صفر", true
	}
	// Scales end at quadrillion: |n| must stay below 10^18.
	// This also refuses math.MinInt64 explicitly instead of
	// overflowing on negation into an empty "negative" result.
	if n >= 1000000000000000000 || n <= -1000000000000000000 {
		return "", false
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var groups []string
	scale := 0
	for n > 0 {
		if scale >= len(scales) {
			return "", false
		}
		g := int(n % 1000)
		if g > 0 {
			part := threeDigits(g)
			if scales[scale] != "" {
				part += " " + scales[scale]
			}
			groups = append([]string{part}, groups...)
		}
		n /= 1000
		scale++
	}
	out := strings.Join(groups, " و ")
	if neg {
		out = "منفی " + out
	}
	return out, true
}

type numberWordsRequest struct {
	Number int64 `json:"number"`
}

func (s *Service) numberWords(ctx context.Context, req []byte) ([]byte, error) {
	var in numberWordsRequest
	if err := decode(req, &in); err != nil {
		return nil, err
	}
	words, ok := NumberToWords(in.Number)
	if !ok {
		return nil, fmt.Errorf("%w: number out of range", core.ErrBadRequest)
	}
	if err := s.charge(ctx); err != nil {
		return nil, err
	}
	return json.Marshal(map[string]any{"number": in.Number, "words": words})
}
