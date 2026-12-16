---
version: 1
slug: "frontend"
primary_target: "frontend"
related_targets: []
---

# Surface: customer web app (Flow AI Agent)

Scope: frontend/ customer app. First surfaces: Sign in, Chat (primary work entry), Activity (job progress), Connections (LINE, Google Drive, AI), Approvals, Brief, and business AI setup. Mock data first behind one API client; real API per Flow_AI_Workforce_API.yml (demo login already exists).
Mode: Operate.
Audience: a small shop owner with no IT skills (the bar); SME owners; pitch audience on a projector.
Job: send a business request from one familiar chat surface, connect their own LINE and data without help, see progress, approve changes, and schedule recurring work.
Proof: three demos (work now, routine, approval) shown live.
Constraints: Thai UI, no jargon on screen, honest states, no secrets echoed, WCAG 2.2 AA, legible on a projector.
Craft bar (delegated by user, "simplest for the customer"): Shopify Admin setup guide and LINE Official Account Manager.

## Direction contract

THESIS: Gemini-like chat is the front door: one spacious prompt field for asking or assigning business work, with the rest of the product one icon away. It refuses the crowded admin-console layout and the shop-specific "helper" framing.

OWN-WORLD: Gemini-inspired light layout with restrained Liquid Glass, using AA&CC colors. Warm light ground (#F6F5F4) with faint yellow/slate ambient color; translucent frosted material only on the rail, sign-in panel and key work cards, with fine light edges and soft depth. Keep dense copy and controls crisp and high contrast. Use dark ink, AA&CC yellow for primary and selected states, slate secondary text. Do not use Google's Gemini logo or wordmark; use the neutral Workflow product mark. Semantic green, amber, red paired with an icon and a Thai word. Inter with Noto Sans Thai fallback; tabular numerals; Lucide icons at one 1.75 stroke. Rounded 14–16px major surfaces.

STORY: The business user opens directly into Chat, asks a question or describes work in plain language, and follows suggested requests if they need a starting point. They then see the work in Activity, review exact proposed changes in Approvals, and manage recurring work in Brief. Setup and connections stay available from the collapsible navigation rail.

FIRST VIEWPORT: A narrow floating icon rail on the left with a control to expand it, a short Thai greeting above a wide frosted composer, and three example requests below. AA&CC yellow marks the send action and the active rail item. The mobile bottom bar offers Chat, Activity, Approvals, Brief, and More. Overview sits in the desktop rail and the mobile More sheet.

FORM: canon (the category standard), chosen by the user from the roll; seed:fc5bc69c2f1623bd.

FINISH: "unreviewed and undocumented is unfinished; this build ends with the finish review, the verdict, DESIGN.md, and every shipping raster carrying its provenance"
