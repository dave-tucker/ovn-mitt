# CI confidence application — Lean UX foundation

**Status:** Accepted working foundation  
**Last reviewed:** 2026-11-20  
**Scope:** The tracked `e2e` matrix of the upstream `ovn-ci` workflow

This document records the product and UX decisions behind the OVN-Kubernetes CI confidence application. It complements [the technical design draft](test-health-dashboard-design.md). The canvas is a working artifact: update assumptions and hypotheses as experiments produce evidence.

## Evidence labels

- **Project evidence:** established by repository code, project documentation, or inspected CI data.
- **Stakeholder knowledge:** informed project judgment that has not necessarily been validated through user research.
- **Assumption:** a belief that still needs testing.
- **Open question:** a decision or fact that remains unresolved.

## Lean UX Canvas

### 1. Business problem

OVN-Kubernetes E2E CI produces inconsistent outcomes for equivalent revisions. In-lane retries and manual retests can turn instability into apparently green CI, masking flaky tests, infrastructure problems, and pathological execution-time variation.

The reported impact is:

- Maintainers cannot fully trust green CI.
- Contributors waste time on failures unrelated to their changes.
- Contributor progress can hide instability that still needs root-cause remediation.
- Slow and poorly balanced lanes delay PR feedback; some lanes reportedly take about 2 hours 30 minutes.
- Unreliable and slow CI constrains the project's sustainable development velocity.

A dashboard alone does not solve this problem. The application must connect evidence, contributor decisions, and maintainer remediation.

### 2. Business outcomes

#### Stage 1: establish trustworthy measurement

- Cover every lane in the tracked E2E matrix.
- Capture first outcomes, retries, final outcomes, reruns, infrastructure incidents, and durations.
- Make missing or incomplete evidence explicit.
- Establish baselines before setting numeric improvement targets.

#### Stage 2: improve CI health

Primary outcomes:

- Increase retry-free CI success.
- Reduce first-attempt failures concealed by later passes.
- Reduce unnecessary manual retests.
- Reduce p95 time until the E2E matrix is decision-ready.
- Reduce retry and retest compute costs.
- Improve lane balance and test sharding.
- Increase the proportion of instability that reaches tracked remediation.

Supporting measures:

- First-attempt versus final success rate
- Retry-free job and workflow rate
- Manual retests per revision
- p50 and p95 matrix completion time
- Slowest-lane duration
- Spread between lane completion times
- Retry and retest time and compute cost
- Candidates linked to upstream issues
- Post-fix exposure and measured improvement

### 3. Users

#### Primary: PR contributor

**Trigger:** A tracked E2E lane fails, recovers after retries, or remains incomplete on their PR.

**Responsibility:** Choose the next justified action without needing to become an expert in the entire CI system:

- Investigate their change
- Retry
- Wait for complete evidence
- Escalate

#### Secondary: project maintainer

CI health is a shared project-maintainer responsibility rather than a dedicated application role.

**Triggers:**

- New or worsening actionable instability
- A weekly CI Health Report
- Links from PRs and upstream issues
- Periodic health review

**Responsibilities:**

- Review and classify instability.
- Prevent contributor progress from hiding root causes.
- Link or open upstream issues.
- Direct corrective work.
- Track CI-time and sharding opportunities.
- Verify whether fixes produce measured improvement.

### 4. User outcomes and benefits

#### Contributor outcome

> Quickly choose a defensible next action after CI fails, with enough evidence to avoid both wasting time on known instability and dismissing a genuine regression.

The application cannot prove that a PR caused a failure. It can show whether comparable failures occur independently of that PR.

#### Maintainer outcome

> Turn recurring CI instability and performance problems into prioritized, evidence-backed remediation work, then verify whether corrective changes improved CI health.

### 5. Possible solutions

The product is a connected set of experiences, not one generic dashboard.

1. **PR comments**
   - Immediate evidence summary
   - Existing issue link
   - Evidence-qualified next action
   - Link to the application
2. **PR/run evidence view**
   - Matrix status and ingestion completeness
   - Test failures versus infrastructure incidents
   - Attempts, retries, outcomes, and durations
   - Independent historical evidence
3. **Test view**
   - Outcomes by lane, revision, and branch
   - Retry and recurrence history
   - Duration distribution
   - Suggested symptom groupings
   - Existing issue and remediation state
4. **Lane view**
   - Reliability and retry overhead
   - Infrastructure incidents
   - Critical-path duration
   - Test distribution and sharding opportunities
5. **Maintainer instability inbox**
   - New or worsening instability
   - Recurring flakes and infrastructure incidents
   - High-cost retries
   - Critical-path opportunities
   - Items needing an issue or owner
   - Fixes awaiting verification
6. **Guided issue workflow**
   - Search for matching `kind/ci-flake` issues
   - Generate an editable issue draft
   - Submit through the signed-in user's GitHub identity
   - Link the issue to application state
   - Monitor post-fix evidence
7. **Weekly Slack CI Health Report**
   - Post to [the OVN-Kubernetes CI channel](https://cloud-native.slack.com/archives/C08452HR8V6)
   - Send Monday at 12:00 UTC
   - Cover the previous Monday 00:00 UTC through the current Monday 00:00 UTC
   - Keep the message short, delta-oriented, and linked to filtered application views
   - Do not include acknowledgement or assignment controls in the MVP

### 6. Hypotheses

#### Contributor decision hypothesis

We believe contributors will choose justified next actions faster and perform fewer blind retests if PR comments expose independent instability evidence and link to a detailed run view.

#### Remediation hypothesis

We believe retry-free CI reliability will improve if maintainers receive a prioritized, stateful inbox that connects observations to upstream issues and post-fix verification.

#### Performance-health hypothesis

We believe CI waste will decrease if maintainers can identify persistently slow or highly variable tests and investigate hidden retries or other pathological behavior.

#### Feedback-time hypothesis

We believe PR feedback time will decrease if maintainers can identify retry overhead and poorly balanced test distribution, then improve suite sharding and the critical path.

### 7. Riskiest assumption

[ovn-kubernetes/ovn-kubernetes#7349](https://github.com/ovn-kubernetes/ovn-kubernetes/pull/7349) has merged and gives us real JUnit from the tracked E2E jobs. Use the [post-merge seed cohort](ux/real-data-seed.md) to inspect what the reports actually establish, and use synthetic histories and downstream-fork simulation to exercise known edge cases.

The next riskiest assumption is:

> Given realistic structured CI history, can the application organize the evidence well enough to support defensible contributor decisions and surface genuine maintainer actions?

Related risks:

- Users may interpret correlation as causation.
- Contributors may not trust or read recommendations.
- Maintainers may not review another queue.
- Similar error text may not represent the same cause.
- Test identities may drift.
- Duration comparisons may mix incompatible environments.
- Suggested rankings may disagree with maintainer judgment.

### 8. Smallest experiment

Build a self-contained synthetic CI harness with three layers.

#### Generated histories

- Use the upstream E2E matrix.
- Generate GitHub-shaped events and valid JUnit.
- Model PRs, commits, attempts, reruns, retries, failures, infrastructure incidents, and durations.
- Use named deterministic scenarios with optional seeded variation.

#### Checked-in acceptance fixtures

- Generate fixture bundles from scenario definitions.
- Avoid hand-editing XML except for malformed or missing-data cases.

#### Periodic downstream PR validation

- First exercise the real GitHub Actions and Ginkgo/JUnit path with a small executable suite on an isolated downstream PR. Use the full matrix offline; expand the live scope only when validating a matrix-specific issue and the fork owner agrees to the cost.
- Capture the original attempt before rerunning; preserve exact IDs and normalized evidence rather than raw logs.
- Use deliberate commits to exercise changes of tested revision in a separate check from a same-commit workflow rerun.

The first product slice is a **thin evidence explorer** containing a PR/run view, test view, lane view, and provisional maintainer inbox. Contributor-facing recommendations remain out of real PR comments until the evidence presentation and rules have been evaluated.

## Prioritized user tasks

### Contributor

1. Determine whether evidence is complete.
2. Understand why a lane was red.
3. Identify which test failed and whether it recovered.
4. Find independent evidence outside the PR.
5. Understand whether the signal is lane-specific or broad.
6. Find an existing issue.
7. Choose investigate, retry, wait, or escalate.
8. Inspect direct supporting evidence when needed.

### Maintainer

1. Identify new or worsening instability.
2. Classify test, infrastructure, performance, or unresolved problems.
3. Review recurrence, blast radius, contributor impact, and cost.
4. Merge or split suggested symptom groupings.
5. Find or create an upstream issue.
6. Track the item through remediation.
7. Verify fixes using post-change exposure.
8. Identify critical-path and sharding improvements.

## Core workflows

### Contributor flow

```text
PR result/comment
  -> run evidence completeness
  -> current matrix outcome
  -> failure classification
  -> test attempts and recovery
  -> independent historical evidence
  -> existing issue
  -> evidence-qualified next action
  -> detailed proof when needed
```

The PR/run view should answer questions in that order. Aggregate scores must not precede an explanation of the selected PR's evidence.

### Maintainer remediation flow

```text
Slack report / threshold notification / direct visit
  -> filtered inbox
  -> candidate evidence
  -> classification and grouping
  -> existing issue search
  -> editable issue draft
  -> user submits through GitHub
  -> remediation tracking
  -> post-fix monitoring
  -> resolve or reopen
```

Every recommendation that allows a contributor to retry must create or update durable application state so the instability does not disappear when the PR becomes green. Do not automatically open one GitHub issue per observation.

## Maintainer inbox model

Use explainable work queues rather than one opaque health score:

- New or worsening instability
- Recurring test flakes
- Recurring infrastructure incidents
- High retry and retest cost
- Critical-path and sharding opportunities
- Needs upstream issue or owner
- Fix awaiting verification
- Insufficient evidence or needs observation

A test-instability candidate is centered on stable test identity. Preserve lane- and symptom-specific evidence as separate manifestations below it. Infrastructure incidents use a separate identity based on symptoms and affected jobs; never manufacture test failures for tests that did not execute.

## Evidence and analysis principles

- Similarity models suggest symptom groups; they do not establish causality.
- Keep target-branch, other-PR, scheduled, release-branch, and cross-lane populations visibly separate.
- Compare the same test and lane on the target branch first.
- Show why an item is ranked.
- Calibrate ranking weights against maintainer-reviewed cases.
- Prefer explainable queues over one global score.
- Use robust duration measures such as median, percentiles, and median absolute deviation; standard deviation alone is insufficient for skewed durations.
- Never interpret missing historical evidence as proof that a PR caused a failure.
- Never interpret "no failures since the fix" without showing post-fix exposure and sample size.

Recommended evidence tiers:

1. Same test and lane in an independent run on the PR's target branch
2. Same test and lane on other PRs targeting that branch
3. Same test in comparable lanes on the target branch
4. Same test and lane on other maintained branches
5. Broader cross-lane or cross-branch observations as supporting context

## Access model

- All evidence and health data is publicly readable.
- GitHub OAuth supplies user identity.
- Shared application-state mutations require membership in the [`ovn-kubernetes-members`](https://github.com/orgs/ovn-kubernetes/teams/ovn-kubernetes-members) team.
- Actions that touch GitHub use the signed-in user's identity and permissions.
- The application has no additional roles or admin view.
- Project and repository configuration is supplied at deployment time.
- State mutations must be attributed, visible in activity history, and reversible.

## UX work plan

Work through these items in order. Keep each artifact linked from this document and update its status as decisions are validated.

- [x] **[UX-01 — Synthetic scenario corpus](ux/01-synthetic-scenario-corpus.md):** Define deterministic histories covering the important contributor and maintainer cases. *(Five offline scenarios and a live downstream smoke check verified.)*
- [ ] **[UX-02 — Evidence and vocabulary model](ux/02-evidence-model.md):** Define executions, attempts, reruns, recoveries, incidents, completeness, provenance, and stable identities. *(Drafted against the real and synthetic corpora.)*
- [ ] **[UX-03 — Contributor decision model](ux/03-contributor-decision-model.md):** Define recommendation rules, thresholds, uncertainty language, and evidence requirements. *(Offline draft; investigate first accepted for the same-lane comparison example. No PR recommendations enabled.)*
- [ ] **[UX-04 — Remediation state machine](ux/04-remediation-state-machine.md):** Define candidate states, transitions, merge/split behavior, reversibility, and activity history. *(Drafted for maintainer review.)*
- [ ] **[UX-05 — Evidence explorer information architecture](ux/05-evidence-explorer.md):** Map PR/run, test, lane, and inbox views without choosing visual styling or components. *(Read-only draft with walkthrough checkpoints.)*
- [ ] **UX-06 — Contributor task flows:** Detail investigate, retry, wait, and escalate paths, including incomplete and conflicting evidence.
- [ ] **UX-07 — Maintainer task flows:** Detail classify, group, link/create issue, monitor fix, resolve, and reopen paths.
- [ ] **UX-08 — Ranking and grouping calibration plan:** Create maintainer-reviewed cases for queue ordering, NLP suggestions, and confidence wording.
- [ ] **UX-09 — PR comment content design:** Test concise comment variants before enabling real publication.
- [ ] **UX-10 — Weekly Slack report content design:** Define inclusion thresholds, quiet-week behavior, and linked views.
- [ ] **UX-11 — Wireframes:** Produce low-fidelity wireframes only after the preceding models and flows are coherent.
- [ ] **UX-12 — Research and usability plan:** Validate contributor comprehension and maintainer usefulness using synthetic and recorded real histories.

## Current evidence, assumptions, and open questions

### Project evidence

- The repository can replay synthetic job completion and normalized reports without a live GitHub connection.
- It has a JUnit adapter and a simulated GitHub integration path.
- The first production scope is the tracked E2E matrix, not every workflow job.
- Upstream PR #7349 preserves E2E JUnit artifacts but does not itself define the complete recommendation model.

### Stakeholder knowledge

- Retries and retests mask meaningful instability.
- Contributors inspect other PRs and open flake issues when deciding what to do.
- Maintainers are collectively responsible for CI health.
- Overall CI time and poor sharding are material project problems.

### Assumptions to validate

- Contributors will use and understand evidence-qualified recommendations.
- Maintainers will review a stateful inbox and weekly report.
- The normalized evidence will be sufficient for useful recommendations.
- The application can suggest meaningful groupings without implying shared causality.
- GitHub team membership can provide the intended mutation authorization boundary.

### Open questions

- Numeric reliability and performance targets after baselines are established
- Recommendation and notification thresholds
- Exact ranking weights
- OAuth scopes and team-membership lookup behavior
- Minimum post-fix exposure required before resolution
- Slack quiet-week and failure-delivery behavior
