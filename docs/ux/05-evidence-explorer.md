# UX-05 — Evidence explorer information architecture

**Status:** Read-only design draft. Defer layout and component choices until contributor and maintainer walkthroughs. Reuse the existing run and artifact views; the paths below describe concepts, not a promised URL contract.

| View | Primary question | Contents in reading order |
| --- | --- | --- |
| PR and run | What happened on this attempt, and which evidence is missing? | Selected run/attempt and CI conclusion; report availability; job outcomes; named test failures/recoveries; invocation and artifact links; separate attempts and directly comparable history. |
| Test | Is this the same test in a comparable context? | Exact name and suite; lane and invocation filters; evidence by revision confidence and trigger; reported outcomes, retries, duration and coverage; linked candidate if any. |
| Lane | What changed in this job configuration? | Workflow and exact qualifiers; report availability; matrix/jobs and attempts; suite times versus job wall time; evidence by test and symptom. Do not treat matrix index as a global identity. |
| Provisional maintainer inbox | Which observations need a human review? | Evidence-backed items with class, separate state, links and missing evidence. Use explainable filters before ranking; no opaque score, issue creation, or notifications in this slice. |

Keep source links accessible from each card or row. Carry selected attempt, lane, and invocation across navigation. If a stable test or lane link cannot be justified, navigate to the scoped run evidence instead of connecting histories by display text alone. A terminal job without a report is not a test result; an Actions head SHA must not be labeled the tested revision. The selected attempt and exact job links should remain usable when historical source artifacts expire or disappear.

## Review checkpoints

Use the [contributor and maintainer walkthrough](evidence-explorer-review.md) before promoting these drafts to implementation requirements.

- **Contributor:** Use the late-artifact and rerun fixtures to find what the failed first attempt established, without confusing an unavailable report with a pass. In the real #7461 example, show the comparable-history context and keep **Investigate first** as the offline evaluation response; no live recommendation or retry action.
- **Maintainer:** Use the longitudinal fixture to distinguish repeated test recoveries from two report-free job failures. Inspect the number of observed post-change exposures and decide what would justify closing or reopening a candidate.
- **Scale:** Use the full matrix to find the long-running suite, the recovered test, and the reporting gap without mistaking lane count for report coverage.

The review artifact can use the corpus with synthetic users and public/read-only data. Test whether people distinguish reports, lanes, and attempts before adding sorting heuristics or trust badges. Shared mutations, GitHub OAuth/issue permissions, and live communication channels require a separate rollout decision.
