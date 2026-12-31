#!/usr/bin/env python3
"""Query the project graph by Persian or English words.

Usage: python3 tools/graph_query.py --project <laws-dir> "پرس‌وجو"
       python3 tools/graph_query.py --project <laws-dir> "english query"
Stdlib only, local only, no network. Prints matching nodes, best first.
Exit code 1 when nothing matches.
"""
import argparse, json, sys
from pathlib import Path

def score(node, terms):
    hay_id = node["id"].lower()
    hay_title = node.get("title", "").lower()
    hay_kw = node.get("keywords", "").lower()
    s = 0
    for t in terms:
        if t in hay_title:
            s += 3
        if t in hay_kw:
            s += 2
        if t in hay_id:
            s += 1
    return s

def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--project", default="templates/project-laws")
    ap.add_argument("query")
    args = ap.parse_args()
    graph = json.loads((Path(args.project) / "GRAPH.json").read_text(encoding="utf-8"))
    terms = [t.lower() for t in args.query.split() if t.strip()]
    ranked = sorted(((score(n, terms), n) for n in graph["nodes"]),
                    key=lambda x: (-x[0], x[1]["id"]))
    hits = [(s, n) for s, n in ranked if s > 0]
    if not hits:
        print("no match")
        return 1
    for s, n in hits[:10]:
        print(f"{s}\t{n['id']}\t{n['kind']}\t{n['title']}")
    return 0

if __name__ == "__main__":
    sys.exit(main())
