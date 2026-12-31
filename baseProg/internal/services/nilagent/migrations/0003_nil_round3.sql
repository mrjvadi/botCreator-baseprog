-- Nil round 3 (LAW-BASEPROG-NIL-03/04/05/09): RLS policies bind
-- project AND instance with explicit WITH CHECK on every
-- instance-carrying table, live-policy export version/hash/history,
-- idempotency fingerprint + settled durable result, confirmation
-- instance binding. Additive migration; the in-memory store remains
-- the explicit local limit and real data waits for the court P0.

ALTER TABLE nil_policy
  ADD COLUMN export_hash text NOT NULL DEFAULT '',
  ADD COLUMN history jsonb NOT NULL DEFAULT '[]'::jsonb;

ALTER TABLE nil_idempotency
  ADD COLUMN fingerprint text NOT NULL DEFAULT '',
  ADD COLUMN settled boolean NOT NULL DEFAULT false;

ALTER TABLE nil_confirmations_used
  ADD COLUMN instance_id text NOT NULL DEFAULT '';

ALTER TABLE nil_manifests
  ADD COLUMN instance_id text NOT NULL DEFAULT '';

-- Records: own project+instance, plus read-only promoted shared
-- knowledge. Writes (WITH CHECK) are own project+instance only, so a
-- shared row can never be rewritten or un-shared from another scope.
DROP POLICY nil_records_project ON nil_records;
CREATE POLICY nil_records_project_instance ON nil_records
  USING ((project_id = current_setting('nil.project_id', true)
          AND instance_id = current_setting('nil.instance_id', true))
         OR (kind = 'knowledge' AND shared AND NOT quarantine))
  WITH CHECK (project_id = current_setting('nil.project_id', true)
              AND instance_id = current_setting('nil.instance_id', true));

DROP POLICY nil_settings_project ON nil_settings;
CREATE POLICY nil_settings_project_instance ON nil_settings
  USING (project_id = current_setting('nil.project_id', true)
         AND instance_id = current_setting('nil.instance_id', true))
  WITH CHECK (project_id = current_setting('nil.project_id', true)
              AND instance_id = current_setting('nil.instance_id', true));

DROP POLICY nil_audit_project ON nil_audit;
CREATE POLICY nil_audit_project_instance ON nil_audit
  USING (project_id = current_setting('nil.project_id', true)
         AND instance_id = current_setting('nil.instance_id', true))
  WITH CHECK (project_id = current_setting('nil.project_id', true)
              AND instance_id = current_setting('nil.instance_id', true));

DROP POLICY nil_providers_project ON nil_providers;
CREATE POLICY nil_providers_project_instance ON nil_providers
  USING (project_id = current_setting('nil.project_id', true)
         AND instance_id = current_setting('nil.instance_id', true))
  WITH CHECK (project_id = current_setting('nil.project_id', true)
              AND instance_id = current_setting('nil.instance_id', true));

DROP POLICY nil_crm_project ON nil_crm;
CREATE POLICY nil_crm_project_instance ON nil_crm
  USING (project_id = current_setting('nil.project_id', true)
         AND instance_id = current_setting('nil.instance_id', true))
  WITH CHECK (project_id = current_setting('nil.project_id', true)
              AND instance_id = current_setting('nil.instance_id', true));

DROP POLICY nil_jobs_project ON nil_jobs;
CREATE POLICY nil_jobs_project_instance ON nil_jobs
  USING (project_id = current_setting('nil.project_id', true)
         AND instance_id = current_setting('nil.instance_id', true))
  WITH CHECK (project_id = current_setting('nil.project_id', true)
              AND instance_id = current_setting('nil.instance_id', true));

DROP POLICY nil_idempotency_project ON nil_idempotency;
CREATE POLICY nil_idempotency_project_instance ON nil_idempotency
  USING (project_id = current_setting('nil.project_id', true)
         AND instance_id = current_setting('nil.instance_id', true))
  WITH CHECK (project_id = current_setting('nil.project_id', true)
              AND instance_id = current_setting('nil.instance_id', true));

DROP POLICY nil_telegram_bots_project ON nil_telegram_bots;
CREATE POLICY nil_telegram_bots_project_instance ON nil_telegram_bots
  USING (project_id = current_setting('nil.project_id', true)
         AND instance_id = current_setting('nil.instance_id', true))
  WITH CHECK (project_id = current_setting('nil.project_id', true)
              AND instance_id = current_setting('nil.instance_id', true));

-- Project-level tables keep project scope, now with explicit
-- WITH CHECK so writes cannot escape the caller's project either.
DROP POLICY nil_projects_self ON nil_projects;
CREATE POLICY nil_projects_self ON nil_projects
  USING (project_id = current_setting('nil.project_id', true))
  WITH CHECK (project_id = current_setting('nil.project_id', true));

DROP POLICY nil_policy_project ON nil_policy;
CREATE POLICY nil_policy_project ON nil_policy
  USING (project_id = current_setting('nil.project_id', true))
  WITH CHECK (project_id = current_setting('nil.project_id', true));

DROP POLICY nil_usage_outbox_project ON nil_usage_outbox;
CREATE POLICY nil_usage_outbox_project ON nil_usage_outbox
  USING (project_id = current_setting('nil.project_id', true))
  WITH CHECK (project_id = current_setting('nil.project_id', true));

DROP POLICY nil_manifests_project ON nil_manifests;
CREATE POLICY nil_manifests_project_instance ON nil_manifests
  USING (project_id = current_setting('nil.project_id', true)
         AND instance_id = current_setting('nil.instance_id', true))
  WITH CHECK (project_id = current_setting('nil.project_id', true)
              AND instance_id = current_setting('nil.instance_id', true));

DROP POLICY nil_usage_project ON nil_usage;
CREATE POLICY nil_usage_project ON nil_usage
  USING (project_id = current_setting('nil.project_id', true))
  WITH CHECK (project_id = current_setting('nil.project_id', true));

DROP POLICY nil_confirmations_used_project ON nil_confirmations_used;
CREATE POLICY nil_confirmations_used_project_instance ON nil_confirmations_used
  USING (project_id = current_setting('nil.project_id', true)
         AND instance_id = current_setting('nil.instance_id', true))
  WITH CHECK (project_id = current_setting('nil.project_id', true)
              AND instance_id = current_setting('nil.instance_id', true));
