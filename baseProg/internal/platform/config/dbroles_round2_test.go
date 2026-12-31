package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A2-P1-19 round 2 (in-repo part): separate runtime/migration/
// readonly/bootstrap credentials and roles in compose, init
// scripts and the deploy gate. Real-server creation and tested
// restore remain explicit owner work, not claimed here.
func TestSeparateDatabaseRolesInRepo(t *testing.T) {
	root := filepath.Join("..", "..", "..")
	read := func(rel string) string {
		data, err := os.ReadFile(filepath.Join(root, rel))
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	compose := read("docker-compose.yml")
	for _, want := range []string{
		"MONGO_MIGRATE_PASSWORD", "MONGO_READONLY_PASSWORD",
		"baseprog-app:${ELASTIC_APP_PASSWORD",
	} {
		if !strings.Contains(compose, want) {
			t.Errorf("compose missing %q", want)
		}
	}
	if strings.Contains(compose, "http://elastic:") {
		t.Error("app still connects as elastic superuser")
	}
	init := read(filepath.Join("scripts", "mongo-init.js"))
	for _, want := range []string{"baseprog-app", "baseprog-migrate", "baseprog-readonly", "readWrite", "dbAdmin", `"read"`} {
		if !strings.Contains(init, want) {
			t.Errorf("mongo-init missing %q", want)
		}
	}
	deploy := read(filepath.Join("scripts", "deploy.sh"))
	for _, want := range []string{
		"strong:MONGO_MIGRATE_PASSWORD", "strong:MONGO_READONLY_PASSWORD",
		"strong:ELASTIC_APP_PASSWORD", "distinct:MONGO_ROOT_PASSWORD",
		"distinct:ELASTIC_PASSWORD,ELASTIC_APP_PASSWORD",
	} {
		if !strings.Contains(deploy, want) {
			t.Errorf("deploy gate missing %q", want)
		}
	}
}

// Runtime must not connect as a privileged database user.
func TestValidateRuntimeDBUser(t *testing.T) {
	for _, raw := range []string{
		"mongodb://root:secret@mongo:27017/baseprog",
		"mongodb://baseprog-root:secret@mongo:27017/baseprog",
		"http://elastic:secret@elasticsearch:9200",
	} {
		if err := validateRuntimeDBUser("DB_URL", raw); err == nil {
			t.Errorf("privileged runtime user accepted: %s", raw)
		}
	}
	for _, raw := range []string{
		"mongodb://baseprog-app:secret@mongo:27017/baseprog?authSource=baseprog",
		"http://baseprog-app:secret@elasticsearch:9200",
		"mongodb://127.0.0.1:27018/baseprog",
	} {
		if err := validateRuntimeDBUser("DB_URL", raw); err != nil {
			t.Errorf("app runtime user rejected: %s: %v", raw, err)
		}
	}
}
