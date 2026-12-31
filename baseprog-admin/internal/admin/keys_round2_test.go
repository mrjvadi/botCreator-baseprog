package admin

import (
	"os"
	"strings"
	"testing"
)

// A2-P1-02 round 2: panel create/rotate/migrate default to
// server-generated keys, manual key is optional, and the generated
// key is shown once with a save warning and never stored/logged.
func TestPanelGeneratedKeyJourney(t *testing.T) {
	data, err := os.ReadFile("static/index.html")
	if err != nil {
		t.Fatal(err)
	}
	html := string(data)
	for _, want := range []string{
		"generated_key", "showGeneratedKey",
		"فقط همین یک بار نشان داده می‌شود",
		"خالی = تولید سروری",
		"فقط در قالب تصادفی واقعی",
		"bp_ با بدنه base64url دست‌کم 43 نویسه",
		"هگز دست‌کم 64 نویسه",
		"base64url بدون پیشوند دست‌کم 43 نویسه",
	} {
		if !strings.Contains(html, want) {
			t.Errorf("panel missing %q", want)
		}
	}
	for _, banned := range []string{
		"localStorage.setItem", "sessionStorage.setItem",
		"console.log(res.generated_key", "console.log(generated",
		"کلید و مالک و scope لازم است",
		"مقدار کلید تازه را وارد کن",
	} {
		if strings.Contains(html, banned) {
			t.Errorf("panel contains banned %q", banned)
		}
	}
}
