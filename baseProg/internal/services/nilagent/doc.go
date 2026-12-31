// Package nilagent is the shared Nil agent service ("nil", the
// fourteenth baseprog service) transferred locally from the owner's
// CreatorBot/nilagent under LAW-BASEPROG-NIL-01..18 and the transfer
// court verdict laws/reports/court-nil-transfer-2026-12-31.md.
//
// Boundary: the shared agent core lives here exactly once. The
// bot-platform side (nilopsd, the nilops contract, platform NATS
// roles, panel hub identity and button/text editor, the sealed panel
// token, the operations-owner list, wallet and the shared balance)
// stays in CreatorBot; this service is only a client of the two
// nilops subjects and never holds a wallet, creator, or platform key.
// No compile-time replace dependency on CreatorBot modules exists.
//
// Local-transfer state (honest): fake data, a fake model, a Telegram
// simulator, shadow metering with deduction OFF, and an empty/sample
// prompt explicitly labelled as sample. The owner's live three-section
// policy (persona.rules, persona.learning_guide, persona.review_guide)
// lives in the live database, NOT in this repo; a versioned export of
// all three sections (version + hash + history) is a precondition of
// any real cutover, and the clause the owner deleted himself is never
// restored. Real users, real data, real money, and cutover stay closed
// until the P0 conditions of the court verdict section 8 close.
//
// How to add a new capability (owner guide, also in README.md):
//   - General tool (all projects): add it to GeneralTools in tools.go
//     with name, description, parameter schema, cost class, time and
//     output caps, risk level, implementation id and code version
//     (ImplID/ImplVersion, bound into the definition hash), and a
//     per-project settings switch; law
//     and graph first, then positive + at least 3 negative scenarios,
//     then code and isolation/injection/leak tests, then a separate
//     inspector. See FakeEchoTool for a worked fake example + its test.
//   - Project-specific tool/command: first register its
//     implementation once with RegisterToolImplementation
//     (registry.go; ImplID+ImplVersion unique, a second registration
//     with a different definition or Run is rejected; Run identity
//     is the exact registered function instance including its
//     receiver/captured environment, so two method values with
//     different receivers are never one implementation and a fresh
//     method value or closure is an unregistered instance), then
//     declare it in that instance's Manifest (tools.go,
//     project+instance scoped) with the same definition hash and
//     the same registered function instance; an unregistered
//     ImplID, a mismatched hash, or a different function instance
//     never enters a manifest and a proof for one instance never
//     approves another. Schema, risk,
//     confirmation, cost, implementation id and code version, and
//     the explicit never list plus the concept allowlist (an unknown
//     sensitive name shape is rejected by default); the owner
//     approves the manifest hash
//     with a signed external confirmation proof (confirm.go), never a
//     bool. It never enters the shared core. Change/sensitive tools
//     and commands on every path (Chat confirm_token, RunCommand,
//     Telegram) need that one-time outside proof plus their scope.
//   - New management command: only via the closed CommandCatalog in
//     commands.go with a risk level and code-built result text; the
//     never list can never enter the catalog.
//   - New project: add it to the registry config
//     (BASEPROG_NIL_PROJECTS_FILE, ParseProjectConfigs in registry.go)
//     with project_id, owner, plan, explicit scopes, and explicit
//     instances (project/instance ids never contain "--", scopes and
//     instances are duplicate-free, admin scope is never a consumer
//     scope); provision each instance's own credential bundle
//     (busacl -projects, identity "<project>--<instance>") so busid
//     registers its identity, scope-limited nil contract edges, and
//     server ACL; then its manifest, contract + negative tests in the
//     simulator with fake data, shadow quota, and staged rollout.
//     Admin targets a project+instance only via the signed
//     nil.admin:<project> scope plus the signed instance claim, and
//     an empty or unregistered instance never reaches any internal
//     service path: only an instance registered in that same
//     project's own registry (config instances or
//     RegisterProjectInstance) is a valid identity. Confirmation
//     proofs bind project+instance+actor+tool/command+args and the
//     full manifest hash (ToolConfirmArgs / CommandConfirmArgs in
//     confirm.go are the exact strings the outside confirmer mints).
//   - Seal key and confirmation verifier come only from env/secret
//     (BASEPROG_NIL_SEAL_KEY, BASEPROG_NIL_CONFIRM_PUBKEY); production
//     startup fails without them and no default exists in source.
//     The in-memory store is the explicit local limit; the migration
//     schema (all tables, forced RLS) is the production contract.
package nilagent
