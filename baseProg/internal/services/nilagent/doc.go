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
//     output caps, risk level, and a per-project settings switch; law
//     and graph first, then positive + at least 3 negative scenarios,
//     then code and isolation/injection/leak tests, then a separate
//     inspector. See FakeEchoTool for a worked fake example + its test.
//   - Project-specific tool/command: declare it in that project's
//     Manifest (tools.go) with schema, risk, confirmation, cost, and
//     the explicit never list; the owner approves the manifest hash.
//     It never enters the shared core.
//   - New management command: only via the closed CommandCatalog in
//     commands.go with a risk level and code-built result text; the
//     never list can never enter the catalog.
//   - New project: RegisterProject in registry.go (project_id, owner,
//     scopes, plan, quota), its own credential and bus ACL edges, its
//     manifest, contract + negative tests in the simulator with fake
//     data, shadow quota, then staged rollout (read-only owner-only,
//     then confirmed changes, then other actors).
package nilagent
