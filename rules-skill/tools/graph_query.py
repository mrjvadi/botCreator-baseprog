#!/usr/bin/env python3
"""Query the project graph by Persian or English words.

Usage: python3 tools/graph_query.py --project <laws-dir> "پرس‌وجو"
       python3 tools/graph_query.py --project <laws-dir> "english query"
Stdlib only, local only, no network. Prints matching nodes, best first.
Exit code 1 when nothing matches.
"""
import argparse, json, re, sys
from pathlib import Path

def norm(s):
    return re.sub(r"\s+", " ", s.lower().replace("‌", " ").replace("-", " ")).strip()


def score(node, query, terms):
    hay_title = norm(node.get("title_fa", "") + " " + node.get("title_en", "") +
                     " " + node.get("title", "") + " " + node["id"])
    hay_kw = norm(node.get("keywords", ""))
    s = 0
    if query and query in hay_title:
        s += 100
    if query and query in hay_kw:
        s += 80
    for t in terms:
        if t in hay_title:
            s += 10
        if t in hay_kw:
            s += 6
    return s

def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--project", default="templates/project-laws")
    ap.add_argument("query")
    args = ap.parse_args()
    graph = json.loads((Path(args.project) / "GRAPH.json").read_text(encoding="utf-8"))
    query = norm(args.query)
    terms = [t for t in query.split() if len(t) > 1]
    ranked = sorted(((score(n, query, terms), n) for n in graph["nodes"]
                     if n.get("status") != "superseded"),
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
