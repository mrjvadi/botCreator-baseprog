#!/usr/bin/env python3
"""Generic graph builder: laws registry + skills -> GRAPH.json + GRAPH.md.

Usage: python3 tools/graph_build.py --project templates/project-laws
Stdlib only, local only, no network.

A law node is a law defined by a heading in LAWS*.md:
    ### LAW-PROJECT-AREA-01 — Title
An optional keyword line inside the entry feeds fa/en search:
    - کلیدواژه: واژه فارسی | english words
Law ids merely referenced in prose (for example general laws) are not
project law nodes.
"""
import argparse, json, re
from pathlib import Path

HEADING_RE = re.compile(r"^###\s+(LAW-[A-Z0-9]+(?:-[A-Z0-9]+)*-\d{2})\s*[—-]\s*(.+?)\s*$", re.M)
KEYWORD_RE = re.compile(r"^-\s*کلیدواژه:\s*(.+?)\s*$", re.M)

def parse_laws(text):
    laws = []
    headings = list(HEADING_RE.finditer(text))
    for i, m in enumerate(headings):
        end = headings[i + 1].start() if i + 1 < len(headings) else len(text)
        body = text[m.end():end]
        kw = KEYWORD_RE.search(body)
        laws.append({
            "id": m.group(1),
            "title": m.group(2).strip(),
            "keywords": kw.group(1).strip() if kw else "",
        })
    return laws

def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--project", default="templates/project-laws")
    ap.add_argument("--skills", default="skills")
    args = ap.parse_args()
    project = Path(args.project)
    nodes, edges = [], []
    seen = set()
    def add(node):
        if node["id"] not in seen:
            seen.add(node["id"])
            nodes.append(node)
            return True
        return False
    for md in sorted(project.glob("LAWS*.md")):
        for law in parse_laws(md.read_text(encoding="utf-8")):
            if add({"id": law["id"], "kind": "law", "title": law["title"],
                    "keywords": law["keywords"]}):
                edges.append({"from": law["id"], "to": "registry", "kind": "registered_in"})
    add({"id": "registry", "kind": "registry", "title": str(project), "keywords": "رجیستری قوانین | laws registry"})
    usage = project / "USAGE.md"
    if usage.exists():
        utext = usage.read_text(encoding="utf-8")
        title_m = re.search(r"^#\s+(.+?)\s*$", utext, re.M)
        kw_m = KEYWORD_RE.search(utext)
        if add({"id": "usage-contract", "kind": "doc",
                "title": title_m.group(1).strip() if title_m else "USAGE.md",
                "keywords": kw_m.group(1).strip() if kw_m else ""}):
            edges.append({"from": "usage-contract", "to": "registry", "kind": "registered_in"})
            for law_id in sorted(set(re.findall(r"LAW-[A-Z0-9]+(?:-[A-Z0-9]+)*-\d{2}", utext))):
                if law_id in seen and law_id != "usage-contract":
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
                vkw = KEYWORD_RE.search(vbody)
                if add({"id": vid, "kind": "version",
                        "title": f"قوانین نسخه {vm.group(1)}",
                        "keywords": vkw.group(1).strip() if vkw else f"قوانین نسخه {vm.group(1)} | version {vm.group(1)} laws"}):
                    edges.append({"from": vid, "to": "usage-contract", "kind": "documented_in"})
                    for law_id in sorted(set(re.findall(r"LAW-[A-Z0-9]+(?:-[A-Z0-9]+)*-\d{2}", vbody))):
                        if law_id in seen:
                            edges.append({"from": vid, "to": law_id, "kind": "includes_law"})
                    if prev:
                        edges.append({"from": vid, "to": prev, "kind": "supersedes"})
                    prev = vid
    skills = Path(args.skills)
    if skills.exists():
        for skill in sorted(skills.glob("*/SKILL.md")):
            name = skill.parent.name
            if add({"id": name, "kind": "skill", "title": name, "keywords": ""}):
                edges.append({"from": name, "to": "registry", "kind": "reads"})
    graph = {"nodes": nodes, "edges": edges,
             "counts": {"nodes": len(nodes), "edges": len(edges),
                        "laws": sum(1 for n in nodes if n["kind"] == "law"),
                        "skills": sum(1 for n in nodes if n["kind"] == "skill")}}
    (project / "GRAPH.json").write_text(json.dumps(graph, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")
    lines = ["# گراف پروژه", "",
             f"- گره: {graph['counts']['nodes']}",
             f"- قانون: {graph['counts']['laws']}",
             f"- اسکیل: {graph['counts']['skills']}",
             f"- یال: {graph['counts']['edges']}", "", "## گره‌ها"]
    lines += [f"- `{n['id']}` ({n['kind']}) — {n['title']}" for n in nodes]
    (project / "GRAPH.md").write_text("\n".join(lines) + "\n", encoding="utf-8")
    print(graph["counts"])

if __name__ == "__main__":
    main()
