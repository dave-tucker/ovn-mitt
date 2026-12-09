# CI confidence

Language for distinguishing what CI did from what the available reports let contributors and maintainers conclude.

## Language

**Workflow run**: A CI run that may have multiple **Run attempts**.

**Run attempt**: One numbered execution of a **Workflow run**. A workflow rerun creates another attempt; it does not change the earlier attempt.

**Lane**: A configured CI job role and its qualifiers, such as E2E target, gateway mode, and IP family. A job is one realization of a lane in a **Run attempt**.
_Avoid_: Matrix index as lane identity

**Suite invocation**: One execution of a test suite within a job, possibly restricted to a particular selection of specs. Two invocations of the same suite may have different scopes.

**Spec execution**: One reported execution of a named test in a **Suite invocation**, with or without a **Retry marker**. It is not the same thing as a job or a workflow conclusion.

**Retry marker**: Positive report evidence of a failed in-job attempt followed by retry. Its absence says nothing about whether the spec passed on the first try.
_Avoid_: Workflow rerun

**Observed recovery**: A **Spec execution** with a final pass and at least one **Retry marker**. A pass in a subsequent **Run attempt** is a separate observation, not an observed recovery in the earlier report.

**Exposure**: A comparable, observed **Spec execution** in the population and time window being examined. A job without a report is not exposure for a named spec.

**Incident candidate**: A set of job-level symptoms worth investigating as possible shared infrastructure trouble. Neither a failed job nor a shared symptom proves a common cause.
