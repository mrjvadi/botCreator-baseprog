package admin

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

// B2-P1-05 round 3: the panel edit journey must carry the record
// version. Round 2 made update version mandatory for a versioned
// record, but the panel JS readEditorRecord payload had no version at
// all, so every panel edit of a versioned record was rejected as a
// concurrent change. The JS now keeps the version openSymbolEditor
// read in editingVersion, sends it in the edit payload only (a fresh
// create sends no version, a legacy record sends 0), and re-reads the
// record after a successful save so a second consecutive edit sends
// the fresh version. The backend journey with the exact JS payload
// shape is proven in currency's wave1_round3_test.go; this test pins
// the JS wiring itself and the Go payload shape it feeds.
func TestRound3PanelEditorCarriesVersion(t *testing.T) {
	data, err := os.ReadFile("static/index.html")
	if err != nil {
		t.Fatal(err)
	}
	page := string(data)
	for _, want := range []string{
		"let editingVersion = null;",
		// openSymbolEditor keeps the version it read (0 for legacy,
		// null while creating a fresh symbol).
		"editingVersion = rec ? (rec.version || 0) : null;",
		// readEditorRecord sends it on edit only, never on create.
		"if (editingSymbol !== null) rec.version = editingVersion ?? 0;",
	} {
		if !strings.Contains(page, want) {
			t.Fatalf("panel JS missing %q", want)
		}
	}

	// The save handler re-reads the saved record after the write and
	// refreshes editingVersion from it, in that order, so the next
	// consecutive edit does not send the stale version.
	save := page[strings.Index(page, "$('symSave').onclick"):]
	put := strings.Index(save, "method: 'PUT'")
	reread := strings.Index(save, "const fresh = await api('/api/currency/symbol?symbol='")
	refresh := strings.Index(save, "editingVersion = fresh.version || 0;")
	if put < 0 || reread < 0 || refresh < 0 || !(put < reread && reread < refresh) {
		t.Fatalf("save handler must PUT, then re-read, then refresh editingVersion (put=%d reread=%d refresh=%d)", put, reread, refresh)
	}

	// Go side of the same payload: a versioned edit record marshals
	// its version to currency, and a create/legacy record with
	// version 0 omits it (currency treats that as the legacy path).
	versioned, err := json.Marshal(SymbolRecord{Symbol: "panelcoin", Version: 2, Reason: "r", Confirm: true})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(versioned), `"version":2`) {
		t.Fatalf("versioned panel payload = %s, want version carried", versioned)
	}
	fresh, err := json.Marshal(SymbolRecord{Symbol: "panelcoin", Reason: "r", Confirm: true})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(fresh), `"version"`) {
		t.Fatalf("create panel payload = %s, want no version field", fresh)
	}
	// And the record the editor reads decodes its version.
	var rec SymbolRecord
	if err := json.Unmarshal([]byte(`{"symbol":"panelcoin","version":3,"aliases":[],"sources":[]}`), &rec); err != nil {
		t.Fatal(err)
	}
	if rec.Version != 3 {
		t.Fatalf("decoded record version = %d, want 3", rec.Version)
	}
}
