# Choose a requirement

Start with the fact the action needs. If a retry requires confirmed rejection, check for rejection directly. `Not(delivered)` also holds while the outcome is unknown.

| Question | Operation |
|---|---|
| Does the context suffice now? | Use `cove.Need(ctx, req)` or `rule.Match(ctx)`. A rule and a [forcing](worlds.md) both expose their stored predicate through `Req()`. Use `Pullback` to reuse a predicate on a field. |
| Does it suffice for this particular action? | Use `cove.Run(cove.Observe(ctx, action), allowed)` with a Boolean command. `ApplyIf` runs the calculation only on success. `Choose` runs exactly one of two commands. |
| Which condition failed? | Pass named rules to `CheckRules` in priority order. `Report.Checked` includes the first failing rule. Use `AppendFailures(dst, ctx, rules...)` for every failure in order. |
| Can the check wait until use? | `Guard` or `GuardRule` stores a condition with a value. Check the flag or `report.OK()` before using the view from `IntoView`. Failure returns a zero view. `MapChecked` and `MapGuarded` transform the value immediately. |
| Do I need to inspect the structure? | Use [expr](../expr/req.go). `Fold` visits every occurrence in child order and passes each atom to your visitor. `Eval` short-circuits. Pass `Predicate()` to any semantic helper. |

For a direct call, `req(ctx)` and `cmd(v)` suffice. When two commands compute a context and a predicate from the same input, use `cove.Combine(contextOf, predicateOf, cove.Need)`. For a view and a command, use `cove.Run` as the join.

Choose defaults at setup. `cove.OrDefault(optional, cove.True[C]())` explicitly grants access when a predicate is absent. Use `False` for denial. Use `expr.OrDefault` for optional trees. Both forms require a valid fallback even when the check is present. A nil predicate or an unset tree is invalid even behind a short circuit.

Use `e.Predicate()` to evaluate a tree through a function. Keep `e` for inspection. `expr.Atom(e.Predicate())` wraps it as a single opaque test. See the [bridge example](../bridge_test.go). Use [`expr.Compile`](../expr/compile.go) to reuse its operand slices after retiring the tree. Both share the predicates and their captured data. Keep that data stable during evaluation.

For atoms `p` and `q`, the [compiled predicate](../expr/compile_test.go) preserves the calls made by `Eval`. Which predicates it retains depends on the expression structure.

- `expr.All(p, expr.False[C](), q)` calls `p` once. The explicit false lets `Compile` omit `q`. A structural `Fold` still visits both atoms.
- `expr.All(expr.Any(p, q), expr.False[C]())` always returns false. It still calls `p` first and calls `q` only when `p` fails.
- `expr.All(p, expr.Not(p), q)` never calls `q` for a pure `p`. The compiler treats the two occurrences of `p` independently, so it can retain `q` and its captured data.

`Compile` can share code for a repeated list. It still evaluates each occurrence it reaches. For example, `expr.All(p, p)` calls `p` twice when the first call succeeds. Repeating this pattern at each level can double the number of calls per level. A shared check can return directly when its caller needs the same answer. Other nested calls use stack space.

Use [`expr.Pullback`](../expr/req.go) to adapt a tree to another context at setup. It preserves shared operand ranges. Each time evaluation reaches an atom, it calls the projection again. To project once per check, apply `cove.Pullback` to the compiled predicate instead.

Build stable checks once. `All`, `Any`, `Conjoin`, `Disjoin`, `ExplainAll` and `ExplainAny` borrow the input slice only for two or more checks. Keep borrowed elements and any data the checks read stable during use.

`Compose(g, f)` runs `f` once and passes its result with the original context to `g`. Use it to compute a shared input before `Combine`, which runs both branches in order. Use `All` or `Any` when a Boolean answer can short-circuit.

## Waiting and final refusal

Define the action, the invocation and the changes that could still occur. For a retry, include the remaining suffix and the same generation. `Decide(ready, possible)` tests `ready` first. It calls `possible` only on failure.

| Answer | Evidence and next action |
|---|---|
| `Permit` | Every current situation consistent with the observation permits this action. Protect that fact through use, including any reservation. |
| `Hold` | Neither permission nor final refusal is established. Keep the pending operation if retrying. Arrange a fresh check when any relevant fact changes, including expiry. |
| `Reject` | No opportunity remains for this invocation, including now. End the attempt under the caller's protocol and account for prior work. |

Use `value, d := cove.ApplyWhen(view, admit, compute)` to compute a value only on `Permit`. Inspect `d` even if the zero value would be a valid result.

Only `Permit` authorizes an action. `Hold` promises no wakeup. Choose a recheck or an explicit abort policy. A renewable grant can return, so a missing grant alone need not imply `Reject`.

Combine decisions only for the same action and observation. `Conjoin` stops at the first rejection and `Disjoin` at the first permission. Both continue after `Hold`. Go evaluates arguments to `d.And(other)` and `d.Or(other)` before the calls. Separate decisions can obscure whether two windows overlap or two alternatives cover every possibility. When that matters, [combine the facts first](../example_test.go).

[Explain a decision](../example_test.go) with `ExplainAll` or `ExplainAny` when a caller needs the reason. `Index` points to the stopping check or, if nothing stopped evaluation, the first unresolved check. An index of −1 means all checks returned the identity. `Checked` includes the stopping check. An earlier wait can still become a rejection, so keep listening for all relevant changes.

```bash
go test -timeout=120s -run '^(Example|TestDecision|TestJoint|TestDisjunction|TestAppendFailures|TestCompile)' -v . ./expr
```
