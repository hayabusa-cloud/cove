# Choose a requirement

Start with the fact the action needs. If a retry requires confirmed rejection, test for rejection directly. `Not(delivered)` also passes while the outcome is unknown.

| Caller needs | API |
|---|---|
| A decision over current facts | Apply `Need` to a `Req`. Use `Pullback` to reuse a predicate on one field of a larger context. |
| Boolean structure as data | Combine `ExprAtom` leaves into a `ReqExpr` and evaluate with `NeedExpr`. Each leaf remains a Go function. |
| The first failure | Name each condition with `Require` and pass the rules to `CheckRules` in priority order. `Report.Checked` includes the failing rule. |
| A value under a condition | Use `Guard` or `GuardRule`. Use the view from `IntoView` only on success. `MapChecked` and `MapGuarded` run immediately, before any later check. |

A nil `Req` and a zero `ReqExpr` both allow the action. Supply non-nil predicates to `ExprAtom` and `ReifyReq`. If the policy is fixed, build it once and evaluate it on each fresh observation.

Conjunctions and disjunctions short-circuit from left to right. Keep predicates pure and context stable. With multiple operands, the constructors retain the supplied slice, so leave its elements unchanged for the lifetime of the requirement.

Try the [gated value](../README.md#gated-values) with a missing capability and then with both conditions satisfied.

```bash
go test -run '^(ExamplePullback|ExampleGuardExpr|TestCheckRules|TestCheckRulesExpr|TestExprPullbackComposite)$' -v .
```
