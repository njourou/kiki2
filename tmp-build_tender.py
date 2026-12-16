# -*- coding: utf-8 -*-
from datetime import date, timedelta
from docx import Document
from docx.shared import Pt, Mm, RGBColor, Emu
from docx.enum.text import WD_ALIGN_PARAGRAPH, WD_BREAK
from docx.enum.table import WD_TABLE_ALIGNMENT
from docx.enum.section import WD_SECTION
from docx.oxml.ns import qn
from docx.oxml import OxmlElement

PINK = RGBColor(0xD8, 0x20, 0x78)
DEEP = RGBColor(0x8A, 0x14, 0x50)
INK = RGBColor(0x1A, 0x1A, 0x1A)
GREY = RGBColor(0x55, 0x55, 0x55)

START = date(2027, 1, 18)          # assumed contract kickoff (Monday)
BID_DATE = date(2026, 11, 27)

def wk(n):
    d = START + timedelta(weeks=n-1)
    return d.strftime("%a %d %b %Y")

def wkr(n):
    d = START + timedelta(weeks=n, days=-1)
    return d.strftime("%d %b %Y")

def wkrange(a, b):
    s = START + timedelta(weeks=a-1)
    e = START + timedelta(weeks=b, days=-1)
    return f"{s.strftime('%d %b')} - {e.strftime('%d %b %Y')}"

doc = Document()

# ---------- base styles ----------
st = doc.styles['Normal']
st.font.name = 'Montserrat'
st.font.size = Pt(10.5)
st.font.color.rgb = INK
st.paragraph_format.space_after = Pt(6)
st.paragraph_format.line_spacing = 1.15
rpr = st.element.get_or_add_rPr()
rf = rpr.find(qn('w:rFonts'))
if rf is None:
    rf = OxmlElement('w:rFonts'); rpr.append(rf)
rf.set(qn('w:ascii'), 'Montserrat'); rf.set(qn('w:hAnsi'), 'Montserrat')

for name, size, color, before, after in (
        ('Heading 1', 16, DEEP, 18, 8),
        ('Heading 2', 12.5, PINK, 14, 5),
        ('Heading 3', 11, INK, 10, 4)):
    s = doc.styles[name]
    s.font.name = 'Montserrat'
    s.font.size = Pt(size)
    s.font.color.rgb = color
    s.font.bold = True
    s.paragraph_format.space_before = Pt(before)
    s.paragraph_format.space_after = Pt(after)
    s.paragraph_format.keep_with_next = True

sec = doc.sections[0]
sec.page_width = Mm(210); sec.page_height = Mm(297)
sec.left_margin = Mm(22); sec.right_margin = Mm(22)
sec.top_margin = Mm(20); sec.bottom_margin = Mm(18)

def shade(cell, hexcolor):
    tcPr = cell._tc.get_or_add_tcPr()
    shd = OxmlElement('w:shd')
    shd.set(qn('w:val'), 'clear'); shd.set(qn('w:color'), 'auto')
    shd.set(qn('w:fill'), hexcolor)
    tcPr.append(shd)

def h1(t):
    return doc.add_heading(t, level=1)

def h2(t):
    return doc.add_heading(t, level=2)

def h3(t):
    return doc.add_heading(t, level=3)

def p(text, bold=False, italic=False, size=None, color=None, space_after=6, align=None):
    par = doc.add_paragraph()
    run = par.add_run(text)
    run.bold = bold; run.italic = italic
    if size: run.font.size = Pt(size)
    if color: run.font.color.rgb = color
    par.paragraph_format.space_after = Pt(space_after)
    if align is not None: par.alignment = align
    return par

def bullets(items):
    for it in items:
        par = doc.add_paragraph(it, style='List Bullet')
        par.paragraph_format.space_after = Pt(2)

def numbered(items):
    for it in items:
        par = doc.add_paragraph(it, style='List Number')
        par.paragraph_format.space_after = Pt(2)

def table(headers, rows, widths=None, font=9, header_fill='8A1450', zebra=True):
    t = doc.add_table(rows=1, cols=len(headers))
    t.style = 'Table Grid'
    t.alignment = WD_TABLE_ALIGNMENT.CENTER
    hdr = t.rows[0].cells
    for i, htxt in enumerate(headers):
        hdr[i].text = ''
        par = hdr[i].paragraphs[0]
        run = par.add_run(htxt)
        run.bold = True; run.font.size = Pt(font); run.font.color.rgb = RGBColor(0xFF,0xFF,0xFF)
        par.paragraph_format.space_after = Pt(2)
        shade(hdr[i], header_fill)
    for r_i, row in enumerate(rows):
        cells = t.add_row().cells
        for i, val in enumerate(row):
            cells[i].text = ''
            par = cells[i].paragraphs[0]
            run = par.add_run(str(val))
            run.font.size = Pt(font); run.font.color.rgb = INK
            par.paragraph_format.space_after = Pt(2)
            if zebra and r_i % 2 == 1:
                shade(cells[i], 'FCE8F1')
    if widths:
        for row in t.rows:
            for i, w in enumerate(widths):
                row.cells[i].width = Mm(w)
    doc.add_paragraph().paragraph_format.space_after = Pt(4)
    return t

def rule():
    par = doc.add_paragraph()
    pPr = par._p.get_or_add_pPr()
    bd = OxmlElement('w:pBdr')
    bottom = OxmlElement('w:bottom')
    bottom.set(qn('w:val'), 'single'); bottom.set(qn('w:sz'), '12')
    bottom.set(qn('w:space'), '1'); bottom.set(qn('w:color'), 'D82078')
    bd.append(bottom); pPr.append(bd)
    par.paragraph_format.space_after = Pt(8)

def pagebreak():
    doc.add_paragraph().add_run().add_break(WD_BREAK.PAGE)

def footer_setup():
    for s in doc.sections:
        f = s.footer.paragraphs[0]
        f.text = ''
        f.alignment = WD_ALIGN_PARAGRAPH.CENTER
        run = f.add_run('Bonga Nasi Limited  |  Tender: ICT Systems Modernisation, Kingdom Sacco Society Ltd  |  Page ')
        run.font.size = Pt(8); run.font.color.rgb = GREY
        fld = OxmlElement('w:fldSimple'); fld.set(qn('w:instr'), 'PAGE')
        f._p.append(fld)
        run2 = f.add_run(' of ')
        run2.font.size = Pt(8); run2.font.color.rgb = GREY
        fld2 = OxmlElement('w:fldSimple'); fld2.set(qn('w:instr'), 'NUMPAGES')
        f._p.append(fld2)

# ---------- numbers ----------
LOT1, LOT2, LOT3 = 12_000_000, 2_200_000, 900_000
SUB = LOT1 + LOT2 + LOT3
VAT = round(SUB * 0.16)
TOT = SUB + VAT
SUPPORT = round(SUB * 0.18)
SUPPORT_VAT = round(SUPPORT * 0.16)

def kes(n):
    return f"{n:,.0f}"

# ================= COVER =================
p('BONGA NASI LIMITED', bold=True, size=12, color=DEEP, space_after=2)
p('Nairobi, Kenya  |  P.O. Box 3281-00100, Nairobi  |  +254 723 880 313  |  info@bonganasi.co.ke  |  bonganasi.co.ke', size=9, color=GREY, space_after=2)
p('CA Licensed Content Service Provider CSP#58  |  ODPC Registered Data Controller INST-191851A05E6', size=9, color=GREY, space_after=24)
rule()
p('TENDER RESPONSE AND TECHNICAL PROPOSAL', bold=True, size=24, color=DEEP, space_after=6)
p('ICT Systems Modernisation Programme', bold=False, size=16, color=PINK, space_after=20)
p('Submitted to:', size=10, color=GREY, space_after=1)
p('The Procurement Committee\nKingdom Sacco Society Limited\nEmpower House, Githurai 45, Thika Road, Nairobi', bold=True, size=11, space_after=16)
p('Scope of this tender:', size=10, color=GREY, space_after=2)
p('Lot 1 - API-First, Domain-Driven Microservices Core Backend\nLot 2 - Secure Payment Integration Gateway and Event Notification Platform\nLot 3 - USSD Application Development and Deployment (Linux-based)', size=10.5, space_after=16)
rule()
table(['Reference', 'Detail'], [
    ['Tender reference', 'KSL/ICT/2026/001 (as advertised at kingdomsacco.com/ict-procurement)'],
    ['Bidder', 'Bonga Nasi Limited'],
    ['Date of submission', BID_DATE.strftime('%d %B %Y')],
    ['Bid validity', '90 days from the submission deadline'],
    ['Proposed contract start', START.strftime('%d %B %Y')],
    ['Total proposed programme duration', '34 weeks to full handover, phased go-lives from week 8'],
    ['Contact for this tender', 'Leslie Mwangale, Chief Executive Officer - info@bonganasi.co.ke'],
], widths=[55, 110], font=9)
p('Confidential. This document contains commercially sensitive information submitted for the sole purpose of evaluation by Kingdom Sacco Society Limited.', italic=True, size=8.5, color=GREY)
pagebreak()

# ================= 1. LETTER =================
h1('1. Letter of Transmittal')
p(BID_DATE.strftime('%d %B %Y'))
p('The Procurement Committee\nKingdom Sacco Society Limited\nEmpower House, Githurai 45\nThika Road, Nairobi')
p('Dear Members of the Committee,')
p('RE: TENDER FOR ICT SYSTEMS MODERNISATION - LOTS 1, 2 AND 3')
p('We refer to your invitation to tender for the modernisation of Kingdom Sacco\'s core ICT systems and are pleased to submit our proposal for all three lots.')
p('Bonga Nasi Limited is a Nairobi-based software and payments engineering company. We build and operate consumer financial services on mobile channels, including a WhatsApp-based financial assistant, a KES-to-sats settlement service, airtime and data distribution, and a live streaming platform. The engineering patterns your tender is asking for - API-first services, M-Pesa STK integration with deterministic reconciliation, and USSD channels that hold up under real session latency - are the same patterns we run in production today.')
p('Our proposal is deliberately phased. Lots 2 and 3 deliver working, visible value inside the first thirteen weeks while Lot 1, the core backend replacement, runs as a longer, more carefully governed programme. Nothing in Lot 1 cuts over until the migration has been reconciled to the cent across at least two dry runs.')
p(f'The total quoted price for the full programme is KES {kes(SUB)} exclusive of VAT, or KES {kes(TOT)} inclusive of 16% VAT, with annual support at KES {kes(SUPPORT)} exclusive of VAT. We confirm our bid remains valid for 90 days from the submission deadline and that all information provided is true and accurate to the best of our knowledge.')
p('Yours faithfully,')
p('\n')
p('Leslie Mwangale', bold=True)
p('Chief Executive Officer, Bonga Nasi Limited\ninfo@bonganasi.co.ke  |  bonganasi.co.ke', size=9.5, color=GREY)
pagebreak()

# ================= 2. EXEC SUMMARY =================
h1('2. Executive Summary')
p('Kingdom Sacco runs a KES 2 billion-plus balance sheet serving over 28,000 members, on a core that is built around stored procedures. That architecture worked when the society was smaller. It now constrains you in four expensive ways: every new product touches shared database logic, integrations with M-Pesa and USSD sit around the core instead of inside it, regulatory reporting is hand-assembled, and testing a change means risking the ledger.')
p('Our proposal replaces that pattern rather than patching it, but it does so in a controlled sequence:')
bullets([
    'Lot 3 first. A Linux-hosted USSD application that puts balance, mini-statement, deposit and loan-repayment journeys in members\' hands within eight weeks of kickoff.',
    'Lot 2 next. A payment gateway with STK push, deposit confirmation and an event notification service that posts to the ledger exactly once, and reconciles automatically.',
    'Lot 1 as the main programme. Bounded-context microservices around a single book of record, introduced strangler-fig style, with the legacy stored procedures retired context by context rather than all at once.',
])
p('The commercial headline is a fixed price of KES %s exclusive of VAT for all three lots, delivered in %s weeks with the first public-facing go-live in week 8 and full handover in week 34.' % (kes(SUB), '34'))
h2('Why this structure protects you')
bullets([
    'No big-bang cutover. Legacy keeps running until each domain is proven in parallel and reconciled.',
    'Every lot has its own acceptance gate and its own payment milestone, so value and payment track together.',
    'SASRA reporting is treated as a first-class deliverable, not an afterthought at the end of the build.',
])
pagebreak()

# ================= 3. ABOUT US =================
h1('3. About Bonga Nasi Limited')
p('Bonga Nasi Limited is a Kenyan technology company registered and operating in Nairobi, licensed by the Communications Authority of Kenya as a Content Service Provider (CSP#58) and registered with the Office of the Data Protection Commissioner as a data controller (INST-191851A05E6). We design, build and run consumer-facing financial and media services on mobile channels, with in-house capability across payments integration, messaging channels, backend engineering and service operations.')
h2('3.1 What we run today')
table(['Product', 'What it does', 'Relevance to this tender'], [
    ['Kiki', 'An AI assistant delivered entirely over WhatsApp, serving customers in real time with transactional and informational journeys.',
     'High-volume, low-latency message handling; identity binding to a phone number; conversational session state.'],
    ['BongaPay', 'KES-to-sats and sats-to-KES settlement for person-to-person and merchant payments.',
     'Money movement with strict double-entry discipline, idempotency and reconciliation across rails.'],
    ['Airtime and data top-up', 'Automated airtime and data fulfilment across networks via telco APIs.',
     'Telco integrations, callback handling, retries and dead-letter queues in production.'],
    ['Aluta', 'Live DJ streaming platform.',
     'Real-time event infrastructure and always-on operational monitoring.'],
], widths=[30, 66, 66], font=8.5)
h2('3.2 Capability summary')
bullets([
    'Backend: API-first service design, domain-driven modelling, event-driven integration, PostgreSQL, message queues, containerised deployment on Linux.',
    'Payments: Safaricom Daraja (STK push, C2B validation and confirmation callbacks), reconciliation engines, ledger posting, dispute and reversal handling.',
    'Channels: USSD session applications, WhatsApp, SMS gateways.',
    'Operations: monitoring, alerting, on-call response, incident management, runbooks and handover documentation.',
    'Compliance posture: Data Protection Act 2019 registration as a data controller and processor; confidentiality, access control and audit logging as standard practice.',
])
h2('3.3 Company particulars')
table(['Item', 'Detail'], [
    ['Legal name', 'Bonga Nasi Limited'],
    ['Registered office', 'Nairobi, Kenya'],
    ['Certificate of incorporation', '[Insert certificate number]'],
    ['KRA PIN', '[Insert PIN]'],
    ['Business permit', '[Insert permit number and year]'],
    ['Sector registration', '[Insert any AGPO / NCA / ICT Authority registration applicable]'],
    ['Tax compliance certificate', '[Attach valid certificate]'],
    ['Website', 'bonganasi.co.ke'],
], widths=[55, 110], font=9)
p('Items in square brackets are to be completed from the company statutory file before submission; see Annex A.', italic=True, size=8.5, color=GREY)
pagebreak()

# ================= 4. UNDERSTANDING =================
h1('4. Understanding of the Requirement')
p('The three lots advertised are interdependent, which is why we have bid for all of them together. Read plainly, the society is asking for:')
table(['Lot', 'Requirement as advertised', 'What we understand it to mean in practice'], [
    ['1', 'Design, build and implementation of an API-first, domain-driven microservices backend to replace stored-procedure-driven core systems.',
     'Retire the stored-procedure core. Introduce bounded contexts behind documented APIs, with a governed book of record, event-driven integration to channels, and reporting that does not require direct database reads.'],
    ['2', 'Secure payment integration gateway and event notification platform (STK push and deposit notification system).',
     'Members can initiate and confirm deposits from mobile money, and the society can notify them deterministically. Every receipt posts to the correct member account exactly once, and anything unmatched surfaces for human resolution.'],
    ['3', 'USSD application development and deployment on a Linux-based stack.',
     'Members on any handset can check balances, view a mini-statement, deposit, and service loans over USSD, hosted on Linux infrastructure the society controls, with predictable per-session cost.'],
], widths=[14, 66, 82], font=8.5)
h2('4.1 Operating context we have assumed')
bullets([
    'A deposit-taking sacco regulated by SASRA, with BOSA and FOSA products, group lending, cheque clearing, salary processing and a Visa ATM programme.',
    'Membership of roughly 28,000, including diaspora members and institutional groups such as churches and schools.',
    'Existing channels: mobile banking, an Android app and card services, all of which must keep working during and after the programme.',
    'Safaricom paybill and till collections in production today, with manual reconciliation effort we intend to remove.',
])
p('If any of these assumptions is wrong, the affected effort and price will be re-based in writing before signature.', italic=True, size=9)
pagebreak()

# ================= 5. LOT 1 =================
h1('5. Lot 1 - API-First, Domain-Driven Microservices Core Backend')
h2('5.1 Target architecture')
p('We propose a bounded-context architecture, one service family per business domain, each owning its own schema and exposing a versioned REST or event interface. No service reads another service\'s tables. The domains we would carve out of the existing core are:')
bullets([
    'Identity and access - member authentication, staff roles, device binding, audit.',
    'Membership - member records, KYC documents, groups and institutional members, next of kin, status changes.',
    'Savings (BOSA) - deposits, withdrawals, shares, dividends, standing instructions.',
    'Deposits and transactional accounts (FOSA) - current accounts, cheque clearing, bank transfers, salary processing.',
    'Credit - loan origination, appraisal, guarantors, disbursement, schedules, repayments, arrears and write-off workflows.',
    'Accounting and general ledger - chart of accounts, double-entry posting, period close, trial balance.',
    'Payments - mobile money, card, bank and internal transfers, including the Lot 2 gateway.',
    'Notifications - templated SMS, WhatsApp and in-app alerts driven by domain events.',
    'Reporting and regulatory returns - SASRA returns, management dashboards, member statements, all served from read models.',
    'Documents and audit - secure document store, immutable audit trail, retention policy.',
])
h2('5.2 Adoption pattern: strangler fig, not big bang')
numbered([
    'Freeze the legacy core as the system of record at kickoff. All new development happens in the new services.',
    'Stand up an API gateway and event backbone in front of the legacy core, so channels can be pointed at new interfaces before the underlying logic moves.',
    'Migrate one domain at a time, starting with the lowest-risk, highest-value context (membership and savings read models), then writes, then credit.',
    'Run each migrated domain in parallel with legacy for a defined reconciliation window before switching writes.',
    'Retire the corresponding stored procedures only after two clean reconciliation cycles and formal sign-off.',
])
h2('5.3 Technical standards we will hold the build to')
table(['Area', 'Standard'], [
    ['API contract', 'OpenAPI 3.1 documented, versioned, contract-tested in CI. Breaking changes require a new major version.'],
    ['Data', 'PostgreSQL per service schema, no cross-schema joins, migrations under version control, nightly encrypted backups.'],
    ['Events', 'At-least-once delivery with idempotent consumers, dead-letter queues, replay tooling and an event catalogue.'],
    ['Performance', 'p95 API response under 400 ms at 3x current peak; end-to-end mobile deposit confirmation under 5 seconds.'],
    ['Availability', '99.5% monthly uptime for core services; active-passive deployment across two availability zones.'],
    ['Recovery', 'RPO 15 minutes, RTO 4 hours, restore tested quarterly with evidence retained.'],
    ['Security', 'TLS 1.2+ in transit, encryption at rest, role-based access control, segregated duties on posting, immutable audit trail retained 7 years.'],
    ['Data residency', 'All member data hosted in Kenya, in line with the Data Protection Act 2019.'],
    ['Observability', 'Centralised logs, metrics and traces; alerting wired to an on-call rota during the programme.'],
], widths=[34, 131], font=8.5)
h2('5.4 Data migration and reconciliation')
p('This is where core replacements fail, so we treat it as a deliverable with its own acceptance criteria.')
bullets([
    'Schema archaeology: full extraction and documentation of the legacy stored-procedure logic, including triggers and scheduled jobs, into a mapping catalogue signed off by your finance and ICT teams.',
    'Field-level mapping with transformation rules, exception handling and a rejects file for every run.',
    'Three migration rehearsals on anonymised production-scale data; the first two are dress rehearsals, the third is the pre-cutover run.',
    'Reconciliation at three levels: member account balances, product control totals, and general ledger trial balance. Tolerance is zero on balances and 0.01% on control totals, with every exception listed and explained.',
    'Member-visible proof: a sample of at least 500 member statements generated from the new system and compared line by line with legacy output before cutover.',
])
h2('5.5 Regulatory and audit requirements')
bullets([
    'SASRA prudential and statistical returns produced from governed read models, with figures traceable to source transactions.',
    'Immutable audit trail on every financial posting, with maker-checker enforcement on manual journals and reversals.',
    'Period close controls with locked periods and no back-posting without approval.',
    'Data protection: records of processing, retention schedules, subject access and erasure workflows, breach notification runbook.',
    'Handover of a complete technical pack: architecture decision records, API documentation, data dictionary, runbooks, DR test evidence.',
])
h2('5.6 Lot 1 deliverables')
table(['#', 'Deliverable', 'Evidence of completion'], [
    ['1.1', 'Current-state assessment and domain map', 'Signed report covering legacy logic inventory and target context boundaries'],
    ['1.2', 'Target architecture and ADR set', 'Architecture pack approved by Kingdom Sacco ICT and finance'],
    ['1.3', 'API catalogue (OpenAPI) for all domains', 'Published specification, contract tests passing in CI'],
    ['1.4', 'Domain services built and unit/integration tested', 'Test reports, coverage report, CI pipeline green'],
    ['1.5', 'Migration toolkit and mapping catalogue', 'Runnable migration, reconciliation reports from rehearsals'],
    ['1.6', 'UAT pack and execution evidence', 'Signed UAT exit report, zero open severity 1 or 2 defects'],
    ['1.7', 'Parallel-run reconciliation report', 'Two clean cycles within tolerance, member statement sample verified'],
    ['1.8', 'Cutover plan and executed cutover', 'Signed cutover certificate and rollback test evidence'],
    ['1.9', 'Hypercare and handover pack', 'Runbooks, training delivered, support transition signed off'],
], widths=[12, 78, 75], font=8.5)
pagebreak()

# ================= 6. LOT 2 =================
h1('6. Lot 2 - Secure Payment Integration Gateway and Event Notification Platform')
h2('6.1 What we will build')
p('A payment gateway layer that sits between the society\'s channels and the telco and bank rails, and a notification service driven by payment events. Concretely:')
bullets([
    'Safaricom Daraja integration: C2B paybill and till collections, validation and confirmation callbacks, transaction status queries, and reversal handling where the rail allows it.',
    'STK push initiation from the society\'s own channels (app, USSD, WhatsApp) so members can pay a specific amount against a specific obligation.',
    'A deterministic posting engine: every confirmed receipt carries a unique transaction reference and posts to the correct member and product account exactly once, even if callbacks duplicate or arrive out of order.',
    'An unmatched payments queue. Anything that cannot be auto-matched - wrong account number, partial payment, overpayment, unknown payer - lands in a queue with suggested matches, and never silently disappears.',
    'Automatic daily reconciliation between the paybill statement, gateway records and ledger postings, with an exceptions report delivered to finance each morning.',
    'An event notification platform: templated SMS and WhatsApp messages on deposit, disbursement, repayment and failed payment, with retry, backoff and delivery receipts.',
], widths=None, font=8.5) if False else None
bullets([
    'Safaricom Daraja integration: C2B paybill and till collections, validation and confirmation callbacks, transaction status queries, and reversal handling where the rail allows it.',
    'STK push initiation from the society\'s own channels so members can pay a specific amount against a specific obligation.',
    'A deterministic posting engine: every confirmed receipt carries a unique reference and posts to the correct member and product account exactly once, even when callbacks duplicate or arrive out of order.',
    'An unmatched payments queue: wrong account, partial payment, overpayment or unknown payer all land in a queue with suggested matches, and never silently disappear.',
    'Automatic daily reconciliation between the paybill statement, gateway records and ledger postings, with an exceptions report delivered to finance each morning.',
    'An event notification platform: templated SMS and WhatsApp messages on deposit, disbursement, repayment and failed payment, with retry, backoff and delivery receipts.',
])
h2('6.2 Controls that matter to an auditor')
bullets([
    'Idempotency keys on every write, with duplicate suppression logged rather than silently dropped.',
    'Full payload archive of every callback for 7 years, searchable by receipt number.',
    'Segregation between the party that initiates a payment and the party that can reverse or reallocate one.',
    'Velocity and duplicate-detection rules to catch repeated receipts against the same obligation.',
    'No card data stored or transacted; card flows, where used, stay with the acquirer so PCI scope remains out of the society\'s systems.',
])
h2('6.3 Notification content and governance')
p('Every message template is versioned, reviewed by the society, and carries an approved sender identity. Members can opt out of promotional messaging but never of transactional confirmation, which is required for dispute resolution. Delivery failures fall back from WhatsApp to SMS and are reported daily.')
h2('6.4 Lot 2 deliverables')
table(['#', 'Deliverable', 'Evidence of completion'], [
    ['2.1', 'Integration design and API contract', 'Approved design pack covering Daraja, gateway and ledger interfaces'],
    ['2.2', 'Gateway service build', 'Sandbox test evidence for STK, C2B, status query and reversal'],
    ['2.3', 'Posting and reconciliation engine', 'Reconciliation report matching statement, gateway and ledger with zero unexplained items'],
    ['2.4', 'Notification service with SMS and WhatsApp templates', 'Template register approved; delivery and fallback evidence'],
    ['2.5', 'Unmatched payments queue and finance dashboard', 'Training completed, operating procedure documented'],
    ['2.6', 'Production go-live and 30-day stabilisation', 'Go-live certificate, 30-day performance and exception report'],
], widths=[12, 78, 75], font=8.5)
pagebreak()

# ================= 7. LOT 3 =================
h1('7. Lot 3 - USSD Application Development and Deployment (Linux)')
h2('7.1 Member journey')
table(['Menu', 'Function', 'Screens'], [
    ['1', 'Check balances - savings, shares, loan outstanding', '2'],
    ['2', 'Mini statement - last 5 transactions per product', '2'],
    ['3', 'Deposit - enter amount, receive STK prompt, confirmation', '3'],
    ['4', 'Loan repayment - outstanding, amount, STK prompt', '3'],
    ['5', 'Guarantor position - guarantees given and called', '2'],
    ['6', 'PIN change and profile update', '3'],
], widths=[14, 96, 20], font=8.5)
p('Every journey is capped at four screens to control session cost. Session state is held in a fast key-value store, the application itself is stateless behind a load balancer, and all financial actions delegate to the same services used by the app and the payment gateway - there is no separate USSD ledger.')
h2('7.2 Deployment')
bullets([
    'Linux hosts the society controls, containerised, deployed as an active-passive pair across two nodes with health checks and automatic failover.',
    'TLS on the aggregator link, signed requests, allow-listed source addresses, per-MSISDN rate limiting.',
    'PINs stored as salted hashes, never logged; three failed attempts trigger a soft lock with a defined unlock path through a branch or the app.',
    'Session and failure telemetry dashboards so the society can see drop-off by screen and act on it.',
])
h2('7.3 Performance and acceptance')
bullets([
    'p95 end-to-end latency under 2 seconds on a live shortcode, measured over 1,000 sessions.',
    'Load-tested at 200 concurrent sessions with no degradation beyond the latency threshold.',
    'UAT executed with at least 20 pilot members on the production shortcode before public launch.',
])
h2('7.4 Lot 3 deliverables')
table(['#', 'Deliverable', 'Evidence of completion'], [
    ['3.1', 'Menu design and copy approved', 'Signed-off menu map, including English and Swahili variants if required'],
    ['3.2', 'Application build and integration', 'Test results against balance, statement, deposit and repayment journeys'],
    ['3.3', 'Hardened Linux deployment', 'Hardening checklist, failover test, monitoring screenshots'],
    ['3.4', 'Pilot and public launch', 'Pilot report from 20 members, launch certificate'],
    ['3.5', 'Operations pack', 'Runbook, escalation matrix, training for ICT and contact centre staff'],
], widths=[12, 78, 75], font=8.5)
pagebreak()

# ================= 8. METHOD =================
h1('8. Implementation Methodology and Governance')
h2('8.1 Delivery method')
p('Two-week sprints with a demonstrable increment at the end of each. Scope is fixed per sprint and changes go through a change control board rather than being absorbed silently. Lot 1 runs on a stage-gate model: no stage begins until the prior gate is signed.')
table(['Gate', 'Criteria', 'Approver'], [
    ['G1 Discovery exit', 'Domain map, data inventory and migration approach signed off', 'Kingdom Sacco ICT and finance leads'],
    ['G2 Architecture exit', 'Architecture pack and API catalogue approved, ADRs accepted', 'Kingdom Sacco ICT'],
    ['G3 UAT exit', 'Zero open severity 1 and 2 defects; all others documented with dates', 'Kingdom Sacco business owners'],
    ['G4 Parallel run exit', 'Two clean reconciliations within tolerance', 'Kingdom Sacco finance'],
    ['G5 Cutover', 'Rollback tested, comms issued, on-call staffed', 'Kingdom Sacco CEO or delegate'],
    ['G6 Handover', 'Hypercare closed, runbooks and training complete', 'Kingdom Sacco ICT'],
], widths=[30, 90, 45], font=8.5)
h2('8.2 Governance')
bullets([
    'Weekly delivery stand-up with the society ICT team: progress, blockers, decisions needed.',
    'Fortnightly steering committee with the CEO, head of finance and ICT manager: schedule, budget, risk.',
    'A single RAID log kept current and shared, not recreated per meeting.',
    'Written decision log so late-arriving requirements can be traced to a date and an owner.',
    'Change freeze of 10 working days before any cutover; emergency changes only by joint approval.',
    'Fortnightly written status report in a fixed format: what was delivered, what slipped, what it costs, what we need.',
])
h2('8.3 Quality assurance')
bullets([
    'Automated tests on every commit, with a gate on the pipeline; no manual deploy to production.',
    'Independent code review on every merge, including review by a senior engineer outside the sprint team.',
    'Security review before each go-live, covering authentication, authorisation, input handling and secrets management.',
    'Performance test before each go-live at three times current peak volume.',
])
pagebreak()

# ================= 9. SCHEDULE =================
h1('9. Programme Schedule and Timelines')
p('The schedule below assumes contract signature and kickoff on %s. All dates shift day-for-day with the award date. The programme runs 34 weeks to complete handover, with public go-lives for USSD in week 8 and payments in week 13.' % START.strftime('%A %d %B %Y'))
h2('9.1 Milestone schedule')
table(['Ref', 'Milestone', 'Week', 'Date', 'Evidence'], [
    ['M0', 'Bid submission', '-', BID_DATE.strftime('%d %b %Y'), 'Signed tender submitted'],
    ['M1', 'Contract award and kickoff', '1', wk(1), 'Signed contract, kickoff minutes'],
    ['M2', 'Discovery and domain map complete (G1)', '4', wkr(4), 'Signed discovery report'],
    ['M3', 'API contracts signed off (G2)', '6', wkr(6), 'Approved architecture pack'],
    ['M4', 'USSD pilot live on production shortcode', '7', wkr(7), 'Pilot report'],
    ['M5', 'USSD public launch (Lot 3 complete)', '8', wkr(8), 'Launch certificate'],
    ['M6', 'Payment gateway UAT complete', '10', wkr(10), 'Signed UAT exit report'],
    ['M7', 'Payments live (Lot 2 go-live)', '13', wkr(13), 'Go-live certificate'],
    ['M8', 'Membership, savings and FOSA services in production', '18', wkr(18), 'Live services, first reconciliation'],
    ['M9', 'Credit domain in production', '22', wkr(22), 'Live credit services, parallel reconciliation'],
    ['M10', 'Full build complete, system test exit (G3)', '23', wkr(23), 'System test report'],
    ['M11', 'Migration rehearsal 1', '25', wkr(25), 'Rehearsal and reconciliation report'],
    ['M12', 'Migration rehearsal 2', '27', wkr(27), 'Reconciliation within tolerance'],
    ['M13', 'Parallel run complete (G4)', '29', wkr(29), 'Two clean cycles, statement sample verified'],
    ['M14', 'Cutover weekend', '30', 'Sat 14 - Sun 15 Aug 2027', 'Cutover certificate, rollback test'],
    ['M15', 'Hypercare complete, handover (G6)', '34', wkr(34), 'Signed handover, training records'],
], widths=[12, 66, 12, 34, 45], font=8)
h2('9.2 Lot-level timeline summary')
table(['Workstream', 'Weeks', 'Calendar window', 'Go-live'], [
    ['Lot 3 - USSD application', '1 - 8', wkrange(1, 8), wk(8)],
    ['Lot 2 - Payments and notifications', '3 - 13', wkrange(3, 13), wk(13)],
    ['Lot 1 - Core microservices', '1 - 30', wkrange(1, 30), wk(30)],
    ['Hypercare and handover (all lots)', '31 - 34', wkrange(31, 34), wkr(34)],
], widths=[55, 22, 50, 38], font=8.5)
h2('9.3 Phase detail - Lot 1')
table(['Phase', 'Weeks', 'Key activities'], [
    ['Discovery', '1 - 4', 'Legacy logic inventory, domain map, data profiling, migration approach, non-functional baseline'],
    ['Architecture', '3 - 6', 'Context boundaries, API contracts, event catalogue, security model, environments provisioned'],
    ['Core build', '7 - 22', 'Identity, membership, savings, FOSA, accounting, credit; read models for reporting; sprint demos every two weeks'],
    ['Channels and integration', '9 - 20', 'Point app, USSD and gateway at new APIs; retire legacy endpoints per domain'],
    ['Migration', '18 - 27', 'Mapping catalogue, three rehearsals, reconciliation toolkit, member statement comparison'],
    ['Parallel run', '24 - 30', 'Legacy and new run side by side; writes switch per domain after clean cycles'],
    ['Cutover and hypercare', '30 - 34', 'Cutover weekend, rollback rehearsal, daily reconciliation, defect burn-down, handover'],
], widths=[32, 18, 115], font=8.5)
h2('9.4 Critical path dependencies')
bullets([
    'USSD aggregator or direct shortcode provisioning must be requested in week 1; approval lead time is the single biggest threat to the week 8 launch.',
    'Safaricom Daraja production credentials and paybill linkage must be available by week 5 for Lot 2.',
    'Legacy core access for two engineers, plus a database read replica, is required on day one for Lot 1 discovery.',
    'Finance sign-off on the reconciliation tolerance and control totals by week 6.',
    'A named business owner per domain, available for at least four hours a week during build and full time during UAT.',
])
pagebreak()

# ================= 10. COMMERCIAL =================
h1('10. Commercial Proposal')
p('Prices are fixed for the scope described in this document, in Kenya Shillings, exclusive of VAT unless stated. Payment follows the milestone schedule, not the calendar.')
h2('10.1 Summary of prices')
table(['Lot', 'Scope', 'Price (KES)', 'VAT 16% (KES)', 'Total (KES)'], [
    ['1', 'API-first microservices core backend', kes(LOT1), kes(round(LOT1*0.16)), kes(LOT1 + round(LOT1*0.16))],
    ['2', 'Payment gateway and event notification platform', kes(LOT2), kes(round(LOT2*0.16)), kes(LOT2 + round(LOT2*0.16))],
    ['3', 'USSD application development and deployment', kes(LOT3), kes(round(LOT3*0.16)), kes(LOT3 + round(LOT3*0.16))],
    ['', 'Subtotal, all lots', kes(SUB), kes(VAT), kes(TOT)],
], widths=[12, 78, 28, 26, 28], font=8.5)
h2('10.2 Payment milestones')
table(['Lot', 'Milestone', 'Share', 'Amount (KES)'], [
    ['1', 'Contract signature and mobilisation', '20%', kes(round(LOT1*0.20))],
    ['1', 'Architecture and API catalogue approved (G2)', '20%', kes(round(LOT1*0.20))],
    ['1', 'UAT exit (G3)', '25%', kes(round(LOT1*0.25))],
    ['1', 'Cutover executed (G5)', '25%', kes(round(LOT1*0.25))],
    ['1', 'Hypercare complete and handover (G6)', '10%', kes(round(LOT1*0.10))],
    ['2', 'Mobilisation', '30%', kes(round(LOT2*0.30))],
    ['2', 'UAT complete', '30%', kes(round(LOT2*0.30))],
    ['2', 'Production go-live', '30%', kes(round(LOT2*0.30))],
    ['2', '30-day stabilisation report', '10%', kes(round(LOT2*0.10))],
    ['3', 'Mobilisation and menu sign-off', '30%', kes(round(LOT3*0.30))],
    ['3', 'Pilot complete', '30%', kes(round(LOT3*0.30))],
    ['3', 'Public launch', '40%', kes(round(LOT3*0.40))],
], widths=[12, 92, 20, 41], font=8.5)
h2('10.3 Support and maintenance after handover')
table(['Item', 'Basis', 'Annual price (KES)'], [
    ['Application support and maintenance, all lots', '18% of programme value, 12-month term, renewable', kes(SUPPORT)],
    ['VAT on support', '16%', kes(SUPPORT_VAT)],
    ['Total support inclusive of VAT', '', kes(SUPPORT + SUPPORT_VAT)],
], widths=[78, 62, 25], font=8.5)
p('Support covers defect fixes, security patching, minor enhancements up to 16 engineer-days per quarter, monthly service reviews and a defined incident response. It excludes new major features, which are quoted separately.')
pagebreak()

# ================= 11. ASSUMPTIONS =================
h1('11. Assumptions, Dependencies and Exclusions')
h2('11.1 Included in the price')
bullets([
    'Discovery, design, build, testing, migration, cutover and hypercare for all three lots as described.',
    'Environment provisioning on infrastructure the society provides, plus deployment automation.',
    'Training: two cohorts per lot for ICT and business users, plus written runbooks.',
    'Six months warranty from cutover, covering defects against the agreed specification.',
])
h2('11.2 Excluded, payable by the society directly')
table(['Item', 'Indicative cost basis'], [
    ['Safaricom USSD shortcode - setup and monthly lease', 'Quoted by the aggregator or Safaricom; typically a setup fee plus a monthly lease'],
    ['USSD per-session charges', 'Billed per session by the aggregator; we design journeys to minimise sessions per transaction'],
    ['Daraja paybill and till fees, and transaction charges', 'Standard M-Pesa tariff'],
    ['Server, database and object storage hosting', 'Either existing society data centre or cloud, at society\'s option'],
    ['Third-party software licences (monitoring, backup, identity)', 'At cost, with our recommendation'],
    ['SMS and WhatsApp message costs', 'Per-message tariff from the gateway provider'],
    ['Hardware and network upgrades', 'If the existing estate cannot meet the non-functional baseline'],
], widths=[78, 87], font=8.5)
h2('11.3 Key assumptions')
bullets([
    'Contract kickoff on %s, with all access and credentials provided within five working days.' % START.strftime('%d %B %Y'),
    'Existing core database is accessible for read-only extraction, and two technical staff are assigned to work alongside our team.',
    'The society holds, or will obtain, all necessary SASRA and data protection approvals for the new architecture.',
    'Scope is as described in section 4; material change triggers a written change request with price and schedule impact.',
    'Prices hold for 90 days from the submission deadline, then re-base against prevailing rates.',
])
pagebreak()

# ================= 12. TEAM =================
h1('12. Team and Resources')
p('The programme is staffed from our own team. No work is subcontracted without written approval from the society.')
table(['Role', 'Allocation', 'Responsibility'], [
    ['Programme Director', '0.3 FTE, whole programme', 'Accountable for delivery, escalation point, chairs steering with the CEO'],
    ['Solution Architect', '1.0 FTE, weeks 1-30', 'Domain boundaries, API contracts, non-functional design, ADRs'],
    ['Business Analyst', '1.0 FTE, weeks 1-24', 'Requirements, process mapping, UAT scripts, stakeholder liaison'],
    ['Senior Backend Engineers (3)', '3.0 FTE, weeks 5-30', 'Domain services, ledger posting, reporting read models'],
    ['Integration Engineer', '1.0 FTE, weeks 1-30', 'Daraja, USSD aggregator, event backbone, notification service'],
    ['Frontend / Channel Engineer', '0.5 FTE, weeks 3-26', 'USSD menus, staff tools, member-facing screens where required'],
    ['QA Engineer', '1.0 FTE, weeks 3-30', 'Test strategy, automation, performance and security test coordination'],
    ['DevOps Engineer', '0.5 FTE, weeks 1-34', 'Environments, CI/CD, monitoring, DR tests, cutover runbooks'],
    ['Support Engineer', '1.0 FTE from week 26', 'Hypercare, incident response, knowledge transfer, transition to steady state'],
], widths=[46, 34, 85], font=8.5)
h2('12.1 Named personnel and references')
p('CVs for the proposed key personnel are attached as Annex B. Two client references of comparable scope are provided in Annex C, with contact details and permission to contact already obtained.')
pagebreak()

# ================= 13. SLA =================
h1('13. Service Levels and Support')
table(['Severity', 'Definition', 'Response', 'Restore or workaround'], [
    ['1 - Critical', 'Core service down, transactions failing, ledger at risk', '15 minutes, 24/7', '4 hours'],
    ['2 - High', 'Major function unavailable, no workaround, significant member impact', '1 hour', '1 business day'],
    ['3 - Medium', 'Function degraded, workaround exists', '4 business hours', '5 business days'],
    ['4 - Low', 'Cosmetic, documentation, minor enhancement request', 'Next business day', 'Scheduled release'],
], widths=[26, 78, 30, 31], font=8.5)
bullets([
    'Uptime target of 99.5% per calendar month for core services, measured at the API gateway, excluding agreed maintenance windows.',
    'Planned maintenance outside 22:00 to 05:00 EAT, notified five working days in advance.',
    'Monthly service review with incident trends, change log and capacity report.',
    'Service credits of 2% of the monthly support fee per 0.5% below target, capped at 20% of the monthly fee.',
])
pagebreak()

# ================= 14. SECURITY =================
h1('14. Security, Data Protection and Compliance')
bullets([
    'Data Protection Act 2019: registered data controller and processor; processing limited to the purposes in this contract; sub-processors named and approved in writing; Kenya data residency.',
    'Access: least privilege, mandatory MFA for production access, no shared accounts, joiner-mover-leaver process for our staff.',
    'Segregation of duties: developers have no standing production access; production changes go through an approved pipeline with two-person review.',
    'Confidentiality: signed NDAs for every team member on the programme; test data anonymised before it leaves the society\'s environment.',
    'Audit: immutable trail of all financial postings and administrative actions, retained seven years, exportable for SASRA and external audit.',
    'Incident response: written plan with notification to the society within 1 hour of a confirmed security incident, and support for any regulatory notification obligation.',
    'Business continuity: documented DR plan, quarterly restore tests, evidence shared with the society.',
    'Secure development: dependency scanning of the software supply chain, secret management, static analysis in CI.',
])
h1('15. Risk Register')
table(['Risk', 'Likelihood', 'Impact', 'Mitigation'], [
    ['Shortcode approval delays push the USSD launch', 'High', 'Medium', 'Submit the application in week 1; run pilot on a test shortcode; hold a fallback launch date'],
    ['Legacy data quality worse than assumed', 'Medium', 'High', 'Profile data in discovery; budgeted three rehearsals; rejects file with business-owner resolution SLA'],
    ['Staff resistance to process change', 'Medium', 'Medium', 'Early involvement of finance and operations; champion network; training before cutover, not after'],
    ['Scope creep during build', 'High', 'Medium', 'Fixed sprint scope, change control board, priced change requests'],
    ['Downtime during cutover', 'Low', 'High', 'Parallel run, rehearsed rollback, cutover on a bank-holiday-style low-volume weekend, war room staffed'],
    ['Key personnel turnover', 'Low', 'High', 'Named deputies for each critical role; knowledge documented continuously, not at the end'],
    ['Regulatory reporting gaps after migration', 'Medium', 'High', 'SASRA returns built as first-class read models and tested against prior-period figures'],
], widths=[62, 24, 18, 61], font=8.5)
pagebreak()

# ================= 16. DECLARATIONS =================
h1('16. Mandatory Requirements, Declarations and Bid Validity')
h2('16.1 Mandatory documents submitted with this tender')
table(['#', 'Document', 'Status'], [
    ['1', 'Certificate of incorporation', 'Attached - Annex D'],
    ['2', 'KRA PIN certificate', 'Attached - Annex D'],
    ['3', 'Valid tax compliance certificate', 'Attached - Annex D'],
    ['4', 'CR12 / particulars of directors', 'Attached - Annex D'],
    ['5', 'Business permit for the current year', 'Attached - Annex D'],
    ['6', 'Company profile and CVs of key personnel', 'Section 3 and Annex B'],
    ['7', 'Client references', 'Annex C'],
    ['8', 'Signed tender declaration and confidentiality undertaking', 'Section 16.2'],
    ['9', 'Confirmation of no conflict of interest', 'Section 16.2'],
], widths=[10, 95, 35], font=8.5)
h2('16.2 Declaration')
p('We, Bonga Nasi Limited, declare that:')
bullets([
    'The information provided in this tender is true and accurate, and we accept liability for any misrepresentation.',
    'We have no conflict of interest, and no employee or board member of Kingdom Sacco Society Limited has any interest in our company.',
    'We have not engaged in corrupt, collusive or anti-competitive conduct in preparing this bid.',
    'Our bid is valid for 90 days from the submission deadline: %s.' % (BID_DATE + timedelta(days=90)).strftime('%d %B %Y'),
    'We accept the payment terms and service levels set out in sections 10 and 13, subject to contract.',
])
p('\n')
table(['', 'Name', 'Signature', 'Date'], [
    ['Authorised signatory', 'Leslie Mwangale, CEO', '', ''],
    ['Witness', '', '', ''],
], widths=[40, 50, 40, 30], font=9, zebra=False)
pagebreak()

# ================= ANNEX A =================
h1('Annex A - Items to Complete Before Submission')
p('This annex is for internal use and should be deleted before the document leaves the office.')
bullets([
    'Insert company registration number, KRA PIN, business permit number and any AGPO or sector registration in section 3.3.',
    'Attach certificates: incorporation, PIN, tax compliance, CR12, business permit (Annex D).',
    'Attach CVs for the nine roles in section 12 as Annex B.',
    'Insert two client reference contacts with permission to contact as Annex C.',
    'Confirm the exact tender reference and the submission deadline from the tender notice, and update the cover and letter of transmittal if our assumed reference KSL/ICT/2026/001 is wrong.',
    'Confirm whether the society requires a bid security, and arrange it if so - not included in the pricing.',
    'Confirm whether VAT is applicable to their procurement, and whether they expect prices VAT-inclusive.',
    'Decide the final price after review: our recommended submission keeps Lot 1 at 12M and holds the 15.1M total. Discounting Lot 1 below 10M removes the parallel-run and second rehearsal provisions and should be declined.',
    'Confirm named key personnel availability for a 34-week programme starting mid-January 2027.',
])

footer_setup()
out = '/workspace/docs/KingdomSacco_ICT_Tender_BongaNasi.docx'
doc.save(out)
print('saved', out)
print('subtotal', SUB, 'vat', VAT, 'total', TOT, 'support', SUPPORT, '+vat', SUPPORT_VAT)
