#!/usr/bin/env python3
"""Tests for graph_build in baseprog: general laws are graph nodes and are
found first by Persian and English search; project laws, the usage
contract and its version node stay in the graph; no dangling edges.
Stdlib only, local only.

Run from the repository root:
  python3 rules-skill/tools/test_graph_build.py
"""
import sys
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
import graph_build as g

REPO = g.ROOT.parent

PAIRS = [
    ("بریدگی برچسب پنل", "LAW-PANELGEN-06"),
    ("panel label truncation", "LAW-PANELGEN-06"),
    ("صفحه کامل نه پاپ‌آپ", "LAW-PANELGEN-03"),
    ("full page not popup", "LAW-PANELGEN-03"),
    ("منوی کناری موبایل", "LAW-PANELGEN-08"),
    ("mobile sidebar", "LAW-PANELGEN-08"),
    ("بدون رفرش و پرش اسکرول", "LAW-PANELGEN-04"),
    ("no refresh scroll jump", "LAW-PANELGEN-04"),
    ("استاندارد فایل و پکیج", "LAW-FILEPKG-01"),
    ("file and package standard", "LAW-FILEPKG-01"),
    ("کد تکراری ممنوع", "LAW-FILEPKG-02"),
    ("no duplicate code", "LAW-FILEPKG-02"),
    ("بررسی امنیتی دیتابیس", "LAW-DBSEC-01"),
    ("database security review", "LAW-DBSEC-01"),
    ("تزریق SQL و جدایی مستاجر", "LAW-DBSEC-02"),
    ("SQL injection tenant isolation", "LAW-DBSEC-02"),
    ("هکر دفاعی همیشه حاضر", "LAW-SEC-01"),
    ("always-on defensive hacker", "LAW-SEC-01"),
    ("امنیت اتصال خارجی", "LAW-EXTCONN-01"),
    ("external connection security", "LAW-EXTCONN-01"),
    ("وب‌هوک و SSRF", "LAW-EXTCONN-02"),
    ("webhook SSRF", "LAW-EXTCONN-02"),
    ("قوانین انگلیسی گزارش فارسی", "LAW-GEN-15"),
    ("laws english report user language", "LAW-GEN-15"),
    ("سطح مرکزی قوانین و کد", "LAW-GEN-16"),
    ("central level laws and code", "LAW-GEN-16"),
    ("نشست پنل CSRF XSS", "LAW-PANELGEN-25"),
    ("panel session CSRF XSS", "LAW-PANELGEN-25"),
]

GENERAL_PREFIXES = ("LAW-GEN-", "LAW-PANELGEN-", "LAW-FILEPKG-",
                    "LAW-DBSEC-", "LAW-SEC-", "LAW-EXTCONN-")


def main():
    graph = g.build(REPO / "laws", REPO / "rules-skill" / "skills")
    failed = 0
    for query, expected in PAIRS:
        results = g.search(graph, query)
        top = results[0][1]["id"] if results else "NONE"
        ok = top == expected
        failed += 0 if ok else 1
        print(f"{'OK ' if ok else 'FAIL'} {query} -> {top} (expected {expected})")
    ids = [n["id"] for n in graph["nodes"]]
    general = [i for i in ids if i.startswith(GENERAL_PREFIXES)]
    project = [i for i in ids if i.startswith("LAW-BASEPROG-")]
    print(f"general laws: {len(general)}, project laws: {len(project)}")
    if len(general) != 56:
        print("FAIL general law count is not 56")
        failed += 1
    if len(project) < 292:
        print("FAIL project law count dropped below 292")
        failed += 1
    for needed in ("registry", "usage-contract", "version-1",
                   "pack-panel-uiux", "pack-database-security"):
        if needed not in ids:
            print(f"FAIL missing node {needed}")
            failed += 1
    dangling = [e for e in graph["edges"]
                if e["from"] not in ids or e["to"] not in ids]
    print(f"dangling edges: {len(dangling)}")
    if dangling:
        print("FAIL", dangling[:5])
        failed += 1
    errors = g.check()
    print(f"check errors: {len(errors)}")
    for e in errors:
        print("ERROR", e)
    print(graph["counts"])
    return 1 if failed or errors else 0


if __name__ == "__main__":
    sys.exit(main())
