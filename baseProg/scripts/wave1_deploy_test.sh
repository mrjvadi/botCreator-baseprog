#!/usr/bin/env bash
# Wave 1 panel/deploy/docs structural + dry-deploy test
# (F2-P1-01/02/03/04/05/19/20/22, LAW-BASEPROG-ADMIN-20).
# No docker daemon is required or claimed: compose files are
# YAML-parsed and structurally checked, and deploy runs against a
# fake local SSH wrapper and fake docker/curl with fake data.
set -euo pipefail
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
fail=0
check() { # check <name> <command...>
	local name="$1"; shift
	if "$@" >/dev/null 2>&1; then echo "PASS $name"; else echo "FAIL $name"; fail=1; fi
}

python3 - "$ROOT" <<'PY'
import pathlib, re, sys
try:
    import yaml
except ImportError:
    print("FAIL yaml module missing"); sys.exit(1)
root = pathlib.Path(sys.argv[1])
ok = True
def expect(cond, name):
    global ok
    print(("PASS " if cond else "FAIL ") + name)
    ok = ok and cond
for rel in ["baseProg/docker-compose.yml","baseProg/docker-compose.server.yml",
            "baseprog-admin/docker-compose.yml","baseprog-admin/docker-compose.server.yml"]:
    d = yaml.safe_load((root/rel).read_text())
    expect(bool(d.get("services")), f"yaml parse {rel}")
base = yaml.safe_load((root/"baseProg/docker-compose.yml").read_text())
for svc, cfg in base["services"].items():
    expect("healthcheck" in cfg, f"healthcheck {svc}")
    expect(cfg.get("restart") == "unless-stopped", f"restart uniform {svc}")
    expect(cfg.get("cap_drop") == ["ALL"], f"cap_drop {svc}")
    expect("latest" not in str(cfg.get("image","")), f"no latest {svc}")
    for port in cfg.get("ports", []):
        expect(str(port).startswith("127.0.0.1:"), f"loopback port {svc} {port}")
expect(base["services"]["nats"].get("profiles") == ["local"], "nats local profile")
expect(base["services"]["elasticsearch"].get("profiles") == ["local"], "es local profile")
admin = yaml.safe_load((root/"baseprog-admin/docker-compose.yml").read_text())
expect("healthcheck" in admin["services"]["admin"], "healthcheck admin")
server = (root/"baseProg/docker-compose.server.yml").read_text()
expect('ELASTICSEARCH_URL: ""' in server, "server es url empty")
for rel in ["baseProg/Dockerfile"]:
    text = (root/rel).read_text()
    expect(text.count("sha256sum -c") >= 3, "dockerfile download checksums")
    expect("COPY data/jokes" in text, "jokes corpus in image")
for rel in ["baseprog-admin/.dockerignore", "baseProg/.dockerignore"]:
    text = (root/rel).read_text()
    expect(".env" in text and "!.env.example" in text, f"dockerignore {rel}")
# env completeness (round 2): EVERY env-reading helper in both
# modules plus compose interpolation names must be in the module
# .env.example. Helpers: os.Getenv, os.LookupEnv, getenv,
# env.String/Int/Bool/Duration/Float and envFloat/envNonNegInt
# style local helpers. A helper the regex cannot see is a defect:
# the helper-name scan below fails on any env* call shape outside
# the known list.
# digit-helper probe (ADMIN-21 round-2 amendment): envFoo90 must
# be seen by the helper scan, never silently skipped.
expect(re.findall(r'\b(env[A-Za-z0-9]+)\("([A-Z][A-Z0-9_]+)"', 'envFoo90("SOME_FLAG")') == [("envFoo90", "SOME_FLAG")], "env digit helper envFoo90 scanned")
HELPER = r'(?:os\.Getenv|os\.LookupEnv|getenv|env\.(?:String|Int|Bool|Duration|Float)|envFloat|envNonNegInt|envInt|envBool|envString|envDuration)'
for mod in ["baseProg", "baseprog-admin"]:
    code = set()
    unknown_helpers = set()
    for p in (root/mod).rglob("*.go"):
        if p.name.endswith("_test.go"):
            continue
        text = p.read_text(errors="ignore")
        code |= set(re.findall(HELPER + r'\("([A-Z][A-Z0-9_]+)"', text))
        for h in re.findall(r'\b(env[A-Za-z0-9]+)\("[A-Z][A-Z0-9_]+"', text):
            if h not in {"envFloat", "envNonNegInt", "envInt", "envBool", "envString", "envDuration"}:
                unknown_helpers.add(h)
    for p in (root/mod).glob("docker-compose*.yml"):
        code |= set(re.findall(r'\$\{([A-Z][A-Z0-9_]+)', p.read_text()))
    example = set(re.findall(r'^([A-Z][A-Z0-9_]+)=', (root/mod/".env.example").read_text(), re.M))
    missing = code - example - {"ELASTICSEARCH_TEST_URL","MONGO_TEST_URL","NATS_SERVER_BIN","PATH","CHART_TEST_PNG_DIR"}
    expect(not missing, f"env example complete {mod} missing={sorted(missing)}")
    expect(not unknown_helpers, f"env helpers all scanned {mod} unknown={sorted(unknown_helpers)}")
# backup failure must abort deploy in both scripts, never swallowed
for rel in ["baseProg/scripts/deploy.sh", "baseprog-admin/scripts/deploy.sh"]:
    text = (root/rel).read_text()
    expect("backup failed; continuing" not in text and "backup failed; aborting before switch" in text,
           f"deploy backup abort {rel}")
for rel in ["baseProg/scripts/restore.sh", "baseprog-admin/scripts/restore.sh"]:
    text = (root/rel).read_text()
    expect("checksum sidecar" in text and "is required" in text, f"restore sidecar required {rel}")
sys.exit(0 if ok else 1)
PY
[ $? -eq 0 ] || fail=1

# --- dry deploy with fake ssh/docker/curl and fake data ---
TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT
mkdir -p "$TMP/bin" "$TMP/remote"
cat > "$TMP/bin/docker" <<'EOF'
#!/usr/bin/env bash
# Fake docker: volume/image inspect fail (nothing exists yet),
# compose build/up and volume create succeed, run executes tar
# against a local fake volume directory when asked.
case "$1 $2" in
	"volume inspect") [ -d "$FAKE_VOLUMES/$3" ] && exit 0 || exit 1 ;;
	"image inspect") exit 1 ;;
	"volume create") mkdir -p "$FAKE_VOLUMES/$3"; echo "$3"; exit 0 ;;
	"compose "*) echo "fake docker $*"; exit 0 ;;
esac
if [ "$1" = "run" ]; then
	shift
	vol=""; backup=""
	while [ $# -gt 0 ]; do
		case "$1" in
			--rm) shift ;;
			-v) case "$2" in
				*:/data*) vol="${2%%:*}"; shift 2 ;;
				*:/backup*) backup="${2%%:*}"; shift 2 ;;
				*) shift 2 ;;
			esac ;;
			*) break ;;
		esac
	done
	shift # image
	# Translate /data and /backup in the remaining command.
	args=()
	for a in "$@"; do
		a="${a//\/data/$FAKE_VOLUMES/$vol}"
		a="${a//\/backup/$backup}"
		args+=("$a")
	done
	mkdir -p "$FAKE_VOLUMES/$vol"
	exec "${args[@]}"
fi
echo "fake docker $*"
EOF
cat > "$TMP/bin/curl" <<'EOF'
#!/usr/bin/env bash
exit 0
EOF
cat > "$TMP/ssh.sh" <<'EOF'
#!/usr/bin/env bash
export PATH="$FAKE_BIN:$PATH"
exec bash -c "$1"
EOF
chmod +x "$TMP/bin/docker" "$TMP/bin/curl" "$TMP/ssh.sh"
export FAKE_BIN="$TMP/bin" FAKE_VOLUMES="$TMP/volumes"
mkdir -p "$FAKE_VOLUMES"
strong="$(printf 'a%.0s' $(seq 1 40))"
strong2="$(printf 'b%.0s' $(seq 1 40))"
strong3="$(printf 'c%.0s' $(seq 1 40))"
strong4="$(printf 'd%.0s' $(seq 1 40))"
strong5="$(printf 'e%.0s' $(seq 1 40))"
strong6="$(printf 'f%.0s' $(seq 1 40))"
mkdir -p "$TMP/bundle"
for id in platform traffic currency news movies music jokes fortune weather dictionary translation telegram cdn chart nil; do
	touch "$TMP/bundle/$id.seed"; chmod 600 "$TMP/bundle/$id.seed"
done
touch "$TMP/bundle/registry.json" "$TMP/bundle/ca.pem"
cat > "$TMP/remote/.env" <<EOF
API_KEYS=$strong:free
NATS_URL=tls://127.0.0.1:4422
BASEPROG_BUS_IDENTITY_DIR_HOST=$TMP/bundle
DRAGONFLY_PASSWORD=$strong
MONGO_ROOT_PASSWORD=$strong2
MONGO_APP_PASSWORD=$strong3
MONGO_MIGRATE_PASSWORD=$strong4
MONGO_READONLY_PASSWORD=$strong5
ELASTIC_PASSWORD=$strong6
ELASTIC_APP_PASSWORD=$strong2
EOF
# ELASTIC_APP must differ from ELASTIC and DRAGONFLY: strong2 ok.
run_deploy() {
	DEPLOY_SSH_WRAPPER="$TMP/ssh.sh" DEPLOY_REMOTE_DIR="$TMP/remote" \
		PATH="$TMP/bin:$PATH" bash "$ROOT/baseProg/scripts/deploy.sh"
}
if run_deploy >"$TMP/deploy1.log" 2>&1; then echo "PASS dry deploy"; else echo "FAIL dry deploy"; cat "$TMP/deploy1.log"; fail=1; fi
check "current symlink" test -L "$TMP/remote/current"
check "env example shipped" test -f "$TMP/remote/current/.env.example"
if [ -f "$TMP/remote/current/.env" ] && [ ! -L "$TMP/remote/current/.env" ]; then echo "FAIL env shipped as file"; fail=1; else echo "PASS env not shipped"; fi
# Missing required env aborts before packing.
cp "$TMP/remote/.env" "$TMP/env.bak"
grep -v '^DRAGONFLY_PASSWORD=' "$TMP/env.bak" > "$TMP/remote/.env"
if run_deploy >"$TMP/deploy2.log" 2>&1; then echo "FAIL missing env deploy succeeded"; fail=1; else echo "PASS missing env aborts"; fi
cp "$TMP/env.bak" "$TMP/remote/.env"
# Backup + restore round-trip with fake data.
mkdir -p "$FAKE_VOLUMES/baseprog_mongo-data"
echo "fake-data" > "$FAKE_VOLUMES/baseprog_mongo-data/file.txt"
# fake docker volume inspect must succeed for backup: shim via env
cat > "$TMP/bin/docker2" <<'EOF'
EOF
if BACKUP_DIR="$TMP/backups" COMPOSE_PROJECT=baseprog BACKUP_VOLUMES="mongo-data" PATH="$TMP/bin:$PATH" \
	bash -c 'docker() { if [ "$1 $2" = "volume inspect" ]; then return 0; fi; command docker "$@"; }; export -f docker 2>/dev/null; bash "$1"' _ "$ROOT/baseProg/scripts/backup.sh" >"$TMP/backup.log" 2>&1; then
	echo "PASS backup"; else echo "FAIL backup"; cat "$TMP/backup.log"; fail=1; fi
archive="$(ls "$TMP"/backups/mongo-data-*.tar.gz 2>/dev/null | head -1)"
if [ -n "$archive" ]; then
	rm "$FAKE_VOLUMES/baseprog_mongo-data/file.txt"
	if COMPOSE_PROJECT=baseprog PATH="$TMP/bin:$PATH" bash "$ROOT/baseProg/scripts/restore.sh" mongo-data "$archive" >"$TMP/restore.log" 2>&1 \
		&& grep -q fake-data "$FAKE_VOLUMES/baseprog_mongo-data/file.txt"; then
		echo "PASS restore round-trip"
	else echo "FAIL restore round-trip"; cat "$TMP/restore.log"; fail=1; fi
	# Tampered archive checksum aborts.
	echo tamper >> "$archive"
	if COMPOSE_PROJECT=baseprog PATH="$TMP/bin:$PATH" bash "$ROOT/baseProg/scripts/restore.sh" mongo-data "$archive" >/dev/null 2>&1; then
		echo "FAIL tampered restore accepted"; fail=1
	else echo "PASS tampered restore rejected"; fi
fi

# --- round 2 inspector probes, permanent ---
# Restore without a checksum sidecar is rejected (both modules).
if [ -n "$archive" ]; then
	cp "$archive" "$TMP/nosidecar.tar.gz"
	for mod in baseProg baseprog-admin; do
		if COMPOSE_PROJECT=baseprog PATH="$TMP/bin:$PATH" bash "$ROOT/$mod/scripts/restore.sh" mongo-data "$TMP/nosidecar.tar.gz" >/dev/null 2>&1; then
			echo "FAIL restore without sidecar accepted $mod"; fail=1
		else echo "PASS restore without sidecar rejected $mod"; fi
	done
fi
# Backup near the 2000000000 cap refuses before writing anything.
mkdir -p "$FAKE_VOLUMES/baseprog_mongo-data"
truncate -s 1956018451 "$FAKE_VOLUMES/baseprog_mongo-data/big.bin"
rm -rf "$TMP/backups-cap"
if BACKUP_DIR="$TMP/backups-cap" COMPOSE_PROJECT=baseprog BACKUP_VOLUMES="mongo-data" PATH="$TMP/bin:$PATH" \
	bash "$ROOT/baseProg/scripts/backup.sh" >"$TMP/backup-cap.log" 2>&1; then
	echo "FAIL backup near cap written"; fail=1
else echo "PASS backup near cap refused"; fi
if ls "$TMP"/backups-cap/*.tar.gz >/dev/null 2>&1; then
	echo "FAIL backup near cap left an archive"; fail=1
else echo "PASS backup near cap wrote nothing"; fi
# Per-archive budget refuses before writing too.
rm "$FAKE_VOLUMES/baseprog_mongo-data/big.bin"
if BACKUP_DIR="$TMP/backups-cap" COMPOSE_PROJECT=baseprog BACKUP_VOLUMES="mongo-data" \
	BACKUP_MAX_BYTES=10 PATH="$TMP/bin:$PATH" bash "$ROOT/baseProg/scripts/backup.sh" >/dev/null 2>&1; then
	echo "FAIL backup over budget written"; fail=1
else echo "PASS backup over budget refused"; fi
# Failed backup aborts baseProg deploy before switch: current
# symlink must not move and rc must be non-zero.
before="$(readlink "$TMP/remote/current")"
truncate -s 1956018451 "$FAKE_VOLUMES/baseprog_mongo-data/big.bin"
sleep 1
if run_deploy >"$TMP/deploy-backup-fail.log" 2>&1; then
	echo "FAIL deploy with failed backup succeeded"; fail=1
else echo "PASS deploy with failed backup aborted"; fi
if [ "$(readlink "$TMP/remote/current")" = "$before" ]; then
	echo "PASS current unchanged after backup failure"
else echo "FAIL current moved after backup failure"; fail=1; fi
rm "$FAKE_VOLUMES/baseprog_mongo-data/big.bin"
# Same for the admin deploy: a failing backup (volume near cap)
# aborts before any current symlink exists.
mkdir -p "$TMP/remote-admin" "$TMP/bundle-admin" "$FAKE_VOLUMES/baseprog-admin_mongo-data"
touch "$TMP/bundle-admin/admin-panel.seed" "$TMP/bundle-admin/registry.json" "$TMP/bundle-admin/ca.pem"
chmod 600 "$TMP/bundle-admin/admin-panel.seed"
truncate -s 1956018451 "$FAKE_VOLUMES/baseprog-admin_mongo-data/big.bin"
cat > "$TMP/remote-admin/.env" <<EOF
NATS_URL=tls://127.0.0.1:4422
ADMIN_API_KEYS=$strong:op1
BASEPROG_BUS_IDENTITY_DIR_HOST=$TMP/bundle-admin
EOF
if BACKUP_VOLUMES="mongo-data" DEPLOY_SSH_WRAPPER="$TMP/ssh.sh" DEPLOY_REMOTE_DIR="$TMP/remote-admin" \
	PATH="$TMP/bin:$PATH" bash "$ROOT/baseprog-admin/scripts/deploy.sh" >"$TMP/deploy-admin-backup-fail.log" 2>&1; then
	echo "FAIL admin deploy with failed backup succeeded"; fail=1
else echo "PASS admin deploy with failed backup aborted"; fi
if [ -e "$TMP/remote-admin/current" ]; then
	echo "FAIL admin current created after backup failure"; fail=1
else echo "PASS admin current absent after backup failure"; fi
rm "$FAKE_VOLUMES/baseprog-admin_mongo-data/big.bin"
exit "$fail"
