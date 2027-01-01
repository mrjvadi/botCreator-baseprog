#!/usr/bin/env python3
"""CI scan (E2-P1-11): every external https host named in Go source
must be registered in laws/EXTERNAL-CONNECTIONS.md. An unregistered
connection fails CI; registering it is a law change first."""
import pathlib, re, sys
root = pathlib.Path(__file__).resolve().parents[2]
registry = (root / "laws/EXTERNAL-CONNECTIONS.md").read_text()
hosts = set()
for mod in ["baseProg", "baseprog-admin"]:
    for p in (root / mod).rglob("*.go"):
        if p.name.endswith("_test.go"):
            continue
        for host in re.findall(r'https://([a-z0-9.-]+\.[a-z]{2,})', p.read_text(errors="ignore")):
            hosts.add(host.lower())
missing = sorted(h for h in hosts if h not in registry and not any(
    h.endswith("." + reg) for reg in re.findall(r'\*\.\.?([a-z0-9.-]+\.[a-z]{2,})', registry)))
# wildcard registry entries like *.wiktionary.org cover subdomains
if missing:
    print("unregistered external hosts:", missing)
    sys.exit(1)
print(f"ci connection scan ok: {len(hosts)} hosts registered")
