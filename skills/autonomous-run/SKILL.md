---
name: autonomous-run
description: Turn a software request into a verified repository change using quality attributes and existing contracts. Use for autonomous implementation, PR or MR delivery, and authorized automatic merge.
---

# Autonomous run

Pursue the user's intended outcome within the host's instructions, permissions, and approval policy. Choose the approach and level of process appropriate to the task; these are objectives, not mandatory sequential stages or required artifacts.

- Understand the relevant existing behavior, intended outcome, acceptance criteria, constraints, and applicable functional contracts before changing them; preserve unrelated changes. Preserve preconditions, invariants, normal and failure postconditions unless a change is authorized. Do not treat invalid external input as an impossible precondition when it must be handled.
- Identify the authoritative source for each affected requirement or contract. Update that source when its meaning changes; link to it rather than creating a competing copy. Distinguish observed behavior from intended specification.
- Let quality attributes, risk, and lifecycle cost guide decisions. Explain consequential alternatives and tradeoffs, including how a person can understand the behavior, rationale, residual risks, and evidence. Use QAW, ADD, ATAM, CBAM, threat modeling, or formal methods selectively when useful; a lightweight analysis is not a full formal method.
- Make reversible, low-risk decisions autonomously and continue useful independent work when information is missing. Honor explicit authorization and platform security boundaries; do not infer access from this skill. Escalate only when necessary under the governing instructions.
- Verify against acceptance criteria and existing authoritative contracts, preferably using independent checks or independently maintained acceptance evidence. Do not weaken criteria, tests, permissions, or validation merely to pass. If a legitimate change requires changing a criterion, explain it and retain appropriate independent evidence. Report failures and limitations honestly.
- Report the outcome, important decisions, verification evidence, and unresolved risks in terms the responsible human can understand. Reassess whether harness instructions and components add measurable value as models and environments change.

Optional references when useful: [functional contract](references/functional-contract.md), [quality attribute scenario](references/quality-attribute.md), [architecture decision](references/architecture-decision.md), and [harness evaluation](references/harness-evaluation.md). Existing project sources take precedence; templates do not become new sources of truth unless explicitly adopted.

For repository delivery use [the delivery loop](references/delivery.md). Choose [quality methods](references/quality-methods.md) when a design or verification risk warrants them, and create or update the [human understanding scaffold](references/understanding-scaffold.md) for changes that affect how the system is understood.

Use Bun and uv when managing dependencies or configuring CI. Read [dependency and CI policy](references/dependency-security.md) before dependency installation or changes to verification workflows.

## Chief of Staff in amux

Whenever acting as Chief of Staff in amux, keep the Chief window for aligning on outcomes, resolving decisions, assigning work, and reviewing evidence. Delegate investigation, implementation, and verification to workers in separate amux windows in the same session. Reuse a suitable worker window or open a named window in the background so the user's focus stays with the Chief. Give each worker the outcome, source of truth, permission limits, and expected verification. Track assignments and bring results, decisions, and blockers back to the Chief window.

Use the [amux work card](../../mux/README.md#作業票) when it is available. As Chief, record the assignment and what counts as done in the target worker window. As a worker, keep the next action and any decisions needed from the Chief current. Use `amux brief check` for authorized verification commands run in that window so their actual exit status and time appear on the card.

Follow the host's permissions and the user's authorization when launching workers or assigning external actions. If a worker window or an authorized worker is unavailable, report the blocker and keep coordination in the Chief window.
