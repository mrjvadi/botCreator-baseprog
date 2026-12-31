package admin

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// A2-P1-02 round 6: the one-time generated-key box lives in the
// fixed generatedKeyWrap container OUTSIDE keysTableWrap, so the
// async loadKeys list render (keysWrap.innerHTML) can never wipe
// it; it stays until the operator closes it and is never stored.
func TestPanelGeneratedKeySurvivesLoadKeys(t *testing.T) {
	data, err := os.ReadFile("static/index.html")
	if err != nil {
		t.Fatal(err)
	}
	html := string(data)

	// Structure: generatedKeyWrap is a sibling before keysTableWrap,
	// not nested inside the list container loadKeys replaces.
	genIdx := strings.Index(html, `id="generatedKeyWrap"`)
	listIdx := strings.Index(html, `id="keysTableWrap"`)
	if genIdx < 0 || listIdx < 0 || genIdx > listIdx {
		t.Fatalf("generatedKeyWrap must exist before keysTableWrap (gen=%d list=%d)", genIdx, listIdx)
	}
	if !strings.Contains(html, "generatedKeyWrap = $('generatedKeyWrap')") {
		t.Fatal("generatedKeyWrap element is not wired")
	}
	// showGeneratedKey appends to the fixed container, never to the
	// list container; loadKeys only replaces the list container.
	if !strings.Contains(html, "generatedKeyWrap.prepend(box)") ||
		strings.Contains(html, "keysWrap.prepend(box)") {
		t.Fatal("showGeneratedKey must prepend to generatedKeyWrap, not keysWrap")
	}
	if strings.Contains(html, "generatedKeyWrap.innerHTML") {
		t.Fatal("nothing may replace generatedKeyWrap.innerHTML")
	}
	// All 3 journeys show the key and refresh the list.
	if n := strings.Count(html, "showGeneratedKey(res); loadKeys();"); n != 3 {
		t.Fatalf("create/rotate/migrate journeys = %d, want 3", n)
	}
	// Close clears the value and removes the box; no storage.
	if !strings.Contains(html, "val.textContent = ''; box.remove();") {
		t.Fatal("close must clear the value and remove the box")
	}
	for _, banned := range []string{"localStorage", "sessionStorage"} {
		if strings.Contains(html, banned) {
			t.Fatalf("panel contains banned %q", banned)
		}
	}
}

// DOM journey with a fixed script: extract the real
// showGeneratedKey from index.html and run it under node with a
// minimal DOM stub. For create, rotate, and migrate, the list
// response resolves late (keysWrap.innerHTML replaced after the
// box is shown); the generated key must still be visible, and
// after the operator closes it, it must be gone. Storage access
// throws, proving the journey never touches it.
func TestPanelGeneratedKeyDOMJourneyLateList(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not available for DOM journey script")
	}
	data, err := os.ReadFile("static/index.html")
	if err != nil {
		t.Fatal(err)
	}
	html := string(data)
	start := strings.Index(html, "function showGeneratedKey(res) {")
	end := strings.Index(html, "function scopesOf(id)")
	if start < 0 || end < 0 || end <= start {
		t.Fatal("showGeneratedKey not found in index.html")
	}
	fn := html[start:end]

	harness := `
class El {
  constructor(tag) { this.tag = tag; this.children = []; this.parent = null;
    this.className = ''; this.dir = ''; this.onclick = null; this._text = ''; this._html = ''; }
  set textContent(v) { this._text = v; if (v === '') this.children = []; }
  get textContent() { return this._text + this.children.map(c => c.textContent).join(''); }
  set innerHTML(v) { this._html = v; this.children = []; this._text = ''; }
  get innerHTML() { return this._html; }
  append(...cs) { for (const c of cs) { c.parent = this; this.children.push(c); } }
  prepend(c) { c.parent = this; this.children.unshift(c); }
  remove() { if (this.parent) this.parent.children = this.parent.children.filter(c => c !== this); }
}
const keysWrap = new El('div');
const generatedKeyWrap = new El('div');
const document = { createElement: (tag) => new El(tag) };
const navigator = { clipboard: { writeText: () => {} } };
const boom = () => { throw new Error('storage touched'); };
globalThis.localStorage = { setItem: boom, getItem: boom };
globalThis.sessionStorage = { setItem: boom, getItem: boom };
` + fn + `
(async () => {
  for (const journey of ['create', 'rotate', 'migrate']) {
    const key = 'bp_generated_' + journey + '_0123456789abcdef';
    showGeneratedKey({ generated_key: key });
    // Late list response: loadKeys replaces only the list container.
    await new Promise(r => setTimeout(r, 20));
    keysWrap.innerHTML = '<table><tbody><tr><td>bp_••••masked</td></tr></tbody></table>';
    if (!generatedKeyWrap.textContent.includes(key)) {
      console.error(journey + ': generated key wiped by late loadKeys');
      process.exit(1);
    }
    if (keysWrap.textContent.includes(key) || keysWrap.innerHTML.includes(key)) {
      console.error(journey + ': generated key leaked into list');
      process.exit(1);
    }
    const box = generatedKeyWrap.children[0];
    const close = box.children[3];
    close.onclick();
    if (generatedKeyWrap.textContent.includes(key)) {
      console.error(journey + ': generated key still visible after close');
      process.exit(1);
    }
  }
  console.log('DOM journey ok: create/rotate/migrate survive late list, close clears');
})();
`
	script := filepath.Join(t.TempDir(), "journey.js")
	if err := os.WriteFile(script, []byte(harness), 0o600); err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command(node, script).CombinedOutput()
	if err != nil {
		t.Fatalf("DOM journey failed: %v\n%s", err, out)
	}
	if !strings.Contains(string(out), "DOM journey ok") {
		t.Fatalf("DOM journey output = %s", out)
	}
}
