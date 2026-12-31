-- Nil shared agent service (LAW-BASEPROG-NIL-04): every domain row
-- carries project_id (+ instance_id where needed), composite PK/FK,
-- forced RLS with an app role without BYPASSRLS, runtime role separate
-- from migration role. Two databases stay separate: agent DB and the
-- sensitive-ops DB (confirmations + append-only audit) which the chat
-- process cannot log into. Additive migration; local transfer only,
-- real data waits for the P0 conditions of the transfer court.
-- Owner policy: persona.rules / persona.learning_guide /
-- persona.review_guide live in the live DB, not in this repo; the
-- versioned live export is a precondition of real cutover and the
-- clause the owner deleted is never restored.

CREATE TABLE nil_projects (
  project_id text PRIMARY KEY,
  owner      text NOT NULL,
  plan       text NOT NULL,
  suspended  boolean NOT NULL DEFAULT false,
  created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE nil_records (
  project_id  text NOT NULL REFERENCES nil_projects(project_id),
  instance_id text NOT NULL DEFAULT '',
  kind        text NOT NULL, -- memory|knowledge|learned|profile|person|group|request|reminder
  id          text NOT NULL,
  owner_ref   text NOT NULL DEFAULT '', -- channel-neutral person/conversation id
  body        text NOT NULL DEFAULT '',
  shared      boolean NOT NULL DEFAULT false,
  quarantine  boolean NOT NULL DEFAULT false, -- legacy unclassified knowledge
  created_at  timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (project_id, instance_id, kind, id)
);

CREATE TABLE nil_settings (
  project_id  text NOT NULL REFERENCES nil_projects(project_id),
  instance_id text NOT NULL DEFAULT '',
  settings    jsonb NOT NULL DEFAULT '{}'::jsonb,
  version     bigint NOT NULL DEFAULT 0,
  PRIMARY KEY (project_id, instance_id)
);

CREATE TABLE nil_policy (
  project_id     text PRIMARY KEY REFERENCES nil_projects(project_id),
  rules          text NOT NULL DEFAULT '',
  learning_guide text NOT NULL DEFAULT '',
  review_guide   text NOT NULL DEFAULT '',
  version        bigint NOT NULL DEFAULT 0,
  sample         boolean NOT NULL DEFAULT true
);

CREATE TABLE nil_usage_outbox (
  report_id      text PRIMARY KEY, -- dedup key at the wallet receiver
  source         text NOT NULL DEFAULT 'baseprog',
  project_id     text NOT NULL REFERENCES nil_projects(project_id),
  tokens         bigint NOT NULL DEFAULT 0,
  cost_micro_usd bigint NOT NULL DEFAULT 0,
  traffic_bytes  bigint NOT NULL DEFAULT 0,
  shadow         boolean NOT NULL DEFAULT true, -- deduction OFF until proven
  created_at     timestamptz NOT NULL DEFAULT now()
);

ALTER TABLE nil_records ENABLE ROW LEVEL SECURITY;
ALTER TABLE nil_records FORCE ROW LEVEL SECURITY;
CREATE POLICY nil_records_project ON nil_records
  USING (project_id = current_setting('nil.project_id', true)
         OR (kind = 'knowledge' AND shared AND NOT quarantine));

ALTER TABLE nil_settings ENABLE ROW LEVEL SECURITY;
ALTER TABLE nil_settings FORCE ROW LEVEL SECURITY;
CREATE POLICY nil_settings_project ON nil_settings
  USING (project_id = current_setting('nil.project_id', true));
