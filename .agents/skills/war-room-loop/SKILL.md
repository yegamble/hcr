---
name: war-room-loop
description: Run a bounded review, implementation, and verification loop for a requested Open Door NYC change.
---

# War-room implementation loop

Use only when the user requests implementation or asks to run the loop. Default to three iterations; honor a smaller or larger explicit bound when reasonable. Keep every change within the request. Commit or push only when the user asks. Do not force-push, include unrelated changes, or infer permission for deployment.

Read [AGENTS.md](../../../AGENTS.md), the [review protocol](../../war-room/protocol.md), and the invocation's requested scope and iteration bound. Paths in backticks are relative to the repository root. Read `web/AGENTS.md` before changing the frontend.

At each iteration, inspect current changes and ledger items, convene the smallest useful set of specialists, rule on findings, implement the highest-value in-scope fixes, then run relevant repository checks. Prefer narrow, non-overlapping task delegation and reuse existing agents. Normally use no more than two review specialists plus the chair; use three only for cross-domain work. Do not keep a permanent full panel active.

Use the QA/adversary seat after implementation to probe the changed behavior. Do not let a reviewer edit during review. Treat `scripts/check.sh` as the gate; never weaken tests, lint or the publication rule to force a pass. A change to who can see a listing needs a Go test that fails without it. Keep evidence tiers distinct: Go unit tests do not establish database behavior, static web checks do not establish browser behavior, and nothing here establishes legal compliance. Report incomplete checks clearly. Stop at the iteration bound with open findings summarized rather than claiming completion.

Preserve the invariants: publication eligibility lives only in `publication.Evaluate` and is applied to search, listing pages and any alert or feed; no single verified flag; only a manager's explicit confirmation sets the confirmation time; expiry is checked when serving; private evidence is never public; labels never say "inspected" or imply HCR endorsement; fixtures stay fictional. Legal items are deferred to a New York real-estate lawyer.
