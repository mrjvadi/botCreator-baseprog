package busid

import "testing"

// Wave-1 API services (LAW-BASEPROG-API-06/07/08/16): own
// identities, consumer edges only to public endpoints, links
// abuse endpoints only for the admin panel, no all-to-all.
func TestWave1APIEdges(t *testing.T) {
	for _, id := range []string{"toolkit", "validation", "links"} {
		if !KnownIdentity(id) {
			t.Fatalf("%s identity missing", id)
		}
		found := false
		for _, app := range AppIdentities {
			if app == id {
				found = true
			}
		}
		if !found {
			t.Fatalf("%s missing from app identity bundle", id)
		}
	}
	public := map[string][]string{
		"toolkit":    {"validate", "calendar", "normalize", "number-words"},
		"validation": {"risk", "appeal", "appeal-status"},
		"links":      {"create", "list", "get", "disable", "stats", "qr", "report"},
		"telegram":   {"bot-register", "bot-list", "bot-delete", "send", "status", "cancel", "usage"},
	}
	for svc, eps := range public {
		for _, ep := range eps {
			subject := "svc.v1." + svc + "." + ep
			if !CanRequest(CreatorBot, subject) {
				t.Fatalf("creatorbot has no edge to %s", subject)
			}
			for _, other := range []string{"currency", "news", "music", "nil", "stt", "toolkit", "validation", "links", "telegram"} {
				if other != svc && CanRequest(other, subject) {
					t.Fatalf("%s can request %s; consumer surface only", other, subject)
				}
			}
		}
	}
	for _, ep := range []string{"abuse-disable", "abuse-enable"} {
		subject := "svc.v1.links." + ep
		if !CanRequest(AdminPanel, subject) {
			t.Fatalf("admin panel has no edge to %s", subject)
		}
		if CanRequest(CreatorBot, subject) {
			t.Fatalf("creatorbot can request internal %s", subject)
		}
	}
	acl := ACL()
	contains := func(list []string, v string) bool {
		for _, x := range list {
			if x == v {
				return true
			}
		}
		return false
	}
	if !contains(acl["links"].Subscribe, "svc.v1.links.create") ||
		!contains(acl["toolkit"].Subscribe, "svc.v1.toolkit.validate") ||
		!contains(acl["validation"].Subscribe, "svc.v1.validation.risk") ||
		!contains(acl["telegram"].Subscribe, "svc.v1.telegram.send") {
		t.Fatal("wave-1 ACL subscribe missing")
	}
	if contains(acl["currency"].Publish, "svc.v1.links.create") ||
		contains(acl[CreatorBot].Publish, "svc.v1.links.abuse-disable") {
		t.Fatal("wave-1 ACL publish too wide")
	}
	if !KnownAgent("telegram", "send-queue") {
		t.Fatal("send-queue agent not registered")
	}
}
