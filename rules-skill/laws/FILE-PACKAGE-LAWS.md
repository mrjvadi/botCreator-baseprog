# General file and package standard laws

These laws cover file and package structure for every project and depend on no specific project. Project-specific laws live in that project's repository and never conflict with these laws; a conflict is corrected through the court. Law text and explanation are in English; reports are in the user's language (LAW-GEN-15). Keywords stay in Persian and English.

## LAW-FILEPKG-01 — استاندارد فایل و package، کل کد در یک فایل نه — File and package standard, not all code in one file
- Keywords: استاندارد فایل و پکیج، ساختار حرفه‌ای فایل‌ها | file and package standard, professional file structure
- Scope: All code of every project.
- Rule (EN): All code is never dumped in one file; structure is professional and split by domain and responsibility, each file has one clear responsibility and a maintainable size judged by readability, single responsibility and separate testability, with standard naming and placement.
- Explanation: A file with several unrelated responsibilities, or one that must be read whole for a small change, is a defect split in the same work.
- Exception: Only explicit in the project law with reason, court approver, compensating control, maximum duration and review date; after the review date the exception expires and the law applies in full until re-approved.
- Test: Review the file tree and each new or changed file responsibility; every part is findable by name and place.

## LAW-FILEPKG-02 — کد تکراری ممنوع، بخش مشترک package مشترک — No duplicate code, shared part as a shared package
- Keywords: کد تکراری ممنوع، پکیج مشترک، ماژول مشترک | no duplicate code, shared package, shared module
- Scope: All code and all parts of a set.
- Rule (EN): Duplicate code is forbidden; every shared part becomes one shared package or module that everyone uses, built once if missing, and only the project-specific part stays in the project.
- Explanation: A copied or forked shared capability is a defect corrected on the spot.
- Exception: Only explicit in the project law with reason, court approver, compensating control, maximum duration and review date; after the review date the exception expires and the law applies in full until re-approved.
- Test: Search for duplicated shared capability and prove every part uses the one shared package.

## LAW-FILEPKG-03 — وابستگی یک‌طرفه و مرز روشن package — One-way dependencies and clear package boundaries
- Keywords: وابستگی یک‌طرفه، مرز پکیج، بدون چرخه وابستگی | one way dependencies, package boundary, no dependency cycle
- Scope: Every package and module.
- Rule (EN): Dependencies between packages are one-way and acyclic; each package boundary is clear and small, internals stay hidden, and project-specific parts never leak into a shared package.
- Explanation: A shared package never depends on a specific project.
- Exception: Only explicit in the project law with reason, court approver, compensating control, maximum duration and review date; after the review date the exception expires and the law applies in full until re-approved.
- Test: Check the package dependency graph for cycles and project leakage into shared packages.

## LAW-FILEPKG-04 — تست کنار همان بخش و کامنت لازم — Tests beside the part, comments where needed
- Keywords: تست کنار بخش، کامنت توضیحی، تست تکرار و وابستگی | tests beside the part, explanatory comments, duplication dependency tests
- Scope: All code of every project.
- Rule (EN): Tests live beside the part they test, including duplication and dependency tests; comments explain why where needed; generated and vendored files are separate and marked.
- Explanation: Comments explain why, contracts, traps and unclear decisions; comments repeating the code are forbidden.
- Exception: Only explicit in the project law with reason, court approver, compensating control, maximum duration and review date; after the review date the exception expires and the law applies in full until re-approved.
- Test: Tests beside every changed part run, and generated and vendored files are separate and marked.
