// Creates least-privilege Mongo users (LAW-BASEPROG-INTERNAL-11,
// A2-P1-19): runtime app (readWrite on baseprog only), migration
// (dbAdmin+readWrite for index/migration work, never used by the
// running app), and readonly (read only, for inspection/backup
// verification). Each has its own required password and the three
// must differ. Runs once on a fresh volume; an existing production
// volume needs the same users created by the owner with the root
// credential — that migration is not assumed done.
const users = [
  { user: "baseprog-app", pwd: process.env.MONGO_APP_PASSWORD,
    roles: [{ role: "readWrite", db: "baseprog" }] },
  { user: "baseprog-migrate", pwd: process.env.MONGO_MIGRATE_PASSWORD,
    roles: [{ role: "dbAdmin", db: "baseprog" }, { role: "readWrite", db: "baseprog" }] },
  { user: "baseprog-readonly", pwd: process.env.MONGO_READONLY_PASSWORD,
    roles: [{ role: "read", db: "baseprog" }] },
];
const seen = new Set();
for (const u of users) {
  if (!u.pwd) throw new Error("password required for " + u.user);
  if (seen.has(u.pwd)) throw new Error("mongo role passwords must be distinct");
  seen.add(u.pwd);
}
const dbp = db.getSiblingDB("baseprog");
for (const u of users) dbp.createUser(u);
