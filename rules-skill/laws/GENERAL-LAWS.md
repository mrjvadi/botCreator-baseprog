# General laws for every project

This file is the shared base. Project-specific laws live in that project's repository using `templates/project-laws/` and never conflict with the general laws; a conflict is corrected through the court. Law text and explanation in this pack are in English; reports to the user are in the user's language (LAW-GEN-15). Search keywords stay in both Persian and English.

## LAW-GEN-01 — اول قانون، بعد کار — Law first, then work
- Keywords: اول قانون بعد کار | law first then work
- Rule (EN): Before any work, the graph and the governing laws are read and named in the start report. A new capability enters the law list first and is built after.
- Explanation: No work starts without a governing law, so front, back, bot and panel never drift apart.
- Scope: Every project and every part.
- Exception: None.
- Test: Checked in the court ruling and inspector report of every part.

## LAW-GEN-02 — یک قانون مشترک برای همه بخش‌ها — One shared law for all parts
- Keywords: قانون مشترک همه بخش‌ها | one shared law all parts
- Rule (EN): Multi-part work gets one shared entry so web, backend, bot and panel say the same thing. Truly one-sided work states its reason in the entry.
- Explanation: One entry binds every part of the same capability together.
- Scope: Every project and every part.
- Exception: None.
- Test: Checked in the court ruling and inspector report of every part.

## LAW-GEN-03 — بدون گپ — No gap
- Keywords: بدون گپ، طرف گمشده | no gap, missing side
- Rule (EN): A capability that exists on one side and not the other is written wrong and is corrected in the same work; registering it alone is not finishing it.
- Explanation: A missing side is a defect to fix now, not a note for later.
- Scope: Every project and every part.
- Exception: None.
- Test: Checked in the court ruling and inspector report of every part.

## LAW-GEN-04 — فایل و ماژول مشترک — Shared file and module
- Keywords: فایل مشترک، ماژول مشترک | shared file, shared module
- Rule (EN): Every shared capability is built once in the shared place; only the project-specific part lives in the project. A duplicate copy per part is forbidden. The full file and package standard is in `FILE-PACKAGE-LAWS.md` (LAW-FILEPKG-01 to LAW-FILEPKG-04) and is not repeated here.
- Explanation: Shared code has one home and one change point.
- Scope: Every project and every part.
- Exception: None.
- Test: Checked in the court ruling and inspector report of every part.

## LAW-GEN-05 — منشی قبل از دادگاه — Secretaries before the court
- Keywords: منشی قبل از دادگاه، برگه استخراج | secretaries before court, extraction sheet
- Rule (EN): Secretaries extract the project completely: what it is, what it does, the full journey, every page and the exact button layout. The court then votes on evidence.
- Explanation: The court judges evidence from real source, never guesses.
- Scope: Every project and every part.
- Exception: None.
- Test: Checked in the court ruling and inspector report of every part.

## LAW-GEN-06 — دادگاه و اعمال همان چرخه — Court and same-cycle application
- Keywords: دادگاه اعمال همان چرخه | court same cycle application
- Rule (EN): An approved proposal is applied in the same cycle to law, graph, code and tests. Only an owner decision, a licence or a real environment may block application, reported with clear options.
- Explanation: A report-only cycle is not a finished cycle.
- Scope: Every project and every part.
- Exception: None.
- Test: Checked in the court ruling and inspector report of every part.

## LAW-GEN-07 — بازرس بعد از هر بخش — Inspector after every part
- Keywords: بازرس بعد از هر بخش | inspector after every part
- Rule (EN): After every applied part, an inspector with the needed specialists checks the whole project, tests, data and external connections. A defect returns to the execution team and the next part does not start before inspector approval.
- Explanation: Approval with an open P0 defect does not exist.
- Scope: Every project and every part.
- Exception: None.
- Test: Checked in the court ruling and inspector report of every part.

## LAW-GEN-08 — گراف مرکزی — Central graph
- Keywords: گراف مرکزی قوانین | central law graph
- Rule (EN): Every law, skill, part and project has its own node and is found by Persian and English search. A wrong search result is a graph defect, corrected and proven again on the spot.
- Explanation: The graph is how governing laws are found before work.
- Scope: Every project and every part.
- Exception: None.
- Test: Checked in the court ruling and inspector report of every part.

## LAW-GEN-09 — دامنه هر بخش — Scope of every part
- Keywords: دامنه هر بخش، پنل هر واحد | scope of every part, unit panel
- Rule (EN): The panel and settings of each unit live with that unit, not on a higher level; only higher-level management sits higher. Judges check scope in every ruling. The full panel UI/UX law is in `PANEL-UIUX-LAWS.md` (LAW-PANELGEN-01 to LAW-PANELGEN-25) and is not repeated here.
- Explanation: Scope mistakes are rejected in every ruling.
- Scope: Every project and every part.
- Exception: None.
- Test: Checked in the court ruling and inspector report of every part.

## LAW-GEN-10 — مثال قانون نیست — An example is not a law
- Keywords: مثال قانون نیست | example is not a law
- Rule (EN): An owner example is only an example and is never registered as a law, product or capability unless the owner explicitly says so.
- Explanation: Illustrations never become law by themselves.
- Scope: Every project and every part.
- Exception: None.
- Test: Checked in the court ruling and inspector report of every part.

## LAW-GEN-11 — مدرک، نه ادعا — Evidence, not claims
- Keywords: مدرک نه ادعا | evidence not claims
- Rule (EN): "It exists" without a test, build or real check means it is not done. Evidence for every part is recorded in the law entry and the report.
- Explanation: Claims need proof that can be rechecked.
- Scope: Every project and every part.
- Exception: None.
- Test: Checked in the court ruling and inspector report of every part.

## LAW-GEN-12 — امنیت و داده — Security and data
- Keywords: امنیت و داده، secret | security and data, secret
- Rule (EN): Secrets, tokens, keys and real data never enter skills, laws, reports or repositories. Work is local with test data by default and any publication or real environment needs an explicit owner decision. The always-on defensive hacker, database security review and security of every kind of external connection live in `SECURITY-LAWS.md` and `DATABASE-SECURITY-LAWS.md` and are not repeated here.
- Explanation: Security has its own laws and a standing specialist.
- Scope: Every project and every part.
- Exception: None.
- Test: Checked in the court ruling and inspector report of every part.

## LAW-GEN-13 — نمونه دیگران — Other people's samples
- Keywords: نمونه دیگران الهام | other samples inspiration only
- Rule (EN): Other people's source and samples are inspiration only. Reusing code, text or assets without a licence is forbidden.
- Explanation: Inspiration never becomes unlicensed reuse.
- Scope: Every project and every part.
- Exception: None.
- Test: Checked in the court ruling and inspector report of every part.

## LAW-GEN-14 — گزارش مرحله‌ای — Stage reports
- Keywords: گزارش مرحله‌ای | stage reports
- Rule (EN): A report is given at every meaningful stage and a complete report at the end, in the user's language. Silence means the work is stuck.
- Explanation: The owner hears results as they arrive, not only at the end.
- Scope: Every project and every part.
- Exception: None.
- Test: Checked in the court ruling and inspector report of every part.

## LAW-GEN-15 — قوانین و توضیحات انگلیسی، گزارش به زبان کاربر — Laws and explanations in English, reports in the user language
- Keywords: قوانین انگلیسی گزارش فارسی، زبان قانون و گزارش | laws english report user language, law and report language
- Rule (EN): Laws and explanations inside this pack are entirely in English so they are identical and precise in every language and for every model. Reports to the user are in the user's own language. Every law entry has a fixed id and title, the English Rule, an English explanation, scope, explicit exceptions and tests. Search keywords exist in both Persian and English so fa and en search both find the right law. Titles may stay bilingual for search; the law text and explanation are English.
- Explanation: One English law text for every project and model, and the owner still reads reports in his own language. Persian stays only in search keywords and bilingual titles so Persian search keeps working.
- Scope: Every law file in this pack and every project law entry.
- Exception: None. Persian search keywords and bilingual titles are part of this law, not an exception.
- Test: Every law entry has an English Rule and explanation and fa/en keywords, and fa and en search return the same law first.

## LAW-GEN-16 — سطح مرکزی دو بخش: قوانین و کد — Central level in two parts: laws and code
- Keywords: سطح مرکزی قوانین و کد، کد زیر نظر قوانین، هر کار از قوانین | central level laws and code, code under the laws, every action from the laws
- Rule (EN): The central level of every project has two parts: one part for the laws and one part for the code itself. The code stands under the laws: everything the code does must follow the laws, and anything to be done inside the code is taken from the laws first. No code change, feature, fix or behaviour exists outside a governing law; if no law covers it, the law is written and approved first, then the code follows it. Where code and law disagree, the law wins and the code is corrected, or the conflict is recorded openly in the law itself, never silently.
- Explanation: Laws are the single governing source and code is their execution. Reading order is always laws first, then code, so front, back and bots never drift apart.
- Scope: Every project, every part and every code change.
- Exception: None.
- Test: Every code change names its governing law ids; a change with no governing law, or code contradicting its law, is returned by the court and the inspector.

## Where project-specific laws live
Template: `templates/project-laws/LAWS.md` — id `LAW-<PROJECT>-<AREA>-NN`, scope, English law text and explanation, where each part lives, explicit exceptions, tests and evidence. Reports stay in the user's language.
