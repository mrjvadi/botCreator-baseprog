package main

import (
	"context"
	"encoding/json"
	"log"
	"os"
	"strings"
	"time"

	"github.com/nats-io/nats.go"

	"baseprog/internal/platform/busid"
	"baseprog/internal/services/nilagent"
)

// Nil wiring (LAW-BASEPROG-NIL-02/03/06/14, round 2): consumer
// projects come from BASEPROG_NIL_PROJECTS_FILE registry config, each
// with its own bus credential and only the nil edges its registered
// scopes allow; without the file only creatorbot is registered. The
// seal key comes only from BASEPROG_NIL_SEAL_KEY env/secret and the
// external-confirmation verifier from BASEPROG_NIL_CONFIRM_PUBKEY; in
// production (BASEPROG_ENV=production) either missing fails startup,
// locally sealing/change/sensitive fail closed. Admin is
// project-scoped by the signed nil.admin:<project> scope, never forced
// to creatorbot. Envelope scope claims are intersected with the
// registered project scopes. Local state: fake model, shadow
// metering, sample prompt; real use closed until court P0 closes.

var nilProjectConfigs []nilagent.ProjectConfig

func productionEnv() bool { return os.Getenv("BASEPROG_ENV") == "production" }

// loadNilProjectConfigs registers config consumer projects before the
// bus registry loads, so a config project without a credential fails.
func loadNilProjectConfigs() []nilagent.ProjectConfig {
	if nilProjectConfigs != nil {
		return nilProjectConfigs
	}
	cfgs := nilagent.DefaultProjectConfigs()
	if path := os.Getenv("BASEPROG_NIL_PROJECTS_FILE"); path != "" {
		raw, err := os.ReadFile(path)
		if err != nil {
			log.Fatalf("nil: project registry config: %v", err)
		}
		parsed, err := nilagent.ParseProjectConfigs(raw)
		if err != nil {
			log.Fatalf("nil: project registry config: %v", err)
		}
		cfgs = parsed
	}
	for _, c := range cfgs {
		if c.ProjectID == busid.CreatorBot {
			continue
		}
		if err := busid.RegisterConsumerProject(c.ProjectID, c.Scopes); err != nil {
			log.Fatalf("nil: %v", err)
		}
	}
	if productionEnv() {
		// Production fails startup without seal key and confirmation
		// verifier, even before the bus connects.
		_ = nilSealKey()
		raw := os.Getenv("BASEPROG_NIL_CONFIRM_PUBKEY")
		if raw == "" {
			log.Fatalf("nil: BASEPROG_NIL_CONFIRM_PUBKEY is required in production")
		}
		if _, err := nilagent.ParseConfirmPubKey(raw); err != nil {
			log.Fatalf("nil: %v", err)
		}
	}
	nilProjectConfigs = cfgs
	return cfgs
}

func nilSealKey() []byte {
	raw := os.Getenv("BASEPROG_NIL_SEAL_KEY")
	if raw == "" {
		if productionEnv() {
			log.Fatalf("nil: BASEPROG_NIL_SEAL_KEY is required in production")
		}
		log.Printf("nil: BASEPROG_NIL_SEAL_KEY unset - provider key sealing refused (local only)")
		return nil
	}
	key, err := nilagent.ParseSealKey(raw)
	if err != nil {
		log.Fatalf("nil: %v", err)
	}
	return key
}

func subscribeNil(bus *busWiring) {
	if bus == nil {
		return
	}
	cfgs := loadNilProjectConfigs()
	svc := nilagent.New(&nilagent.FakeModel{}, nilSealKey())
	if raw := os.Getenv("BASEPROG_NIL_CONFIRM_PUBKEY"); raw != "" {
		pub, err := nilagent.ParseConfirmPubKey(raw)
		if err != nil {
			log.Fatalf("nil: %v", err)
		}
		svc.SetConfirmationVerifier(pub)
	} else if productionEnv() {
		log.Fatalf("nil: BASEPROG_NIL_CONFIRM_PUBKEY is required in production")
	} else {
		log.Printf("nil: BASEPROG_NIL_CONFIRM_PUBKEY unset - change/sensitive fail closed (local only)")
	}
	registeredScopes := map[string]map[string]bool{}
	for _, c := range cfgs {
		if err := svc.RegisterProjectConfig(c); err != nil {
			log.Fatalf("nil: register project %s: %v", c.ProjectID, err)
		}
		set := map[string]bool{}
		for _, sc := range c.Scopes {
			set[sc] = true
		}
		registeredScopes[c.ProjectID] = set
	}

	handle := func(subject string, admin bool) func(*nats.Msg) {
		verifier := bus.verifier.Clone()
		return func(m *nats.Msg) {
			claims, err := verifier.Verify(m, subject)
			if err != nil || !busid.CanRequest(claims.Identity, subject) {
				log.Printf("nil %s: forged/unsigned/no-edge request rejected", subject)
				return
			}
			claimed := map[string]bool{}
			for _, sc := range strings.Split(claims.Scope, ",") {
				if sc = strings.TrimSpace(sc); sc != "" {
					claimed[sc] = true
				}
			}
			id := nilagent.Identity{ProjectID: claims.Identity,
				Operator: claims.Operator, Role: claims.Role, Scopes: map[string]bool{}}
			var out []byte
			var herr error
			if admin {
				if claims.Identity != busid.AdminPanel || claims.Operator == "" {
					log.Printf("nil %s: admin delegation required", subject)
					return
				}
				var peek struct {
					ProjectID string `json:"project_id"`
				}
				_ = json.Unmarshal(m.Data, &peek)
				projectID, perr := nilagent.AdminProjectFromScopes(claimed, peek.ProjectID)
				if perr != nil {
					out, _ = json.Marshal(map[string]string{"error": "forbidden"})
				} else {
					id.ProjectID = projectID
					id.Scopes = map[string]bool{nilagent.ScopeAdmin: true}
					action := strings.TrimPrefix(subject, "svc.v1.nil.admin.")
					if action == "settings" {
						action = "settings.get"
					}
					if action == "providers" {
						action = "providers.list"
					}
					out, herr = svc.AdminHandle(context.Background(), id, action, m.Data)
				}
			} else {
				for sc := range claimed {
					if registeredScopes[claims.Identity][sc] {
						id.Scopes[sc] = true
					}
				}
				out, herr = svc.HandleBus(context.Background(), id, subject, m.Data)
			}
			if herr != nil {
				out, _ = json.Marshal(map[string]string{"error": nilagent.ErrorCode(herr)})
			}
			reply := &nats.Msg{Subject: m.Reply, Data: out, Header: nats.Header{}}
			if err := bus.signers["nil"].Sign(reply, subject, busid.Claims{}, time.Minute); err != nil {
				return
			}
			_ = bus.conns["nil"].PublishMsg(reply)
		}
	}
	for _, subject := range nilagent.ContractSubjects {
		if _, err := bus.conns["nil"].Subscribe(subject, handle(subject, false)); err != nil {
			log.Fatalf("nil subscribe %s: %v", subject, err)
		}
	}
	for _, ep := range busid.InternalEndpoints["nil"] {
		subject := "svc.v1.nil." + ep
		if _, err := bus.conns["nil"].Subscribe(subject, handle(subject, true)); err != nil {
			log.Fatalf("nil subscribe %s: %v", subject, err)
		}
	}
}
