#!/usr/bin/env bash
set -euo pipefail

# bus-provision.sh — create bus identities, TLS material, and the
# NATS server config under ./bus-secrets (gitignored, never synced
# by deploy). LAW-BASEPROG-INTERNAL-12.
#
# Usage: bash scripts/bus-provision.sh [output-dir]
# Existing seeds/certificates are never overwritten: rotation is
# deleting one bundle seed, re-running, regenerating the server
# config, and reloading the bus — one identity at a time.
# Identities are split into bundles: identities/app (platform,
# traffic, 14 services incl. nil and stt), identities/admin-panel (only panel seed),
# and identities/creatorbot (only consumer seed), each with
# registry.json + ca.pem. Mount/copy only the one bundle a process
# owns; never mount the identities root or another bundle.

OUT="${1:-bus-secrets}"
cd "$(dirname "${BASH_SOURCE[0]}")/.."
mkdir -p "$OUT/identities/app" "$OUT/identities/admin-panel" "$OUT/identities/creatorbot" "$OUT/tls"
chmod 700 "$OUT" "$OUT/identities" "$OUT/identities/app" "$OUT/identities/admin-panel" "$OUT/identities/creatorbot" "$OUT/tls"

if [ -n "${BUSACL_BIN:-}" ]; then
  "$BUSACL_BIN" keygen -dir "$OUT/identities"
else
  go run ./cmd/busacl keygen -dir "$OUT/identities"
fi

# Local CA + server certificate (SAN: nats, localhost, 127.0.0.1).
# On the production server the owner issues the server certificate
# for the real bus hostname from the same CA process; the CA cert
# (ca.pem) is what every client pins.
if [ ! -f "$OUT/tls/ca.pem" ]; then
  openssl req -x509 -newkey rsa:3072 -sha256 -days 825 -nodes \
    -keyout "$OUT/tls/ca-key.pem" -out "$OUT/tls/ca.pem" \
    -subj "/CN=baseprog-bus-ca" >/dev/null 2>&1
  openssl req -newkey rsa:3072 -nodes \
    -keyout "$OUT/tls/server-key.pem" -out "$OUT/tls/server.csr" \
    -subj "/CN=nats" >/dev/null 2>&1
  printf 'subjectAltName=DNS:nats,DNS:localhost,IP:127.0.0.1\n' > "$OUT/tls/server-ext.cnf"
  openssl x509 -req -in "$OUT/tls/server.csr" -CA "$OUT/tls/ca.pem" \
    -CAkey "$OUT/tls/ca-key.pem" -CAcreateserial -days 825 -sha256 \
    -extfile "$OUT/tls/server-ext.cnf" -out "$OUT/tls/server.pem" >/dev/null 2>&1
  rm -f "$OUT/tls/server.csr" "$OUT/tls/server-ext.cnf" "$OUT/tls/ca.srl"
  chmod 600 "$OUT/tls/ca-key.pem" "$OUT/tls/server-key.pem"
fi
for bundle in app admin-panel creatorbot; do
  cp "$OUT/tls/ca.pem" "$OUT/identities/$bundle/ca.pem"
done

# Server config: TLS listener + generated per-identity ACL.
{
  cat <<'CONF'
listen: 0.0.0.0:4222
jetstream { store_dir: /data
  max_file_store: 256MB
  max_memory_store: 64MB }
tls {
  cert_file: /etc/nats/tls/server.pem
  key_file: /etc/nats/tls/server-key.pem
  ca_file: /etc/nats/tls/ca.pem
}
CONF
  if [ -n "${BUSACL_BIN:-}" ]; then
    "$BUSACL_BIN" config -registry "$OUT/identities/app/registry.json"
  else
    go run ./cmd/busacl config -registry "$OUT/identities/app/registry.json"
  fi
} > "$OUT/nats.conf"
chmod 600 "$OUT/nats.conf"
echo "bus identities, TLS, and nats.conf written under $OUT (secrets never printed)"
