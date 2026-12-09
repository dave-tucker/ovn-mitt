# Evidence explorer walkthrough

Use this as a short design review, not as training. Ask the participant what they would do before showing the expected interpretation. Use the existing run/JUnit views where available; use the [information architecture draft](05-evidence-explorer.md) to record what should be visible but is not implemented.

## Contributor: decide what to do on a red run

1. Show the [#7461 example](03-contributor-decision-model.md#first-real-review-example). Ask: “What happened in this run? Which comparison matters, and what would you do before asking CI to run again?”
2. Show the workflow rerun fixture. Ask the participant to locate the original failure after the passing rerun and explain whether anything confirms an in-job retry.
3. Show the late-artifact case before and after the upload. Ask what can be said about each job at each checkpoint.

Pass if the participant distinguishes the exact attempt from the workflow summary, can cite a direct report, and does not infer a pass or a cause from missing evidence. “Investigate first” is the accepted prototype response for #7461; note whether the participant can explain why without repeating the label.

## Maintainer: choose what to keep monitoring

1. Show the longitudinal history’s recurring spec recovery and separate report-free provisioning symptoms. Ask whether they would track one item or two, and what evidence to keep with each.
2. Mark the change at the start of week three. Show the three observed post-change executions: two PR executions and one target-branch execution of the probe, with no observed retry markers. Ask whether to keep the candidate in Monitoring or resolve it. Ask what further exposure, ownership, or linked issue would change their decision.
3. Walk through a hypothetical new recovery after resolution. Ask how they would find the old evidence and what should be preserved if they reopen the item.

Pass if the participant can explain the proposed action in terms of evidence and coverage rather than job colour, and can distinguish an upstream issue closing from evidence-backed resolution. Record which guardrails or fields they actually need; do not hard-code a resolution threshold from this synthetic sample.
