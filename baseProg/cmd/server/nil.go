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

// Nil wiring (LAW-BASEPROG-NIL-02/03/06/14, rounds 2-3): consumer
// projects come from BASEPROG_NIL_PROJECTS_FILE registry config, each
// instance with its own bus credential identity
// "<project>--<instance>" and only the nil edges its registered
// scopes allow (creatorbot included: its config scope limit is on
// the fixed busid edges/ACL); without the file only creatorbot
// instance main is registered. The signed envelope always carries
// the instance and an empty instance never reaches the service. The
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
		if err := busid.RegisterConsumerProject(c.ProjectID, c.Scopes, c.Instances); err != nil {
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
	registeredInstances := map[string]map[string]bool{}
	for _, c := range cfgs {
		if err := svc.RegisterProjectConfig(c); err != nil {
			log.Fatalf("nil: register project %s: %v", c.ProjectID, err)
		}
		set := map[string]bool{}
		for _, sc := range c.Scopes {
			set[sc] = true
		}
		registeredScopes[c.ProjectID] = set
		instSet := map[string]bool{}
		for _, inst := range c.Instances {
			instSet[inst] = true
		}
		registeredInstances[c.ProjectID] = instSet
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
			var peek struct {
				ProjectID  string `json:"project_id"`
				InstanceID string `json:"instance_id"`
			}
			_ = json.Unmarshal(m.Data, &peek)
			id, ierr := nilIdentityFromClaims(claims, claimed, registeredScopes,
				registeredInstances, admin, peek.ProjectID, peek.InstanceID)
			var out []byte
			var herr error
			if ierr != nil {
				out, _ = json.Marshal(map[string]string{"error": "forbidden"})
			} else if admin {
				action := strings.TrimPrefix(subject, "svc.v1.nil.admin.")
				if action == "settings" {
					action = "settings.get"
				}
				if action == "providers" {
					action = "providers.list"
				}
				out, herr = svc.AdminHandle(context.Background(), id, action, m.Data)
			} else {
				out, herr = svc.HandleBus(context.Background(), id, subject, m.Data)
			}
			if herr != nil {
				out, _ = json.Marshal(map[string]string{"error": nilagent.ErrorCode(herr)})
			}
			reply := &nats.Msg{Subject: m.Reply, Data: out, Header: nats.Header{}}
			if err := bus.signers["nil"].Sign(reply, subject, busid.Claims{Instance: claims.Instance}, time.Minute); err != nil {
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

// nilIdentityFromClaims builds the service identity only from the
// verified envelope claims and the registered config. Contract path:
// the credential identity must be a registered "<project>--<instance>"
// and the signed instance claim must equal that instance; scopes are
// the intersection of claimed and registered scopes. Admin path: the
// admin-panel delegation scope nil.admin:<project> picks the project
// and the signed instance claim must be a registered instance of it.
// An empty instance is always rejected, and a body instance that
// disagrees with the envelope is rejected, never trusted.
func nilIdentityFromClaims(claims busid.Claims, claimed map[string]bool,
	registeredScopes, registeredInstances map[string]map[string]bool,
	admin bool, peekProject, peekInstance string) (nilagent.Identity, error) {
	if claims.Instance == "" {
		return nilagent.Identity{}, nilagent.ErrForbidden
	}
	if peekInstance != "" && peekInstance != claims.Instance {
		return nilagent.Identity{}, nilagent.ErrForbidden
	}
	id := nilagent.Identity{InstanceID: claims.Instance,
		Operator: claims.Operator, Role: claims.Role, Scopes: map[string]bool{}}
	if admin {
		if claims.Identity != busid.AdminPanel || claims.Operator == "" {
			return nilagent.Identity{}, nilagent.ErrForbidden
		}
		projectID, err := nilagent.AdminProjectFromScopes(claimed, peekProject)
		if err != nil {
			return nilagent.Identity{}, err
		}
		if !registeredInstances[projectID][claims.Instance] {
			return nilagent.Identity{}, nilagent.ErrForbidden
		}
		id.ProjectID = projectID
		id.Scopes = map[string]bool{nilagent.ScopeAdmin: true}
		return id, nil
	}
	projectID, instanceID, ok := busid.ConsumerIdentityProject(claims.Identity)
	if !ok || instanceID != claims.Instance {
		return nilagent.Identity{}, nilagent.ErrForbidden
	}
	id.ProjectID = projectID
	for sc := range claimed {
		if registeredScopes[projectID][sc] {
			id.Scopes[sc] = true
		}
	}
	return id, nil
}
