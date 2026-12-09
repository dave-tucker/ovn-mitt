# UX-04 — Remediation state

**Status:** Draft for maintainer review. The evidence explorer starts read-only. This document does not authorize mutations, GitHub issue writes, or notifications.

A candidate is application state that links immutable observations, not a diagnosis. Classify it as test instability, possible infrastructure incident, performance, or unclear. Store class separately from status, lane manifestations, owner, and linked GitHub issue. The same outcome may be referenced by multiple candidate types without adding another execution to history.

| From | Action and required context | To |
| --- | --- | --- |
| New / reopened | Classify, leave a short rationale, pick evidence to examine | Investigating |
| Investigating | Link an issue or record why the candidate is handled without one | Tracking |
| Tracking | Record the fix/change and a comparable post-change population to observe | Monitoring |
| Monitoring | Record exposure and coverage, and explain why the evidence supports closure | Resolved |
| Resolved | New relevant observation, insufficient coverage, or corrected classification; record why | Investigating |
| Any open state | Record a duplicate or non-actionable rationale; preserve links and evidence | Archived |
| Archived | Restore with a reason | Previous open state |

Linking an issue is distinct from creating one. An issue can close without the candidate resolving. A passing rerun or three post-fix passes can add evidence, but neither automatically resolves a candidate. In the first slice, the UI shows what transition would be available and why, without calling GitHub or storing shared changes.

## Grouping and audit

- A test instability candidate can aggregate compatible observations but keeps lane, invocation, revision confidence, and symptom separately inspectable. A suspected infrastructure incident starts from job-level symptoms; no synthetic test failures are added.
- Merging or splitting candidates changes membership, not execution facts. Preview the affected evidence and linked issues; record the actor, reason, previous membership, and new membership. Keep redirects for merged entries. A split does not automatically choose which resulting candidate owns a GitHub issue or assign that issue twice.
- Undo is a new attributed action, not deletion of history. Require the current candidate version to match the version reviewed before applying an undo; stale edits show the intervening activity instead of overwriting it.
- Anyone can view evidence. Shared mutations are gated by the approved GitHub team; GitHub writes use the signed-in user’s permissions. Do not post a draft automatically. Retry suggestions stay off until the supporting observation can be retained as durable state even if the PR goes green.

## Walkthrough for review

Use the longitudinal fixture to compare the recurring spec recovery with the two report-free provisioning symptoms. Ask a maintainer to classify both, then review whether three comparable post-change executions justify keeping the first candidate in Monitoring or moving it to Resolved. Observe what else they require—particularly a named owner or GitHub issue, branch coverage, and what would prompt reopening. Keep thresholds unset until that exercise is done.
