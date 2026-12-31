#!/usr/bin/env bash
set -euo pipefail
# Creates the least-privilege Elasticsearch app role/user
# (LAW-BASEPROG-INTERNAL-11, A2-P1-19). The elastic superuser
# (ELASTIC_PASSWORD) is bootstrap-only and must never be the app
# credential; the app connects as baseprog-app with
# ELASTIC_APP_PASSWORD. Run once by the owner against the real
# cluster; creating it on the production server is an explicit
# owner operation and is not assumed done.
: "${ELASTIC_URL:?ELASTIC_URL is required}"
: "${ELASTIC_PASSWORD:?ELASTIC_PASSWORD (bootstrap superuser) is required}"
: "${ELASTIC_APP_PASSWORD:?ELASTIC_APP_PASSWORD is required}"
if [ "$ELASTIC_PASSWORD" = "$ELASTIC_APP_PASSWORD" ]; then
  echo "ELASTIC_APP_PASSWORD must differ from ELASTIC_PASSWORD" >&2; exit 1
fi
curl -fsS -u "elastic:${ELASTIC_PASSWORD}" -X PUT "${ELASTIC_URL}/_security/role/baseprog-app" \
  -H 'Content-Type: application/json' -d '{
  "cluster": ["monitor"],
  "indices": [{
    "names": ["jokes*", "baseprog-*"],
    "privileges": ["read", "write", "create_index", "view_index_metadata", "manage"]
  }]
}' >/dev/null
curl -fsS -u "elastic:${ELASTIC_PASSWORD}" -X PUT "${ELASTIC_URL}/_security/user/baseprog-app" \
  -H 'Content-Type: application/json' \
  -d "{\"password\":\"${ELASTIC_APP_PASSWORD}\",\"roles\":[\"baseprog-app\"]}" >/dev/null
echo "elastic app role/user baseprog-app ready"
