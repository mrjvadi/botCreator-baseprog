#!/usr/bin/env python3
"""Graph builder + fa/en search + pack check.

Usage:
  python3 rules-skill/tools/graph_build.py --project laws --skills rules-skill/skills
  python3 rules-skill/tools/graph_build.py --project laws --search "panel label truncation"
  python3 rules-skill/tools/graph_build.py --check
Stdlib only, local only, no network. Builds GRAPH.json + GRAPH.md in the
project folder from pack general laws (rules-skill/laws/), the project
registry (laws/LAWS*.md), the usage contract (laws/USAGE.md, with one node
per contract version) and skills. Law nodes carry fa/en titles and keywords
from their heading and the keywords line. A law node is a law defined by a
heading (## in pack laws, ### in the project registry); law ids merely
referenced in prose are not law nodes.
"""
import argparse, json, re, sys
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
LAW_HEADING = re.compile(r"^#{2,3}\s+(LAW-[A-Z0-9]+(?:-[A-Z0-9]+)*-\d{2})\s*[—-]\s*(.+?)\s*$", re.M)
LAW_ID = re.compile(r"LAW-[A-Z0-9]+(?:-[A-Z0-9]+)*-\d{2}")
KEYWORDS = re.compile(r"^-\s+(?:Keywords|کلیدواژه):\s*(.+)$", re.M)


def rel(path):
    path = Path(path)
    if path.is_relative_to(ROOT):
        return str(path.relative_to(ROOT))
    return path.name


def parse_laws(path):
    raw = Path(path).read_text(encoding="utf-8")
    # Headings inside code fences are examples, never laws.
    text = re.sub(r"```.*?```", "", raw, flags=re.S)
    out = []
    heads = list(LAW_HEADING.finditer(text))
    for i, m in enumerate(heads):
        body = text[m.end(): heads[i + 1].start() if i + 1 < len(heads) else len(text)]
        title = m.group(2).strip()
        fa, sep, en = title.partition(" — ")
        # Only a mostly-ASCII tail is an English title; a Persian title
        # that itself contains an em dash stays whole.
        if not (sep and en and sum(c.isascii() for c in en) > 0.8 * len(en)):
            fa, en = title, ""
        kw = KEYWORDS.search(body)
        st = re.search(r"^-\s+(?:Status|وضعیت):\s*(\w+)", body, re.M)
        out.append({"id": m.group(1), "kind": "law", "title": title,
                    "title_fa": fa.strip(), "title_en": en.strip(),
                    "keywords": kw.group(1).strip() if kw else "",
                    "status": st.group(1).lower() if st else "approved",
                    "source": rel(path)})
    return out


def build(project, skills_dir):
    nodes, edges, seen = [], [], {}
    def add(node):
        if node["id"] in seen and node["kind"] == "law":
            raise SystemExit(f"duplicate law id in graph: {node['id']}")
        if node["id"] not in seen:
            seen[node["id"]] = node
            nodes.append(node)
        return seen[node["id"]]
    add({"id": "registry", "kind": "registry", "title": str(project),
         "title_fa": "رجیستری قوانین", "title_en": "law registry",
         "keywords": "رجیستری قوانین | laws registry", "source": rel(project)})
    law_files = sorted((ROOT / "laws").glob("*.md")) + sorted(Path(project).glob("LAWS*.md"))
    for md in law_files:
        for law in parse_laws(md):
            add(law)
            edges.append({"from": law["id"], "to": "registry", "kind": "registered_in"})
            if law["id"].startswith("LAW-PANELGEN-"):
                edges.append({"from": law["id"], "to": "pack-panel-uiux", "kind": "executed_by"})
            if law["id"].startswith("LAW-FILEPKG-"):
                edges.append({"from": law["id"], "to": "pack-rules", "kind": "executed_by"})
            if law["id"].startswith("LAW-DBSEC-"):
                edges.append({"from": law["id"], "to": "pack-database-security", "kind": "executed_by"})
            if law["id"].startswith(("LAW-SEC-", "LAW-EXTCONN-")):
                edges.append({"from": law["id"], "to": "pack-specialists", "kind": "executed_by"})
    usage = Path(project) / "USAGE.md"
    if usage.exists():
        utext = usage.read_text(encoding="utf-8")
        title_m = re.search(r"^#\s+(.+?)\s*$", utext, re.M)
        kw_m = KEYWORDS.search(utext)
        add({"id": "usage-contract", "kind": "doc",
             "title": title_m.group(1).strip() if title_m else "USAGE.md",
             "title_fa": title_m.group(1).strip() if title_m else "",
             "title_en": "usage contract",
             "keywords": kw_m.group(1).strip() if kw_m else "",
             "source": rel(usage)})
        edges.append({"from": "usage-contract", "to": "registry", "kind": "registered_in"})
        for law_id in sorted(set(LAW_ID.findall(utext))):
            if law_id in seen:
                edges.append({"from": "usage-contract", "to": law_id, "kind": "governed_by"})
        # Per-version law sections: "## نسخه N" headings in USAGE.md become
        # version nodes with edges to that version's laws and the previous
        # version, so history stays queryable and is never rewritten.
        vheads = list(re.finditer(r"^##\s+نسخه\s+(\d+)\b.*$", utext, re.M))
        prev = None
        for i, vm in enumerate(vheads):
            vend = vheads[i + 1].start() if i + 1 < len(vheads) else len(utext)
            vbody = utext[vm.end():vend]
            vid = f"version-{vm.group(1)}"
            vkw = KEYWORDS.search(vbody)
            add({"id": vid, "kind": "version",
                 "title": f"قوانین نسخه {vm.group(1)}",
                 "title_fa": f"قوانین نسخه {vm.group(1)}",
                 "title_en": f"version {vm.group(1)} laws",
                 "keywords": vkw.group(1).strip() if vkw else
                             f"قوانین نسخه {vm.group(1)} | version {vm.group(1)} laws",
                 "source": rel(usage)})
            edges.append({"from": vid, "to": "usage-contract", "kind": "documented_in"})
            for law_id in sorted(set(LAW_ID.findall(vbody))):
                if law_id in seen:
                    edges.append({"from": vid, "to": law_id, "kind": "includes_law"})
            if prev:
                edges.append({"from": vid, "to": prev, "kind": "supersedes"})
            prev = vid
    skills = Path(skills_dir)
    if skills.exists():
        for skill in sorted(skills.glob("*/SKILL.md")):
            name = skill.parent.name
            node = add({"id": name, "kind": "skill", "title": name,
                        "title_fa": name, "title_en": name, "keywords": "",
                        "source": rel(skill)})
            edges.append({"from": node["id"], "to": "registry", "kind": "reads"})
    edges = [{"from": a, "to": b, "kind": c}
             for a, b, c in sorted({(e["from"], e["to"], e["kind"]) for e in edges})]
    counts = {"nodes": len(nodes), "edges": len(edges),
              "laws": sum(1 for n in nodes if n["kind"] == "law"),
              "skills": sum(1 for n in nodes if n["kind"] == "skill")}
    return {"nodes": nodes, "edges": edges, "counts": counts}


def norm(s):
    return re.sub(r"\s+", " ", s.lower().replace("‌", " ").replace("-", " ")).strip()


def search(graph, query, limit=5):
    q = norm(query)
    tokens = [t for t in q.split() if len(t) > 1]
    scored = []
    for n in graph["nodes"]:
        if n.get("status") == "superseded":
            continue
        hay_title = norm(n.get("title_fa", "") + " " + n.get("title_en", "") +
                         " " + n.get("title", "") + " " + n["id"])
        hay_kw = norm(n.get("keywords", ""))
        score = 0
        if q and q in hay_title:
            score += 100
        if q and q in hay_kw:
            score += 80
        for t in tokens:
            if t in hay_title:
                score += 10
            if t in hay_kw:
                score += 6
        if score:
            scored.append((score, n["id"], n))
    scored.sort(key=lambda x: (-x[0], x[1]))
    return [(s, n) for s, _, n in scored[:limit]]


def check():
    errors = []
    ids = {}
    for md in sorted((ROOT / "laws").glob("*.md")):
        for law in parse_laws(md):
            if law["id"] in ids:
                errors.append(f"duplicate law id {law['id']}")
            ids[law["id"]] = str(md)
            if not law["keywords"]:
                errors.append(f"law without keywords: {law['id']}")
    for md in sorted((ROOT / "laws").glob("*.md")):
        raw = re.sub(r"```.*?```", "", md.read_text(encoding="utf-8"), flags=re.S)
        for line in raw.splitlines():
            if re.match(r"^#{2,3}\s+LAW-", line) and not LAW_HEADING.match(line):
                errors.append(f"malformed law heading in {md.name}: {line}")
    return errors


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--project", default="templates/project-laws")
    ap.add_argument("--skills", default=str(ROOT / "skills"))
    ap.add_argument("--search", default=None)
    ap.add_argument("--check", action="store_true")
    args = ap.parse_args()
    if args.check:
        errors = check()
        for e in errors:
            print("ERROR", e)
        print(f"check errors: {len(errors)}")
        return 1 if errors else 0
    project = Path(args.project)
    if not project.is_absolute():
        project = Path.cwd() / project
    graph = build(project, args.skills)
    if args.search:
        print(graph["counts"])
        for score, node in search(graph, args.search):
            print(f"{score}\t{node['id']}\t{node['title']}")
        return 0
    for name in ("GRAPH.json", "GRAPH.md"):
        if (project / name).is_symlink():
            print(f"ERROR refusing to write through symlink: {project / name}")
            return 1
    (project / "GRAPH.json").write_text(
        json.dumps(graph, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")
    lines = ["# گراف پروژه", "",
             f"- گره: {graph['counts']['nodes']}",
             f"- قانون: {graph['counts']['laws']}",
             f"- اسکیل: {graph['counts']['skills']}",
             f"- یال: {graph['counts']['edges']}", "", "## گره‌ها"]
    lines += [f"- `{n['id']}` ({n['kind']}) — {n['title']}" for n in graph["nodes"]]
    (project / "GRAPH.md").write_text("\n".join(lines) + "\n", encoding="utf-8")
    print(graph["counts"])
    return 0


if __name__ == "__main__":
    sys.exit(main())
