# Check a world transition

Use [world](../world/world.go) when the caller can describe which states extend others. Keep both observations stable. Supply a reflexive, transitive `Preorder`. `Discrete` uses Go equality, so restrict it to values that compare equal to themselves. `Total` admits every pair.

To store or pass a candidate edge, use `world.Transition[C]{Before: before, After: after}`. Constructing it performs no checks. Choose the check that fits the question.

| Test | Meaning |
|---|---|
| `p.Extends(before, after)` or `p(before, after)` | The proposed edge is allowed. |
| `world.Force(p, req).MonotoneAt(before, after)` | On an allowed edge, a fact true before must remain true. This implication also passes for a disallowed edge or a false premise. |
| `world.Force(p, req).HoldsAcross(before, after)` | The edge is allowed and the fact holds at both ends. |

`ReflexiveAt` and `TransitiveAt` check supplied points. Establish the general laws separately. Completion evidence for one generation can persist while permission to act expires. Recheck revocable facts at use.

## Indexed values

Use `v := world.ObserveIndexed(w, n, value)` to observe a value at logical credit `n`. If you already have a point, use `cove.Observe(point, value)`.

Build a relation with `r := world.Relate(order, check)`. Call `r.Holds(v)` to test the predicate on a `world.IndexedView[C, A]`, an alias for `cove.View[world.Point[C], A]`. `world.Later(r).Holds(v)` returns true at zero credit and otherwise tests `r` one credit lower.

Use `next, ok := world.WeakenView(v, to)` to keep the world and focus at equal or smaller credit. An increase returns a zero view and false. The same bound applies to `point.Weaken(to)` and `f.Weaken(to)` on a frontier. Check `ok` before replacing the original.

`r.WeakensAt(v, to)` tests whether a fact persists under an allowed change. It returns true without calling the predicate for an increase. The [credit example](../world/example_test.go) starts at one credit and tests the fact that credit is positive.

| Target | `WeakenView` succeeds | `WeakensAt` holds | Reason |
|---|---|---|---|
| 0 | Yes | No | Reducing credit to zero loses the fact. |
| 1 | Yes | Yes | The fact still holds at the same credit. |
| 2 | No | Yes | The implication covers only allowed changes. |

## Bounded resumption

Use `result, f := world.StartExpr(order, point, program)` for an expression or `world.Start(order, point, m)` for a continuation. Both panic before stepping if the order is nil. The caller must establish reflexivity and transitivity. For an existing suspension, use `world.Observe(order, point, s)` and keep the corresponding result. A zero `Frontier` is invalid. Keep the order fixed and the world snapshots stable.

- The first observation spends no logical credit. Check `Completed()` before testing the index. At zero credit an immediate result is still valid.
- `f.Ask()` and `f.Point()` return the same point. `step.Match[Op](f)` pairs that point with a matching pending operation, even at zero credit. Check credit and permission before dispatch.
- A successful `f.Weaken(to)` shares the original claim. Keep only the returned frontier. On refusal the owner keeps the original frontier.
- Use `CanResumeTo(after)` to check that a pending operation has credit and admits the proposed world. The check spends no credit and reserves nothing. It cannot detect a claim used through another copy.
- `ResumeTo(reply, after)` checks the credit and the edge under the bound order before consuming the suspension. Success spends one unit, including on completion. On abandonment the owner remains responsible for outstanding work.
- `r.CheckCompleted(f, result)` returns false while pending and checks the supplied result at the final point on completion. Use the same order for the relation and the frontier. Pass the actual result from that run.

See the [executable example](../world/example_test.go) and [transition tests](../world/world_test.go).

```bash
go test -timeout=120s -v ./world
```
