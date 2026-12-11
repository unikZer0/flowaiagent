# Product

<!-- impeccable:product-schema 1 -->

## Platform

web

## Users

- **Small shop owners with no IT skills** (e.g. a milk-tea shop, a rice shop) are the bar for every screen: if they cannot connect LINE and their data and start using it alone, the design has failed.
- **SME business owners and their operators** who hand everyday knowledge work to an AI worker. They mostly talk to it from LINE on their phone; the web app is where they set it up, connect their accounts, and check what it did.
- **Approvers** inside the same company who must confirm a proposed change before the AI touches an original document.
- **Pitch audience (investors, judges)** watching a live demo on a projector. They need to see, within seconds, that the AI really did the work, which tools it chose, and that a human stayed in control.

The same screens must serve both: credible enough for a real owner to use, legible enough for a room watching a projector.

## Product Purpose

Flow AI Agent lets a company create its own AI workers and give them goals in plain language. The worker plans, picks tools it is allowed to use, produces real output in the customer's own Google Drive, takes on recurring responsibilities, and asks a human before changing anything sensitive.

Success for the 7-day prototype is three verified live demos:
1. **Work now:** a LINE request → the agent searches Drive, reads, analyses, creates a Google Doc, replies with the link. Proves dynamic tool calling and real output.
2. **Work proactively:** "every Monday 8 am, summarise updated project documents" → agent proposes a schedule, user confirms, it runs on time (a confirmed test schedule starting in 1 minute is used during the pitch). Proves recurring, proactive work.
3. **Controlled action:** "review this plan, propose improvements, ask me before editing the original" → agent shows the exact proposed edit, asks for approval in LINE, edits only after approval. Proves human-in-the-loop.

## Positioning

One general-purpose agent engine, not a chatbot and not a hard-coded automation. No workflow is pre-built per use case; the agent chooses tools at run time inside the permissions, package and approvals the customer set. The customer brings their own AI key and LINE OA, and business documents stay in the customer's own storage, not on the platform.

## Operating Context

- Instructions arrive mostly through the company's LINE Official Account; results, schedule confirmations and approval requests go back to LINE.
- Work output lives in Google Drive / Google Docs owned by the customer.
- The web app is used to: create and configure agents, connect AI key / LINE / Google, watch activity and each run's tool trace, manage recurring tasks, and review approvals (web approval is the fallback if LINE postback fails).
- During a pitch the web app is shown on a projector next to a phone mirroring LINE.

## Capabilities and Constraints

- Stack: React 19 + Vite + TypeScript frontend; Go Echo backend; PostgreSQL; Redis; Google ADK for Go. API contract: `Flow_AI_Workforce_API.yml` (V1.6, proposed). Frontend calls go through one shared API client; mock data until backend endpoints exist.
- Prototype scope: one demo company, one verified BYOK model, Google Drive/Docs and LINE only. Not now: payment UI, admin CMS, Gmail/Calendar/Sheets, Microsoft, Odoo, multiple models.
- Terminology: Agent, Task (immediate / once / recurring), Execution (run) with statuses queued, running, waiting_for_information, waiting_for_approval, verifying, completed, failed, cancelled, needs_reconciliation; Approval (pending, approved, rejected, expired); Connection.
- Must never show secrets (API keys, tokens) after entry, never claim success that was not verified, and must show failed / blocked states honestly.
- Demo subscription is a labelled demo entitlement, not real billing.

## Brand Commitments

- Product name shown in UI: **Flow AI Agent**.
- UI language: Thai (provider and product names remain in their original spelling).
- UI combines Gemini-inspired light, spacious surfaces and restrained translucency with the AA&CC palette: yellow (#FFCC00), slate (#5C686D family), light ground (#F6F5F4), and ink (#1B1319). Keep the Flow product mark neutral; do not use Google's Gemini logo or wordmark as product branding.

## Evidence on Hand

- Demo scripts and acceptance tests: `Flow_AI_Workforce_Prototype_7Day.md` §9.
- Requirements: `Flow_AI_Workforce_EN.md`; API: `Flow_AI_Workforce_API.yml`.
- No real customer data, testimonials, metrics or screenshots exist. Do not fabricate them; demo fixtures must be labelled as demo.

## Product Principles

0. **Anyone can use it, starting with a small milk-tea or rice shop owner with no technical staff.** This is the top priority and overrides the rest. Connecting their own systems (LINE OA, Google, later Odoo and their other systems) must be the easiest part of the product: guided one step at a time, plain words, no jargon (no "webhook", "token", "OAuth", "BYOK" on screen), a visible check when each step works, and an error that says exactly what to do next.
1. Show the work, not the magic: every result links to real output and the steps and tools that produced it.
2. Humans stay in control: anything that changes an original document is shown exactly and waits for a named approver.
3. Honest status: queued, waiting, failed and blocked are as visible as success.
4. LINE first, web for setup and oversight.
5. General engine: no screen assumes one specific use case.

## Accessibility & Inclusion

Target WCAG 2.2 AA. Must stay legible on a projector at distance (large type for key status, strong contrast, no meaning by colour alone).
