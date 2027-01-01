package busid

import (
	"strings"
	"testing"
)

// LAW-BASEPROG-INTERNAL-10 / STT-03/06: stt has its own identity,
// the only request edge into svc.v1.stt.transcribe is music with a
// declared instance+scope delegation, and the generated server ACL
// gives nobody else publish or subscribe access to it. All-to-all
// stays forbidden.
func TestSTTEdgeAndACL(t *testing.T) {
	if !KnownIdentity("stt") {
		t.Fatal("stt identity missing")
	}
	found := false
	for _, id := range AppIdentities {
		if id == "stt" {
			found = true
		}
	}
	if !found {
		t.Fatal("stt missing from app identity bundle")
	}
	edge, ok := EdgeFor("music", "svc.v1.stt.transcribe")
	if !ok || edge.To != "stt" || edge.DelegationScope != "stt.transcribe" {
		t.Fatalf("music->stt edge = %+v ok=%v", edge, ok)
	}
	for _, id := range IdentitiesList() {
		if id == "music" {
			continue
		}
		if CanRequest(id, "svc.v1.stt.transcribe") {
			t.Fatalf("%s can request stt.transcribe; only music may", id)
		}
	}
	if len(PublicEndpoints["stt"]) != 0 {
		t.Fatal("stt must have no consumer surface")
	}
	acl := ACL()
	contains := func(list []string, v string) bool {
		for _, s := range list {
			if s == v {
				return true
			}
		}
		return false
	}
	if !contains(acl["music"].Publish, "svc.v1.stt.transcribe") {
		t.Fatal("music ACL cannot publish stt.transcribe")
	}
	if !contains(acl["stt"].Subscribe, "svc.v1.stt.transcribe") {
		t.Fatal("stt ACL cannot subscribe its own endpoint")
	}
	for _, id := range []string{CreatorBot, AdminPanel, "news", "currency", "nil", "chart"} {
		if contains(acl[id].Publish, "svc.v1.stt.transcribe") ||
			contains(acl[id].Subscribe, "svc.v1.stt.transcribe") {
			t.Fatalf("%s ACL reaches stt.transcribe", id)
		}
	}
	// music.voice-search is a consumer endpoint with API-key scope
	// on top; stt.transcribe is not in the consumer edge set.
	if !CanRequest(CreatorBot, "svc.v1.music.voice-search") {
		t.Fatal("consumer edge to music.voice-search missing")
	}
	reg := &Registry{Keys: map[string]string{}}
	for _, id := range IdentitiesList() {
		reg.Keys[id] = testSigner(t, id).PublicKey()
	}
	cfg, err := ServerConfig(reg)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(cfg, "# identity: stt") ||
		!strings.Contains(cfg, `"svc.v1.stt.transcribe"`) {
		t.Fatal("server ACL config missing stt identity/subject")
	}
}
