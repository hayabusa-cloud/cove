# Check a world transition

Use a world to describe the facts at a step. Choose a reflexive, transitive `Preorder` for the changes your model permits. For example, if receipts only accumulate, the old set must be a subset of the new one. Readiness that can be revoked needs a [fresh check](resume.md).

For a proposed change from `w` to `next`, distinguish three questions.

- `CheckTransition` tests whether the change is allowed by the order.
- `Force(order, req).MonotoneAt(w, next)` asks whether a fact already true at `w` survives an allowed change. It passes if the change is disallowed or the fact was initially false.
- `CheckInvariantTransition` requires an allowed change and the fact at both endpoints. `CheckForcingTransition` uses a previously constructed `Forcing` for the same test.

These checks concern the supplied worlds. A global law needs an argument over all worlds.

Use [indexed stepping](../README.md#step-indexed-kripke-evidence) for a logical bound. The initial observation costs no credit. Check credit before dispatch, since each resume spends one unit. `ResumeTo` also checks the supplied edge. The owner still acquires fresh facts and enforces deadlines. On completion, pass the actual result to `CheckCompletedRelation`.

```bash
go test -run '^(TestTransitionHelpers|TestRelationWeakeningLaterAndMonotonicity|TestIndexedSuspensionViewResumeToChecksWorldExtension|TestCheckCompletedRelationUsesProvidedValue)$' -v .
```
