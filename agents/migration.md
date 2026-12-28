# Migrating from v0.2.1

The root package handles observations, predicates, commands and decisions. Import `code.hybscloud.com/cove/expr` for Boolean trees, `code.hybscloud.com/cove/step` for suspensions and `code.hybscloud.com/cove/world` for logical bounds. Use `code.hybscloud.com/kont` directly for bare computations.

## Audit defaults first

**`cove.Need(ctx, nil)` still compiles and now panics.** A nil predicate and an unset expression used to grant permission. Resolve omission at setup. Choose `cove.OrDefault(r, cove.True[C]())` only for intentionally unrestricted access. Choose `expr.OrDefault(e, expr.True[C]())` or `expr.OrDefault(e, expr.False[C]())` for optional trees. Use `e.IsZero()` first if absence has its own meaning.

A missing required function, predicate or expression is invalid. Constructors check operands even behind short circuits. Empty `All` still passes and empty `Any` fails. A nil slice expanded with `...` is empty. A slice containing a nil predicate is invalid. Supply a name to `Require`.

Build `e.Predicate()` or `expr.Compile(e)` and named rules once when registering a callback. If the owner checks liveness after each callback, keep those checks between calls.

## Replace calls

| Previous spelling | Current spelling |
|---|---|
| `Ambient`, `Focus`, `World` | Keep these names in `cove`. They distinguish context, value and context under a preorder. All three accept every Go type. |
| `Need(c, r)`, `Run(v, f)` | Keep both calls with non-nil functions. For direct calls `r(c)` and `f(v)`, bind arguments first if evaluation order matters. |
| Named `Req` and `Cmd` functions | Function aliases. A Boolean `Cmd[C, A, bool]` and `Req[View[C, A]]` are identical, including in slices. Remove duplicate type-switch cases. |
| `ExtractCmd` | Keep `cove.ExtractCmd`. Both `cove.Compose(g, cove.ExtractCmd)` and `cove.Compose(cove.ExtractCmd, f)` infer its types. |
| `Rule.Match(c)`, `Rule.Req()` | Keep `rule.Match(c)` and `rule.Req()`. Both panic on a missing check. Use `CheckRule` for diagnostics. |
| `PullbackRule[Old, New]`, `PullbackChecked[Old, New, A]`, `PullbackGuarded[Old, New, A]` | Let Go infer the types or put the new context first, as in `cove.PullbackRule[New, Old](rule, project)`. Keep `A` last. |
| `ReqExpr`, `ExprAtom`, `ExprAll` and related constructors | `expr.Req`, `expr.Atom`, `expr.All`, `expr.Any`, `expr.Not`, `expr.True`, `expr.False`, `expr.Pullback` |
| `NeedExpr(c, e)`, `ReifyReq(r)`, `ReflectReq(e)` | `e.Eval(c)`, `expr.Atom(r)`, `e.Predicate()` |
| Expression variants of rules, checked values and forcing | Inspect or project the tree first. Use `cove.Require(name, e.Predicate())`, `cove.Guard(e.Predicate(), value)`, `cove.GuardRule(rule, value)` or `world.Force(order, e.Predicate())`. Keep the original tree for later inspection. |
| `Step`, `StepExpr`, `Reify`, `Reflect`, `StepIndex`, `Operation`, `Resumed` | Use the corresponding `kont` name. See the [bridge example](../bridge_test.go) for both computation and predicate conversions. |

## Check a suspension

In v0.2.1, `CheckSuspension(c, s, r)` and `CheckSuspensionExpr(c, s, e)` tested the context even when `s == nil`. Choose the check that matches the caller's question.

- To preserve the old verdict, call `r(c)` or `e.Eval(c)`. To preserve the result pair, return `step.Observe(c, s), true` on success and a zero view with `false` on refusal. The owner keeps any pending suspension on refusal.
- To guard dispatch, keep `v := step.Observe(c, s)` and call `v.PendingIf(r)`. For a tree, prepare `r := e.Predicate()` once at setup. A completed view skips the predicate and returns false. Check `v.Completed()` before considering a retry.

| Previous spelling | Current spelling |
|---|---|
| `SuspensionView`, `ObserveSuspension`, `StepWith`, `StepExprWith` | `step.View`, `step.Observe`, `step.Start`, `step.StartExpr` |
| `v.Extract()` on a suspension view | Keep `v.Extract()` on `step.View`. It returns the shared suspension or nil on completion. |
| `MapContextSuspension`, `WithContextSuspension`, `ResumeWith(reply, nil)` | `step.MapContext`, `v.WithContext(ctx)`, `v.Resume(reply)`. A nil mapper now panics before claiming. |

## Migrate indexed views

| Previous spelling | Current spelling |
|---|---|
| `DiscreteWorlds`, `TotalWorlds` | `world.Discrete`, `world.Total` |
| `p.Extends(a, b)`, `Extends(p, a, b)` | Use `p.Extends(a, b)` or `p(a, b)` on a `world.Preorder`. |
| `f.Req()` on a forcing | Keep `f.Req()` on `world.Forcing` to get the stored predicate. Use `f.Holds(w)` for a single check. |
| `Transition[C]` | Use `world.Transition[C]` with the same `Before` and `After` fields. |
| `CheckTransition`, `CheckForcingTransition`, `CheckInvariantTransition` | Pass `edge.Before, edge.After` to `p.Extends`, `f.HoldsAcross` or `world.Force(p, req).HoldsAcross`, respectively. |
| `IndexedView`, `ObserveIndexed(w, n, value)` | Use `v := world.ObserveIndexed(w, n, value)`. Its type `world.IndexedView[C, A]` aliases `cove.View[world.Point[C], A]`. Read `v.Ask().World` and `v.Ask().Index`. |
| `Indexed[C, A]`, `Relate(p, hold)` | Change `hold` to accept a single `world.IndexedView[C, A]` and return `bool`. Pass it to `world.Relate(p, hold)`. |
| `r.Holds(w, n, value)`, `r.MonotoneAt(w, after, n, value)`, `r.WeakensAt(w, n, to, value)` | Pass the indexed view `v` to `r.Holds(v)`, `r.MonotoneAt(v, after)` or `r.WeakensAt(v, to)`. |
| `CheckRelation(v, r)`, `WeakenIndexedView(v, to)` | Use `r.Holds(v)` and `next, ok := world.WeakenView(v, to)`. An increase returns a zero view and false. |
| `IndexedSuspensionView`, `StepWithIndex`, `StepExprWithIndex` | Use `value, f := world.Start(p, point, m)` or `world.StartExpr(p, point, e)`. Both return a `world.Frontier` bound to `p`. Keep `value` on immediate completion. |
| `ObserveIndexedSuspension`, indexed `Extract()` | Bind an existing suspension with `world.Observe(p, point, s)`. The frontier keeps it private. Use `step.Match[Op](f)` to inspect an operation. |
| Indexed `Ask()`, `Completed()`, `WeakenIndexedSuspension` | `f.Ask()` and `f.Point()` return the full point. Use `f.Ask().World` for the world alone, `f.Completed()` for completion and `f.Weaken(n)` to reduce credit. |
| Indexed `Resume(reply)`, `ResumeTo(p, reply, after)` | Use `f.ResumeTo(reply, f.Point().World)` or `f.ResumeTo(reply, after)`. Both check the edge under the order bound at construction and spend one credit on success. |
| Indexed `ResumeWith(reply, evolve)` | Supply the successor world before `ResumeTo`. If `evolve` needs post-resume state, redesign the bounded step. For ordinary context updates without a logical bound, use `step.View.ResumeWith`. |
| `CheckCompletedRelation` | `relation.CheckCompleted(f, result)` |

See [requirements](requirements.md), [pending replies](resume.md) and [world transitions](worlds.md). A failed Boolean check leaves the retry decision with the owner. Use `Reject` only when this attempt has no remaining opportunity. Keep progress, release obligations and cancellation policy at the I/O boundary.

## Check a consumer before release

From the parent of sibling checkouts, pass the consumer first, followed by its local dependencies. The [consumer check](../.github/check-consumer.sh) selects this cove checkout automatically. It disables workspace mode and reads each checkout's `go.mod` even when `GOFLAGS` specifies an alternate module file. It tidies a temporary copy of the consumer's manifest and checks that the test build uses cove and every supplied checkout. The check fails if a checkout goes unused or two directories supply the same module.

Use the consumer's usual Go toolchain and runtime prerequisites. Tests run in read-only module mode. Set `GOFLAGS` to include any build tags needed to select those dependencies. For a focused urex check with JSON results, use `GOFLAGS='-run=^TestGuardOrder$ -json'`.

```sh
sh cove/.github/check-consumer.sh ./urex
sh cove/.github/check-consumer.sh ./zqic ./urex
sh cove/.github/check-consumer.sh ./zh3 ./urex ./zqic
sh cove/.github/check-consumer.sh ./zmoq ./urex ./zqic ./zh3
```

Go can still select a published version for an omitted dependency. Keep `./zh3` in the `zmoq` command while migrating from `zh3` v0.1.1. That version compiles with the new cove API, but its header writer passes a nil predicate to `cove.Need` and panics.

Upgrade published requirements in dependency order. Start with cove, then update takt and urex. Once urex is available, update urex/interest, zh2, zws and zqic. Update zh3 after zqic and zmoq after zh3. In each consumer, select the released versions, run `GOWORK=off go mod tidy` and repeat `GOWORK=off go test -mod=readonly -timeout=120s ./...` without local replacements. The checkout test alone cannot verify the published versions.
