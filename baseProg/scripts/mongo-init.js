// Creates the least-privilege application user (readWrite on the
// baseprog database only). Runs once on a fresh volume; an existing
// production volume needs the same user created by the owner with
// the root credential — that migration is not assumed done.
const password = process.env.MONGO_APP_PASSWORD;
if (!password) {
  throw new Error("MONGO_APP_PASSWORD is required");
}
db.getSiblingDB("baseprog").createUser({
  user: "baseprog-app",
  pwd: password,
  roles: [{ role: "readWrite", db: "baseprog" }],
});
