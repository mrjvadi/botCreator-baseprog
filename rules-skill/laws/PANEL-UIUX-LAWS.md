# General panel UI/UX laws

These laws are for building every web panel, mobile panel, dashboard, customer console and product panel and depend on no specific project. Project-specific laws live in that project's repository and never conflict with these laws; a conflict is corrected through the court. Executable skill: `skills/pack-panel-uiux/`. Law text and explanation are in English; reports are in the user's language (LAW-GEN-15). Keywords stay in Persian and English.

## LAW-PANELGEN-01 — کامپوننت واقعی، نه لایه نام‌گذاری — Real components, not a naming layer
- Keywords: کامپوننت واقعی پنل، shadcn، سیستم طراحی | real panel components, shadcn ui, design system components
- Scope: Every web and mobile panel.
- Rule (EN): React panels use real shadcn/ui components; non-React panels use an equivalent real component system. A naming layer, name map, empty wrapper or hand-made markup named as a component is forbidden.
- Explanation: Check the existing design system before building a component; rebuilding the same thing is a defect.
- Exception: None.
- Test: Component list per page with its real source, checked in code and on the rendered page.

## LAW-PANELGEN-02 — انیمیشن با Motion برای همه — Motion animation for everyone
- Keywords: انیمیشن با Motion برای همه، حرکت آرام پنل، کاهش حرکت | Motion animation for everyone, calm panel motion, reduced motion
- Scope: Every panel and every web user interface, without exception.
- Rule (EN): All interface animation uses the Motion library: motion/react in React interfaces and the Motion package in non-React web interfaces. Animation only serves feedback, continuity and state change; it is short and calm, never delays navigation or loses place, and reduced-motion is always respected. A hand-made animation system beside Motion is a defect; if Motion cannot run, the interface still works completely without animation and the reason is recorded.
- Explanation: One Motion-based motion language across every panel and web interface; large lists never animate item by item and numbers count with English digits.
- Exception: None.
- Test: Main journey with reduced-motion on and off, no layout jump and no click delay.

## LAW-PANELGEN-03 — صفحه کامل نه پاپ‌آپ — Full page not popup
- Keywords: صفحه کامل نه پاپ‌آپ، مدیریت در صفحه کامل | full page not popup, management full page
- Scope: Management, editing, reporting, settings and multi-step work.
- Rule (EN): Management, editing, reporting and multi-step work use full pages, not popups. The only exceptions are short confirmation, mobile sheet, command palette and named short details.
- Explanation: Tabs inside details only swap the content of that surface and never reopen or refresh it.
- Exception: Only the named exceptions; silence is not an exception and a new exception needs a court ruling.
- Test: Click every management path to a full page; existing popups are only in the exception list.

## LAW-PANELGEN-04 — بدون رفرش و پرش اسکرول — No refresh scroll jump
- Keywords: بدون رفرش و پرش اسکرول، حفظ جای کاربر | no refresh scroll jump, preserve user place
- Scope: Every panel and every interaction.
- Rule (EN): No click, tab, filter, selection or detail opening refreshes the page or jumps scroll; selection, filters, drafts and user place are preserved.
- Explanation: In-place updates change only the part that must change.
- Exception: None.
- Test: Full journey with filter, selection and draft, into details and back, all preserved without refresh.

## LAW-PANELGEN-05 — کلیک فضای خالی ناوبری ندارد — Empty-space click does not navigate
- Keywords: کلیک فضای خالی، ناوبری ناخواسته | empty space click, unintended navigation
- Scope: Every panel.
- Rule (EN): Clicking empty space never navigates and never returns the user to a dashboard; only a clear control acts, and every inner surface has a clear back path.
- Explanation: If a whole surface is one control, that must be clear and accessible to the user.
- Exception: None.
- Test: Click empty space on cards, rows and backgrounds and confirm no navigation.

## LAW-PANELGEN-06 — برچسب کامل و تک‌خطی، بدون بریدگی — Complete single-line labels, no truncation
- Keywords: بریدگی برچسب پنل، برچسب تک‌خطی کامل | panel label truncation, complete single line label
- Scope: Interface labels, menus, buttons, tabs and titles.
- Rule (EN): Interface labels are complete and single-line; truncation and ellipsis for interface labels are forbidden. Only user data may truncate, with the full text reachable.
- Explanation: If a label does not fit, shorten the text, widen the surface or redesign the section.
- Exception: Only user data with the full text reachable.
- Test: Longest label in every language at about 390 width and a truncation scan of every page.

## LAW-PANELGEN-07 — کارت جادار و دکمه هم‌اندازه — Spacious cards and equal buttons
- Keywords: کارت جادار موبایل، دکمه هم‌اندازه، ردیف برچسب مقدار | spacious mobile card, equal buttons, label value row
- Scope: Cards, rows and sections, mobile first.
- Rule (EN): Mobile cards are spacious with label and value rows; buttons in one card are equal size; a two-line label means redesign the section; filler cards are forbidden.
- Explanation: Every card, number and button must support a user decision or action.
- Exception: None.
- Test: Mobile screenshot of every card: equal buttons, single-line labels, no filler card.

## LAW-PANELGEN-08 — منوی کناری دسته‌بندی‌شده درختی — Categorized tree sidebar
- Keywords: منوی کناری موبایل، منوی درختی دسته‌بندی‌شده | mobile sidebar, categorized tree menu
- Scope: Main navigation on mobile, tablet and desktop.
- Rule (EN): The sidebar is categorized and tree-shaped, every category opens its submenu, the active state is clear, labels are single-line and the menu footer is compact.
- Explanation: Sub-items of an entity open under that entity; domain switching is a small corner control.
- Exception: None.
- Test: Open every category on mobile and desktop; active state, single-line labels and compact footer in screenshots.

## LAW-PANELGEN-09 — آیکون و فونت داخلی و پایدار — Internal stable icons and fonts
- Keywords: آیکون داخلی پنل، فونت داخلی، بدون CDN | internal panel icons, internal font, no CDN
- Scope: Every panel.
- Rule (EN): Icons match their action, come from one internal set, never disappear after opening or navigation, and fonts and icons never depend on a CDN.
- Explanation: Action icons have accessible names and decorative icons are hidden from assistive technology.
- Exception: None.
- Test: Render with no external requests and check icons after navigation and submenu opening.

## LAW-PANELGEN-10 — جستجو و فیلتر چسبان و قابل سوایپ — Sticky searchable filter row
- Keywords: جستجوی چسبان، ردیف فیلتر، سوایپ افقی | sticky search, filter row, horizontal swipe
- Scope: Every searchable and filterable list.
- Rule (EN): Search and the filter and tab row stay sticky and side by side, and swipe horizontally on touch when they overflow the phone width.
- Explanation: The active filter is clear and survives returning from details.
- Exception: None.
- Test: Scroll a long list on mobile: sticky row, horizontal swipe and preserved active filter.

## LAW-PANELGEN-11 — اکشن ردیف در منوی سه‌نقطه — Row actions in a three-dot menu
- Keywords: منوی سه‌نقطه ردیف، اکشن همیشه قابل دسترس | three dot row menu, always reachable actions
- Scope: Cards and rows of every list.
- Rule (EN): Row and card actions live in an always-reachable three-dot menu; no action is hover-only and destructive actions are separated and confirmed.
- Explanation: The main action stays clear and separate from the three-dot menu.
- Exception: None.
- Test: Reach every action by touch and keyboard on mobile and desktop, without hover.

## LAW-PANELGEN-12 — جدول دسکتاپ واقعی و کارت موبایل — Real desktop table, mobile cards
- Keywords: جدول دسکتاپ، کارت موبایل داده | desktop table, mobile data cards
- Scope: Tabular data in every panel.
- Rule (EN): Desktop shows a real table and mobile shows the same data as cards; tables are never silently clipped on mobile.
- Explanation: Data order and meaning are identical in table and card form.
- Exception: None.
- Test: Same data at 390 and at 1280 to 1920 with the longest values.

## LAW-PANELGEN-13 — چیدمان واقعی هر اندازه — Real layout for each size
- Keywords: چیدمان موبایل تبلت دسکتاپ، نقطه شکست سایدبار | mobile tablet desktop layout, sidebar breakpoint
- Scope: Every panel on mobile, tablet and desktop.
- Rule (EN): Each size has a real layout, never a stretched mobile or shrunk desktop; tablet and sidebar breakpoints are recorded and sticky bars never cover the last row.
- Explanation: Below 768 is mobile, 768 to 1099 is tablet with a narrow rail and overlay, from 1100 a full sidebar; a project may record other numbers but may not stay without breakpoints.
- Exception: Breakpoint numbers may change when recorded in the project law.
- Test: Screenshots and clicks at 390, 768, 1024 and 1280 to 1920 with zero overflow.

## LAW-PANELGEN-14 — راست‌چین و چپ‌چین، رقم انگلیسی، چندزبانه — RTL, LTR, English digits, multilingual
- Keywords: راست‌چین چپ‌چین پنل، رقم انگلیسی، تعویض زبان زیرپنل | RTL LTR panel, English digits, language switch subpanel
- Scope: Every multilingual panel.
- Rule (EN): RTL and LTR use logical properties, digits are always English 123, no interface text is hard-coded, and language switching works inside every sub-panel.
- Explanation: Navigation and directional icons mirror; clocks, media controls, chart data direction, logos, numbers and codes do not. Mixed-direction values stay readable with direction isolation.
- Exception: None.
- Test: Every language and sub-panel on mobile and desktop, longest translation, English digits and in-sub-panel language switch.

## LAW-PANELGEN-15 — توکن معنایی روشن و تیره — Semantic light and dark tokens
- Keywords: توکن معنایی پنل، تم روشن تیره، بدون رنگ خام | semantic panel tokens, light dark theme, no raw color
- Scope: Every panel.
- Rule (EN): Color, spacing, radius and typography come from semantic tokens of one source for light and dark themes; hard-coded raw color in components is forbidden.
- Explanation: Color carries meaning for status, money, danger and the main action, and meaning is never carried by color alone.
- Exception: Brand or chart color recorded in the design system.
- Test: Every page in light and dark themes and a raw-color scan of components.

## LAW-PANELGEN-16 — حالت‌های کامل با راه بازیابی — Complete states with recovery
- Keywords: حالت خالی خطا آفلاین پنل، راه بازیابی | empty error offline panel states, recovery path
- Scope: Every page and data section.
- Rule (EN): Loading, empty, error, offline, permission and success states exist for every data section, and every error explains and offers recovery.
- Explanation: Forms have visible labels and inline validation and never lose user data on error.
- Exception: None.
- Test: Build and click every state with test data and prove every recovery path.

## LAW-PANELGEN-17 — تایید پیامد و دکمه قدیمی — Consequence confirmation and stale actions
- Keywords: تایید مبلغ حذف، دلیل اقدام، دکمه قدیمی | amount delete confirmation, action reason, stale button
- Scope: Money, deletion, blocking and irreversible or sensitive actions.
- Rule (EN): Money, destructive and sensitive actions confirm amount and consequence and take a reason where required; a stale page or button never acts on fresh state and the server rejects it.
- Explanation: Where it is safe, undo replaces extra confirmation.
- Exception: None.
- Test: Sensitive action with amount and consequence, required reason, and a stale-page action rejected after state change.

## LAW-PANELGEN-18 — ماسک داده حساس — Mask sensitive data
- Keywords: ماسک داده حساس پنل، نمایش امن | mask sensitive panel data, safe display
- Scope: Sensitive data in every panel.
- Rule (EN): Sensitive data is masked, the server never sends extra sensitive data to the panel, and reveal is an explicit authorized recorded action.
- Explanation: Masking is not only visual; sensitive internal details are never shown to ordinary users.
- Exception: None.
- Test: Check server responses and pages for unmasked sensitive data and authorized and unauthorized reveal.

## LAW-PANELGEN-19 — داده نمایشی وارد حالت عادی نمی‌شود — Demo data never enters normal mode
- Keywords: داده نمایشی پنل، حالت عادی | demo data panel, normal mode
- Scope: Every panel.
- Rule (EN): Demo and test data never enter normal mode; a demo mode is separate and labeled, and missing data is shown as an empty state.
- Explanation: Fake numbers and cards on a real page are forbidden.
- Exception: None.
- Test: Normal mode with real test data and the empty state, with no fake numbers.

## LAW-PANELGEN-20 — سطح شناور و پاپ‌آپ روی محتوا نمی‌نشیند — Floating surfaces never cover content
- Keywords: دکمه شناور پشتیبانی، پاپ‌آپ viewport، safe area | floating support button, popup viewport, safe area
- Scope: Floating buttons, support, popups and sheets.
- Rule (EN): Floating and support surfaces never cover card content; allowed popups and sheets use the visible viewport and safe-area and scroll to the last action.
- Explanation: Opening, closing and reopening never traps scroll, never reopens by itself and returns focus correctly.
- Exception: None.
- Test: Open, scroll to the last action, close and reopen at short mobile height.

## LAW-PANELGEN-21 — داشبورد مرکز تصمیم — Dashboard as decision center
- Keywords: داشبورد مرکز تصمیم، دسترسی سریع پنل | dashboard decision center, panel quick access
- Scope: Dashboard and start page of every panel.
- Rule (EN): The dashboard is a decision center, not a warehouse of everything; quick access tiles and a categorized menu lead to each section page.
- Explanation: Dashboard numbers come from the real source, never the browser and never fake data.
- Exception: None.
- Test: Journey from dashboard to every section with no piled-up section and no duplicate link.

## LAW-PANELGEN-22 — دامنه جدا، زبان دیداری یکی — Separate domains, one visual language
- Keywords: دامنه مدیریت کنسول مشتری، پنل هر واحد | management customer console domain, unit panel scope
- Scope: Higher management, customer console and each unit panel.
- Rule (EN): Management and customer console are separate domains with one visual language; each unit panel lives with that unit and only higher management sits higher.
- Explanation: Entering a unit panel is a separate surface with a clear back path.
- Exception: None.
- Test: Check the domain of every page, the back path and one visual language in screenshots.

## LAW-PANELGEN-23 — سیستم طراحی مشترک یک بار — Shared design system, built once
- Keywords: سیستم طراحی مشترک، کامپوننت مشترک یک بار | shared design system, shared component once
- Scope: All panels of one set.
- Rule (EN): The design system and shared components are built once in the shared place and every panel uses them; per-panel duplicates are forbidden.
- Explanation: A new pattern is approved before it spreads to every panel.
- Exception: None.
- Test: Search for duplicate components across panels and prove all use the shared source.

## LAW-PANELGEN-24 — دسترس‌پذیری، عملکرد و سفر کامل — Accessibility, performance and full journey
- Keywords: دسترس‌پذیری پنل، هدف لمسی، سفر کامل کاربر | panel accessibility, touch target, full user journey
- Scope: Every panel, before delivery.
- Rule (EN): WCAG 2.2 AA, touch targets at least 44px, visible focus and full keyboard use, no layout shift, and a full user journey tested at 390, 768, 1024 and 1280 to 1920 with zero console errors and zero overflow before delivery.
- Explanation: A successful build alone is not delivery.
- Exception: None.
- Test: Full journey report with sizes, screenshots, 0 console errors, zero overflow and keyboard and focus checks.

## LAW-PANELGEN-25 — نشست و امنیت مرورگر پنل — Panel session and browser security
- Keywords: نشست پنل CSRF XSS، امنیت مرورگر پنل | panel session CSRF XSS, panel browser security
- Scope: Every panel with login, management and customer console.
- Rule (EN): Panel authentication and sessions are server-enforced: session cookies are HttpOnly, Secure and SameSite, state-changing requests are CSRF-protected, output is escaped against XSS with a Content-Security-Policy, CORS allows only named origins, and management and customer domains reject cross-domain and cross-tenant access on the server, not only in the interface. Permission states in the interface never replace server authorization.
- Explanation: Domain separation and permission screens are not security by themselves; the server rejects forged, cross-site and cross-tenant requests even when the interface hides them.
- Exception: None.
- Test: Negative tests for CSRF, stored and reflected XSS, session fixation and theft, CORS from an unnamed origin, and server-side cross-domain and cross-tenant access with test accounts.
