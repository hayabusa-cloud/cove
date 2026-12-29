# Resume a pending operation

Use [step](../step/step.go) to carry context with an operation. `Start` accepts a `kont.Cont`, `StartExpr` a `kont.Expr` and `Observe` an existing suspension. Keep the returned result when `Completed()` is true, even for a zero or nil result. A typed nil inside an interface retains its dynamic type.

## Before dispatch

1. Keep one owner. `WithContext` replaces the context and `MapContext` projects it. Neither creates a new right to resume. `Ask()` returns the context. `Extract()` returns the same suspension, so consuming it also consumes the view’s claim.
2. Check fresh facts. `PendingIf(req)` skips a valid predicate on completion. False on a pending operation leaves it untouched. Use [admission](requirements.md#waiting-and-final-refusal) when the owner must distinguish waiting from stopping.
3. Keep the facts valid through dispatch, including callback reentry. For a wait, register for relevant changes under the same protection or recheck after registering. In the [event example](../temporal_example_test.go), the owner filters by generation before updating `tempo.Both`.
4. Call `Resume(reply)` once with the matching reply. Keep only the returned successor. `ResumeWith(reply, evolve)` calls the required, total mapper after advancing, even on completion. See the [two lookups](../step/example_test.go).

## Refresh and answer

After correlating an event, `state, pending = cove.RefreshAfter(state, event, pending)` steps a pure history once and puts the new observation on the same pending claim. Both concrete types survive. An ordinary `cove.View` works too. Keep the returned pair together.

Use `op, ok := step.Match[lookup](pending)` to inspect a typed operation without consuming it. For an immediate local answer, pass a pure command to [step.Answer](../step/example_test.go). On completion or an operation type mismatch, it skips the command and returns the original carrier. A match runs the command before claiming the continuation. Keep exclusive ownership throughout. A successful answer can expose another operation.

Supply the reply expected where the computation suspended. For example, `kont.ThrowError[E, T]` and `kont.ExprThrowError[E, T]` both expose `kont.Throw[E]`, which omits `T`. The command must return a `kont.Resumed` carrying a value of type `T`. See [two throw sites with the same final result type](../step/answer_test.go).

With a `step.View`, a panic in the reply command leaves the suspension pending. If `Resume` panics on a wrong reply, it has already claimed the suspension. Never retry that handle.

For a wrapper `S` embedding `step.View`, implement `WithContext(C) S` for refresh and `Resume(kont.Resumed) (A, S)` for reply delivery. The embedded methods return a plain view, so they cannot preserve the wrapper. See how the [wrapper test](../step/answer_test.go) satisfies `step.Resumable[S, A]` and keeps a reply count across steps.

## A reply is already available

`result, next, resumed := step.ResumeIf(fresh, pending, allowed, reply)` checks delivery against `fresh`. It preserves the context carried by the handle. If refused, keep `next` and the reply together. On success, use `next.Completed()` for a view or `next == nil` for a raw suspension. The successor has the same concrete type as the handle.

Use `result, next, d := step.ResumeWhen(fresh, pending, admit, reply)` when permission also depends on the typed reply. The check receives `cove.Observe(fresh, reply)`. In the [byte count example](../step/example_test.go), the handle carries a request ID, the fresh context is a byte budget, the reply is a string and the computation returns an integer.

Only `Permit` delivers. On `Hold`, retain the handle and reply. On `Reject`, the owner still has to settle any work and dispose of the pending claim safely.

Supply a pending handle. Go evaluates the reply argument before checking permission. Do guarded work separately. A [bounded frontier](worlds.md) supports `step.Match` for observation and requires `ResumeTo` with an explicit successor world for delivery.

## Dispatch and ownership

Pass a pending view to `takt.AdvanceSuspension`. When `iox.IsProgress(err)` is true, dispatch consumed the claim. Keep the result and returned successor, even on `iox.ErrMore`. This includes wrapped errors. If an error matches both `ErrWouldBlock` and `ErrMore`, blocking takes precedence. Blocking and ordinary failure return the original pending view.

Pass the underlying suspension and matching endpoint to `sess.Advance`. Only a nil error consumes the claim. Any error leaves the original suspension pending.

Both dispatchers can act before resumption. On `iox.ErrWouldBlock`, keep the returned handle and recheck before retrying. A dispatcher that wrote two bytes of `ping` must retain its offset and offer only `ng` next time. Track acceptance separately from the retry status.

After acceptance, retain the receipt and follow its completion and release contract. Never submit accepted data again. `Discard` consumes the continuation. It does not cancel external work or establish safe reuse. If cleanup touches borrowed storage, wait for its release before running cleanup.

```bash
go test -timeout=120s -run '^(Example|TestTemporal|TestResume|TestRefusal|TestPending|TestAnswer|TestRefreshAfter)' -v . ./step
```
