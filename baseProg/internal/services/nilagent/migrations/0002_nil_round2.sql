-- Nil round 2 (LAW-BASEPROG-NIL-04/06/07/09/11): complete schema for
-- audit, provider, manifest, CRM, queue, idempotency, usage totals,
-- telegram bots, and shared-promotion consent, with forced RLS on
-- every project table. The in-memory store is the explicit local
-- limit of the transfer; real data waits for the production store
-- wiring and the court P0 conditions. Additive migration.

CREATE TABLE nil_audit (
  seq         bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  project_id  text NOT NULL REFERENCES nil_projects(project_id),
  instance_id text NOT NULL DEFAULT '',
  actor       text NOT NULL,
  action      text NOT NULL,
  target      text NOT NULL DEFAULT '',
  result      text NOT NULL CHECK (result IN ('started','ok','rejected','failed')),
  reason      text NOT NULL DEFAULT '',
  cost_tokens bigint NOT NULL DEFAULT 0 CHECK (cost_tokens >= 0),
  traffic     bigint NOT NULL DEFAULT 0 CHECK (traffic >= 0),
  origin      text NOT NULL,
  created_at  timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE nil_providers (
  project_id  text NOT NULL REFERENCES nil_projects(project_id),
  instance_id text NOT NULL DEFAULT '',
  name        text NOT NULL,
  kind        text NOT NULL,
  base_url    text NOT NULL DEFAULT '',
  model       text NOT NULL DEFAULT '',
  sealed_key  bytea,
  -- has_key is derived from the real sealed record only.
  has_key     boolean GENERATED ALWAYS AS (sealed_key IS NOT NULL) STORED,
  PRIMARY KEY (project_id, instance_id, name)
);

CREATE TABLE nil_manifests (
  project_id text NOT NULL REFERENCES nil_projects(project_id),
  version    bigint NOT NULL DEFAULT 0,
  hash       text NOT NULL,
  approved   boolean NOT NULL DEFAULT false,
  manifest   jsonb NOT NULL DEFAULT '{}'::jsonb,
  PRIMARY KEY (project_id, version)
);

CREATE TABLE nil_crm (
  project_id  text NOT NULL REFERENCES nil_projects(project_id),
  instance_id text NOT NULL DEFAULT '',
  customer_id text NOT NULL,
  kind        text NOT NULL,
  body        text NOT NULL DEFAULT '',
  created_at  timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX nil_crm_scope ON nil_crm (project_id, instance_id, customer_id);

CREATE TABLE nil_jobs (
  project_id  text NOT NULL REFERENCES nil_projects(project_id),
  instance_id text NOT NULL DEFAULT '',
  job_id      text NOT NULL,
  kind        text NOT NULL,
  payload     text NOT NULL DEFAULT '',
  status      text NOT NULL DEFAULT 'queued' CHECK (status IN ('queued','done','failed')),
  created_at  timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (project_id, instance_id, job_id)
);

CREATE TABLE nil_idempotency (
  project_id  text NOT NULL REFERENCES nil_projects(project_id),
  instance_id text NOT NULL DEFAULT '',
  idem_key    text NOT NULL,
  reply       jsonb NOT NULL,
  created_at  timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (project_id, instance_id, idem_key)
);

CREATE TABLE nil_usage (
  project_id     text PRIMARY KEY REFERENCES nil_projects(project_id),
  tokens_used    bigint NOT NULL DEFAULT 0 CHECK (tokens_used >= 0),
  cost_micro_usd bigint NOT NULL DEFAULT 0 CHECK (cost_micro_usd >= 0),
  traffic_bytes  bigint NOT NULL DEFAULT 0 CHECK (traffic_bytes >= 0),
  traffic_by_leg jsonb NOT NULL DEFAULT '{}'::jsonb
);

CREATE TABLE nil_telegram_bots (
  project_id  text NOT NULL REFERENCES nil_projects(project_id),
  instance_id text NOT NULL DEFAULT '',
  token_hash  text NOT NULL UNIQUE, -- one token, exactly one project
  PRIMARY KEY (project_id, instance_id)
);

CREATE TABLE nil_confirmations_used (
  nonce      text PRIMARY KEY,
  project_id text NOT NULL REFERENCES nil_projects(project_id),
  expires_at timestamptz NOT NULL
);

ALTER TABLE nil_usage_outbox
  ADD CONSTRAINT nil_usage_outbox_nonnegative
  CHECK (tokens >= 0 AND cost_micro_usd >= 0 AND traffic_bytes >= 0);

-- Forced RLS on every project table (records/settings already in 0001).
ALTER TABLE nil_projects ENABLE ROW LEVEL SECURITY;
ALTER TABLE nil_projects FORCE ROW LEVEL SECURITY;
CREATE POLICY nil_projects_self ON nil_projects
  USING (project_id = current_setting('nil.project_id', true));

ALTER TABLE nil_policy ENABLE ROW LEVEL SECURITY;
ALTER TABLE nil_policy FORCE ROW LEVEL SECURITY;
CREATE POLICY nil_policy_project ON nil_policy
  USING (project_id = current_setting('nil.project_id', true));

ALTER TABLE nil_usage_outbox ENABLE ROW LEVEL SECURITY;
ALTER TABLE nil_usage_outbox FORCE ROW LEVEL SECURITY;
CREATE POLICY nil_usage_outbox_project ON nil_usage_outbox
  USING (project_id = current_setting('nil.project_id', true));

ALTER TABLE nil_audit ENABLE ROW LEVEL SECURITY;
ALTER TABLE nil_audit FORCE ROW LEVEL SECURITY;
CREATE POLICY nil_audit_project ON nil_audit
  USING (project_id = current_setting('nil.project_id', true));

ALTER TABLE nil_providers ENABLE ROW LEVEL SECURITY;
ALTER TABLE nil_providers FORCE ROW LEVEL SECURITY;
CREATE POLICY nil_providers_project ON nil_providers
  USING (project_id = current_setting('nil.project_id', true));

ALTER TABLE nil_manifests ENABLE ROW LEVEL SECURITY;
ALTER TABLE nil_manifests FORCE ROW LEVEL SECURITY;
CREATE POLICY nil_manifests_project ON nil_manifests
  USING (project_id = current_setting('nil.project_id', true));

ALTER TABLE nil_crm ENABLE ROW LEVEL SECURITY;
ALTER TABLE nil_crm FORCE ROW LEVEL SECURITY;
CREATE POLICY nil_crm_project ON nil_crm
  USING (project_id = current_setting('nil.project_id', true));

ALTER TABLE nil_jobs ENABLE ROW LEVEL SECURITY;
ALTER TABLE nil_jobs FORCE ROW LEVEL SECURITY;
CREATE POLICY nil_jobs_project ON nil_jobs
  USING (project_id = current_setting('nil.project_id', true));

ALTER TABLE nil_idempotency ENABLE ROW LEVEL SECURITY;
ALTER TABLE nil_idempotency FORCE ROW LEVEL SECURITY;
CREATE POLICY nil_idempotency_project ON nil_idempotency
  USING (project_id = current_setting('nil.project_id', true));

ALTER TABLE nil_usage ENABLE ROW LEVEL SECURITY;
ALTER TABLE nil_usage FORCE ROW LEVEL SECURITY;
CREATE POLICY nil_usage_project ON nil_usage
  USING (project_id = current_setting('nil.project_id', true));

ALTER TABLE nil_telegram_bots ENABLE ROW LEVEL SECURITY;
ALTER TABLE nil_telegram_bots FORCE ROW LEVEL SECURITY;
CREATE POLICY nil_telegram_bots_project ON nil_telegram_bots
  USING (project_id = current_setting('nil.project_id', true));

ALTER TABLE nil_confirmations_used ENABLE ROW LEVEL SECURITY;
ALTER TABLE nil_confirmations_used FORCE ROW LEVEL SECURITY;
CREATE POLICY nil_confirmations_used_project ON nil_confirmations_used
  USING (project_id = current_setting('nil.project_id', true));
