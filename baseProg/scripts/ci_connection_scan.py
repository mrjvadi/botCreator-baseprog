#!/usr/bin/env python3
"""CI scan (E2-P1-11, ADMIN-20 round-2 amendment): every external
http/https host named in Go source or config files (including
config/news-feeds.json) must be registered in
laws/EXTERNAL-CONNECTIONS.md with an exact host match or a
registered wildcard (*.wiktionary.org). Substring matching is
forbidden: lanchand.com is not covered by alanchand.com. A host
built by string concatenation around the scheme is unregistered
by construction and fails the scan. Registering a connection is a
law change first."""
import pathlib, re, sys

root = pathlib.Path(__file__).resolve().parents[2]
registry = (root / "laws/EXTERNAL-CONNECTIONS.md").read_text()

# Exact registered hosts: whole host tokens in the registry only.
registered = set(re.findall(
    r'(?<![a-z0-9.*-])((?:[a-z0-9-]+\.)+[a-z]{2,})(?![a-z0-9.-])',
    registry.lower()))
wildcards = set(re.findall(r'\*\.([a-z0-9.-]+\.[a-z]{2,})', registry.lower()))

hosts = {}
dynamic = []
for mod in ["baseProg", "baseprog-admin"]:
    for p in sorted((root / mod).rglob("*")):
        if p.suffix not in (".go", ".json", ".yaml", ".yml", ".toml"):
            continue
        if p.name.endswith("_test.go"):
            continue
        if "data/jokes" in str(p.relative_to(root)):
            continue  # joke corpus text, not a connection
        text = p.read_text(errors="ignore")
        for host in re.findall(r'https?://([a-z0-9.-]+\.[a-z]{2,})', text.lower()):
            hosts.setdefault(host, str(p.relative_to(root)))
        if p.suffix == ".go" and re.search(
                r'"https?://[a-z0-9.-]*"\s*\+\s*"[a-z0-9.-]*\.[a-z]{2,}|"https?://"\s*\+\s*"[a-z0-9.-]+\.[a-z]{2,}', text):
            dynamic.append(str(p.relative_to(root)))

missing = sorted(
    h for h in hosts
    if h not in registered
    and not any(h.endswith("." + w) for w in wildcards))
if missing:
    print("unregistered external hosts:",
          [(h, hosts[h]) for h in missing])
    sys.exit(1)
if dynamic:
    print("dynamically constructed external hosts (unregistered):", dynamic)
    sys.exit(1)
print(f"ci connection scan ok: {len(hosts)} hosts registered (exact match)")
