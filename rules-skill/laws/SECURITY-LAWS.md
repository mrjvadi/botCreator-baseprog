# General security and defensive hacker laws

These laws cover every project and all its parts and depend on no specific project. Project-specific laws live in that project's repository and never conflict with these laws; a conflict is corrected through the court. Law text and explanation are in English; reports are in the user's language (LAW-GEN-15). Keywords stay in Persian and English.

## LAW-SEC-01 — هکر دفاعی همیشه حاضر — Always-on defensive hacker
- Keywords: هکر دفاعی همیشه حاضر، متخصص امنیتی ثابت | always-on defensive hacker, standing security specialist
- Scope: All parts; extraction, court, execution and inspection of every part.
- Rule (EN): A standing defensive hacker, separate from the author, is present in extraction, court, execution and inspection of every part, maps the attack surface from the start, and works only locally on our own system with test data.
- Explanation: The defensive hacker only works on our own system, locally, with test data; external attacks and touching real tokens, servers and keys are forbidden.
- Exception: None.
- Test: Defensive hacker role name and attack surface in the secretary sheet, court ruling and inspector report of every part.

## LAW-SEC-02 — تست منفی امنیتی و دروازه P0 — Security negative tests and the P0 gate
- Keywords: تست منفی امنیتی، دروازه P0، dissent امنیتی | security negative tests, P0 gate, security dissent
- Scope: All parts, including database, panel, bot, backend and support.
- Rule (EN): The defensive hacker runs local negative tests for forgery, replay, cross-tenant access, confirmation and quota bypass, stale callback and buttons, injection, SSRF, traversal, secret and data leakage, money, deletion and broadcast abuse, and data extraction through support or agents; a P0 finding closes delivery and the next part, and security dissent is recorded and never deleted.
- Explanation: Security dissent stays recorded even when the court rules against it.
- Exception: None.
- Test: Negative test list per part with results, evidence, finding status and recorded dissent.

## LAW-EXTCONN-01 — امنیت اتصال خارجی، هر گونه بدون استثنا — External connection security, every kind without exception
- Keywords: امنیت اتصال خارجی، هر اتصال شبکه‌ای | external connection security, every network connection
- Scope: Every kind of external connection in all parts.
- Rule (EN): Every kind of external connection without exception is under the security law; owner, purpose and data in and out are registered, only necessary data and least privilege are sent, and an unregistered connection is a defect.
- Explanation: API, webhook, websocket, messenger, payment, email, file, CDN, download, upload, AI service and every other network connection are all covered.
- Exception: None.
- Test: Complete external connection list with owner, purpose and data in and out, and no unregistered connection in code or network.

## LAW-EXTCONN-02 — وب‌هوک و SSRF و احراز اتصال — Webhook SSRF and connection authentication
- Keywords: وب‌هوک و SSRF، امضای پیام و replay | webhook SSRF, message signature replay
- Scope: Every inbound and outbound external connection.
- Rule (EN): Every external connection has authentication, message signature, replay and time checks, TLS, destination and redirect validation, and SSRF, traversal and DNS rebinding closed; input shape, size and file type are validated and secrets stay out of code and logs with a clear key rotation rule.
- Explanation: Internal and private destinations are unreachable through an external connection.
- Exception: None.
- Test: Negative tests for forged messages, replay, internal destinations, private redirects and invalid file type and size, with test data locally.

## LAW-EXTCONN-03 — قطع و خطا و سقف اتصال خارجی — External connection failure and limits
- Keywords: قطع سرویس خارجی، timeout retry idempotency، سقف هزینه اتصال | external service outage, timeout retry idempotency, connection cost cap
- Scope: Every external connection.
- Rule (EN): Every external connection has timeout, bounded retry, idempotency, rate limit, cost cap and quota; failure is fail-closed for money and access, a broken external response is never valid data, and the standing defensive hacker reviews every new or changed connection before delivery.
- Explanation: Connection logs and audit carry no sensitive data or secrets.
- Exception: None.
- Test: Negative tests for broken responses, service outage, repeated retry and cost and quota caps, with test data locally.
