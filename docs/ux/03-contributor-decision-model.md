# UX-03 — Contributor decision model

**Status:** Offline evaluation draft. The first product slice is the evidence explorer. Do not publish these recommendations in real PR comments before evaluation or before retry recommendations can update durable maintainer state.

Use the [evidence model](02-evidence-model.md): describe the selected attempt first, show directly comparable history with source links, then say what is and is not known. A recommendation is a suggested action, not a cause attribution or a command sent to CI.

| When the evidence shows… | Prototype response | Guardrail |
| --- | --- | --- |
| Relevant job still running, or report visibility is still being checked | **Wait for evidence.** Show which job or scan is outstanding. | A cancelled job or old terminal attempt is not necessarily still waiting; say “no report observed” if no next scan is known. |
| Current final failure in a named spec, no directly comparable independent evidence | **Investigate the failure.** Link to the invocation and exact attempt. | No matching evidence in a short or incomplete history does not mean the PR introduced the failure. |
| Current final failure plus matching recoveries on other PRs, with tested revisions or failure comparability unverified | **Investigate first.** Show the matching recoveries and what is not verified. | Two matches on a displayed test/lane are not enough to recommend another workflow run. A later pass in the same run is not independent evidence either. |
| Several jobs show a consistent job-level symptom without named spec failures | **Investigate / escalate a possible CI incident**, with affected job links. | Do not claim a shared cause. Cancellation or missing artifacts alone are not symptoms. |
| Green job with an observed recovery | **No contributor retry needed.** Surface the recovery as an observation for maintainer review. | Do not call the workflow failed or silently discard positive retry evidence. |
| Incomplete or conflicting evidence with no action justified | **No recommendation yet.** Show the known outcomes and gaps. | Don't substitute a generic “retry” or send traffic to maintainers by default. |

## What to evaluate next

Replay UX-01 before asking contributors to interpret recorded histories. For each case, ask for their next action, what evidence drove it, and what evidence would change it. Include a comparable target-branch recovery, a superficially similar failure on a different lane, an old terminal run with no report, and a late artifact that changes what can be said. Record mistaken cause attributions and blind retries as failures of the design, even when the button label was understood.

### First real review example

PR [#7461](https://github.com/ovn-kubernetes/ovn-kubernetes/pull/7461) has a final failure with a retry marker in the [shared-gateway IPv6 report](https://github.com/ovn-kubernetes/ovn-kubernetes/actions/runs/47084777869/artifacts/15712411578). The same full External Gateway spec name and invocation appears with a final pass and retry marker in the shared-gateway reports from [#7245](https://github.com/ovn-kubernetes/ovn-kubernetes/actions/runs/46976566287/artifacts/15658574602) and [#7457](https://github.com/ovn-kubernetes/ovn-kubernetes/actions/runs/46971557213/artifacts/15659360791). The [local-gateway report](https://github.com/ovn-kubernetes/ovn-kubernetes/actions/runs/47084777869/artifacts/15712165133) on #7461 also has an observed recovery for the same test name; it belongs to a different lane and is not independent evidence. Start by asking whether the same-lane evidence is enough to suggest one retry, and what else a contributor would want to see. **Accepted prototype response: Investigate first.** Show the two same-label recoveries as context, exclude the local-gateway report from independent same-lane comparisons, and do not offer another workflow run based on those matches alone. These are retrospectively captured observations, not proof of the exact tested revisions, identical failure causes, or what was visible at the original decision time.

The threshold for “enough independent evidence,” the maximum age of a comparison, and automatic versus manual escalation are not established by the first real corpus. Treat them as calibration decisions, not constants inferred from an artifact-selected sample. Keep automatic retry suggestions and comment rollout disabled until examples with stronger evidence have been reviewed with contributors and maintainers and the application can retain durable follow-up state.
