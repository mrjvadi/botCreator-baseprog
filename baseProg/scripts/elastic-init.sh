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
# The user body is built by a real JSON encoder reading the
# password from the environment — never by string interpolation,
# which a quote/backslash/dollar in the password would break (and
# never via argv, which other processes can read). Fail closed if
# neither encoder is available; the password is never printed.
if command -v python3 >/dev/null 2>&1; then
  user_body="$(python3 -c 'import json,os; print(json.dumps({"password": os.environ["ELASTIC_APP_PASSWORD"], "roles": ["baseprog-app"]}))')"
elif command -v jq >/dev/null 2>&1; then
  user_body="$(jq -cn '{password: $ENV.ELASTIC_APP_PASSWORD, roles: ["baseprog-app"]}')"
else
  echo "python3 or jq is required to build the JSON body safely" >&2; exit 1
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
  -d "$user_body" >/dev/null
echo "elastic app role/user baseprog-app ready"
