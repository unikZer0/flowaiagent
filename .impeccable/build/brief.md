# Surface: customer web app (Flow AI Agent)

Scope: frontend/ customer app. First surfaces: Sign in, Get started (connect LINE, Google Drive, AI), Home (live activity with each job's steps), Approvals, Routines, Assistants, plus previews of the LINE messages the owner receives. Mock data first behind one API client; real API per Flow_AI_Workforce_API.yml (demo login already exists).
Mode: Operate.
Audience: a small shop owner with no IT skills (the bar); SME owners; pitch audience on a projector.
Job: connect their own LINE and data without help, see what the AI did step by step, approve changes, keep routines.
Proof: three demos (work now, routine, approval) shown live.
Constraints: English UI, no jargon on screen, honest states, no secrets echoed, WCAG 2.2 AA, legible on a projector.
Craft bar (delegated by user, "simplest for the customer"): Shopify Admin setup guide and LINE Official Account Manager.

## Direction contract

THESIS: The category standard, played straight and executed with care: a calm light app a shop owner trusts on first sight. It refuses the jargon-heavy AI console and the chat-window look; the product reads as "my assistant's work list", not a bot.

OWN-WORLD: Light warm-neutral ground (#F6F5F2) with white work surfaces and 1px hairlines; one ink (#1B1D22); one accent, deep blue (#2B4ACB), for primary actions and the current selection only; semantic green, amber, red always paired with an icon and a word. Inter for everything with Noto Sans Thai fallback for Thai document names; tabular numerals; Lucide icons at one 1.75 stroke. Rounded 10px surfaces, soft offset shadows only on overlays.

STORY: The owner signs in, sees a three-step "Get your assistant ready" guide (LINE, Google Drive, AI), finishes each with a green check, then sends a message in LINE and watches the job appear on Home and tick through plain steps ("Looking in your Drive", "Reading 3 files", "Writing your report") to a link. Approvals ask "Allow this change?" with the exact before/after.

FIRST VIEWPORT: Left rail (Home, Approvals with count, Routines, Assistants, Connections) and top bar with shop name. Until setup is done, Home leads with the setup guide card: progress "1 of 3 done", each step one row with a plain promise and one button. After setup, Home leads with "Happening now": the live job large, its steps as a vertical checklist with the current step animated, and on the right what the owner saw in LINE.

FORM: canon (the category standard), chosen by the user from the roll; seed:fc5bc69c2f1623bd.

FINISH: "unreviewed and undocumented is unfinished; this build ends with the finish review, the verdict, DESIGN.md, and every shipping raster carrying its provenance"
