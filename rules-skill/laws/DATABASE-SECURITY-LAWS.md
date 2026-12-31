# General SQL and database security laws

These laws cover every project and every database: relational, document, cache, queue and data file. Project-specific laws live in that project's repository and never conflict with these laws; a conflict is corrected through the court. Executable skill: `skills/pack-database-security/`. Law text and explanation are in English; reports are in the user's language (LAW-GEN-15). Keywords stay in Persian and English.

## LAW-DBSEC-01 — بررسی امنیتی دیتابیس قبل از تحویل — Database security review before delivery
- Keywords: بررسی امنیتی دیتابیس، بررسی امنیتی SQL | database security review, SQL security review
- Scope: Every SQL, schema, migration and query change and every relational, document, cache, queue and data-file database.
- Rule (EN): Every SQL, schema, migration and query change and every database is security-reviewed before delivery by a security specialist and a database specialist separate from the author; an open P0 stops delivery.
- Explanation: It works, without security review and negative tests, means it is not done.
- Exception: None.
- Test: Separate review report with reviewer roles, change scope, negative tests and each result.

## LAW-DBSEC-02 — تزریق SQL و جدایی مستاجر — SQL injection tenant isolation
- Keywords: تزریق SQL و جدایی مستاجر، query پارامتری | SQL injection tenant isolation, parameterized query
- Scope: Every query and all multi-tenant data.
- Rule (EN): SQL and NoSQL injection is closed with parameterized queries; tenant identity comes from the credential, never user input; tenant isolation is enforced with mandatory RLS or a proven equivalent and a two-tenant test.
- Explanation: Identifiers, sorting and column names come from an allowlist, never free input.
- Exception: None.
- Test: Injection tests and two-tenant read, write and delete cross-access and forged tenant id tests.

## LAW-DBSEC-03 — کمترین دسترسی و جدا بودن نقش‌ها — Least privilege and separate roles
- Keywords: کمترین دسترسی دیتابیس، نقش runtime، بدون superuser | least privilege database, runtime role, no superuser
- Scope: Every database and connecting service.
- Rule (EN): The runtime role has no superuser, no BYPASSRLS and least privilege; owner and migration roles are separate from runtime; each service reaches only its own data.
- Explanation: Owner and migration credentials never exist in the runtime environment, and direct access to another service database is closed unless the court explicitly contracts it.
- Exception: Only explicit in the project law with reason, court approver, compensating control, maximum duration and review date; after the review date the exception expires and the law applies in full until re-approved.
- Test: Check real roles and access of every service and attempt access outside its scope.

## LAW-DBSEC-04 — secret و رمزنگاری و ماسک داده — Secrets, encryption and data masking
- Keywords: secret دیتابیس، رمزنگاری داده، ماسک داده حساس | database secret, data encryption, sensitive data masking
- Scope: Every database, log and backup.
- Rule (EN): Secrets and DSNs stay out of code, logs and reports; data is encrypted in transit and at rest; sensitive data is masked and audit logs carry no sensitive data.
- Explanation: Audit logs record actor, time and result of sensitive actions without sensitive data or secrets.
- Exception: None.
- Test: Scan code, logs and reports for secrets, DSNs and unmasked sensitive data; check encryption in transit and at rest.

## LAW-DBSEC-05 — درستی داده، پول و سهمیه — Data integrity, money and quota
- Keywords: تراکنش پول سهمیه، idempotency دیتابیس، constraint یکتایی | money quota transaction, database idempotency, unique constraint
- Scope: Money, quota, counters and data where double counting or loss causes damage.
- Rule (EN): Constraints and uniqueness live in the database; money and quota use transactions and idempotency so retries, replay and concurrency never apply twice.
- Explanation: Invalid states are closed by constraints and manual sensitive-data fixes are audited.
- Exception: None.
- Test: Concurrent execution, retry and replay of the same request produce exactly one effect and no invalid state.

## LAW-DBSEC-06 — migration و backup و عملکرد امن — Safe migration, backup and performance
- Keywords: migration افزایشی، rollback backup دیتابیس، query سنگین | additive migration, database rollback backup, heavy query
- Scope: Every schema change and expensive query.
- Rule (EN): Migrations are additive with rollback; backup restore is proven, not only taken; heavy queries are bounded by index, timeout, pool and result limits; data deletion and retention follow a clear enforceable rule.
- Explanation: An unbounded query on a large table is forbidden.
- Exception: Only explicit in the project law with reason, court approver, compensating control, maximum duration and review date; after the review date the exception expires and the law applies in full until re-approved.
- Test: Migration and rollback on a test copy, proven restore, heavy query with timeout and result cap, deletion and retention executed by rule.
