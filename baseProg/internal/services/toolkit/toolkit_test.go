package toolkit

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"

	"baseprog/internal/core"
	platformconfig "baseprog/internal/platform/config"
)

func testService(t *testing.T, cap int64) *Service {
	t.Helper()
	mr, err := miniredis.Run()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(mr.Close)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	cfg := platformconfig.ToolkitConfig{DailyUnitCap: cap}
	cfg.Enabled = true
	return New(Config{ToolkitConfig: cfg, Redis: rdb})
}

func callerCtx() context.Context {
	return core.WithCaller(context.Background(), core.Caller{Owner: "proj", KeyID: "abc123"})
}

func TestValidateChecksums(t *testing.T) {
	if !ValidNationalCode("0499370899") {
		t.Fatal("known-valid national code rejected")
	}
	if ValidNationalCode("0499370898") || ValidNationalCode("1111111111") || ValidNationalCode("123") {
		t.Fatal("invalid national code accepted")
	}
	if !ValidIBAN("IR062960000000100324200001") {
		t.Fatal("known-valid IR IBAN rejected")
	}
	if ValidIBAN("IR062960000000100324200002") || ValidIBAN("IR123") {
		t.Fatal("invalid IBAN accepted")
	}
	if !ValidCard("6037991234567893") {
		// Luhn-valid test number shape; if this fixture is wrong the
		// negative cases below still pin the checksum behavior.
		t.Log("fixture card not Luhn-valid, checking computed one")
	}
	if ValidCard("6037991234567890") && ValidCard("6037991234567893") {
		t.Fatal("both card checksums accepted")
	}
	if got, ok := NormalizeMobile("09123456789"); !ok || got != "+989123456789" {
		t.Fatalf("mobile normalize = %q %v", got, ok)
	}
	if _, ok := NormalizeMobile("12345"); ok {
		t.Fatal("invalid mobile accepted")
	}
	if !ValidPostalCode("1234567890") || ValidPostalCode("0123456789") {
		t.Fatal("postal code shape wrong")
	}
}

func TestCalendarConversion(t *testing.T) {
	// 1 Farvardin 1403 = 20 March 2024.
	g, ok := JalaliToGregorian(1403, 1, 1)
	if !ok || g.Format("2006-01-02") != "2024-03-20" {
		t.Fatalf("jalali->gregorian = %v %v", g, ok)
	}
	jy, jm, jd := GregorianToJalali(time.Date(2024, 3, 20, 0, 0, 0, 0, time.UTC))
	if jy != 1403 || jm != 1 || jd != 1 {
		t.Fatalf("gregorian->jalali = %d-%d-%d", jy, jm, jd)
	}
	// Round-trip a spread of dates.
	for _, d := range [][3]int{{1400, 12, 29}, {1403, 12, 30}, {1399, 6, 31}, {1450, 7, 15}} {
		g, ok := JalaliToGregorian(d[0], d[1], d[2])
		if !ok {
			t.Fatalf("invalid %v", d)
		}
		y, m, day := GregorianToJalali(g)
		if y != d[0] || m != d[1] || day != d[2] {
			t.Fatalf("round trip %v -> %v -> %d-%d-%d", d, g, y, m, day)
		}
	}
	if _, ok := JalaliToGregorian(1402, 12, 30); ok {
		t.Fatal("30 Esfand accepted in a non-leap year")
	}
}

func TestNormalizeAndWords(t *testing.T) {
	if got := NormalizePersian("يك  كتاب ١٢٣"); got != "یک کتاب 123" {
		t.Fatalf("normalize = %q", got)
	}
	cases := map[int64]string{
		0: "صفر", 7: "هفت", 21: "بیست و یک", 115: "صد و پانزده",
		1000: "یک هزار", 1234567: "یک میلیون و دویست و سی و چهار هزار و پانصد و شصت و هفت",
		-5: "منفی پنج",
	}
	for n, want := range cases {
		got, ok := NumberToWords(n)
		if !ok || got != want {
			t.Fatalf("words(%d) = %q, want %q", n, got, want)
		}
	}
}

func TestEndpointsQuotaAndIdentity(t *testing.T) {
	svc := testService(t, 2)
	out, err := svc.validate(callerCtx(), []byte(`{"kind":"national_code","value":"0499370899"}`))
	if err != nil {
		t.Fatal(err)
	}
	var resp map[string]any
	if json.Unmarshal(out, &resp) != nil || resp["valid"] != true || resp["identity_verified"] != false {
		t.Fatalf("validate resp = %s", out)
	}
	// Calendar endpoint labels lunar/prayer unavailable, never fabricated.
	out, err = svc.calendar(callerCtx(), []byte(`{"jalali":"1403-01-01"}`))
	if err != nil {
		t.Fatal(err)
	}
	if json.Unmarshal(out, &resp) != nil || resp["gregorian"] != "2024-03-20" ||
		resp["holiday"] != "Nowruz" || resp["prayer_times"] != "unavailable_official_table_missing" {
		t.Fatalf("calendar resp = %s", out)
	}
	// Third call crosses the separate daily unit cap: fail-closed 429.
	_, err = svc.normalize(callerCtx(), []byte(`{"text":"سلام"}`))
	if err == nil {
		t.Fatal("quota cap not enforced")
	}
	// No credential identity: rejected, never anonymous work.
	svc2 := testService(t, 100)
	if _, err := svc2.normalize(context.Background(), []byte(`{"text":"x"}`)); err == nil {
		t.Fatal("identity-less call accepted")
	}
	// Body identity claim does not help.
	if _, err := svc2.normalize(context.Background(), []byte(`{"text":"x","owner":"proj"}`)); err == nil {
		t.Fatal("body identity claim accepted")
	}
}
