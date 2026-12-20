# cove

[![Go Reference](https://pkg.go.dev/badge/code.hybscloud.com/cove.svg)](https://pkg.go.dev/code.hybscloud.com/cove)
[![Benchmarks](https://github.com/hayabusa-cloud/cove/actions/workflows/benchmarks.yml/badge.svg)](https://github.com/hayabusa-cloud/cove/actions/workflows/benchmarks.yml)
[![Coverage Status](https://codecov.io/gh/hayabusa-cloud/cove/graph/badge.svg)](https://codecov.io/gh/hayabusa-cloud/cove)
[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)

**English** | [简体中文](README.zh-CN.md) | [Español](README.es.md) | [日本語](README.ja.md) | [Français](README.fr.md)

Explicit context for values and suspended computations in Go.

## Overview

Package cove is a Go library for checking whether the current context allows a computation to take its next step. The context can be as simple as the number of lookups a worker has left in its turn.

Finding the address of the primary node takes two lookups. The first returns the node’s name, and the second uses that name to find its address. If the worker gets one lookup per turn, the second lookup has to wait.

A [kont](https://code.hybscloud.com/kont) *suspension* holds a pending operation and the computation that will continue when its reply arrives. A `cove.SuspensionView` pairs that suspension with the remaining budget. When the budget runs out, the worker can keep the second lookup, replenish the budget on its next turn and finish without repeating the first lookup.

## Installation

```bash
go get code.hybscloud.com/cove
```

The examples use `fmt`, `code.hybscloud.com/cove` and, for suspensions, `code.hybscloud.com/kont`.

## Contextual stepping

In this [executable example](example_test.go#L75), both records are available locally. `kont.Phantom[string]` declares the reply type of a lookup. `kont.ExprBind` makes the first reply the key for the second lookup. The worker checks its budget before reading either record.

```go
type lookup struct {
	kont.Phantom[string]
	key string
}
get := func(key string) kont.Expr[string] {
	return kont.ExprPerform(lookup{key: key})
}
records := map[string]string{"primary": "node-7", "node-7": "192.0.2.7"}
resolve := kont.ExprBind(get("primary"), get)
address, step := cove.StepExprWith(1, resolve)

canRead := func(left int) bool { return left > 0 }
spend := func(left int) int { return left - 1 }
runTurn := func() {
	for step.Suspension != nil {
		checked, ok := cove.CheckSuspension(step.Ask(), step.Suspension, canRead)
		if !ok {
			return
		}
		key := checked.Op().(lookup).key
		fmt.Println("lookup", key)
		address, step = checked.ResumeWith(records[key], spend)
	}
}

runTurn()
if step.Suspension != nil {
	fmt.Println("pending", step.Op().(lookup).key, "budget", step.Ask())
	step = cove.WithContextSuspension(step, 1)
	runTurn()
}
fmt.Println(address, "budget", step.Ask(), "done", step.Suspension == nil)
```

```text
lookup primary
pending node-7 budget 0
lookup node-7
192.0.2.7 budget 0 done true
```

After the first lookup, `step` holds the key `node-7` and a budget of zero. `CheckSuspension` returns a zero view on refusal, so the worker keeps `step`. `WithContextSuspension` gives that same lookup a fresh budget. The final reply leaves zero budget again, but this time the computation is complete.

### Reading a step

| Observation | Caller action |
|---|---|
| `step.Suspension == nil` | Use the returned result. `step.Ask()` still gives the final context. |
| Pending and the check fails | Retain the original suspension for a later check or call `Discard` to abandon it. |
| Pending and the check passes | Inspect `Op()` and handle the operation. Resume once with its reply and keep only the returned successor. |

Check completion separately from permission. `CheckSuspension` and `CheckSuspensionExpr` test only the supplied context, even for a nil suspension. A pending step may return the zero value of `A`. A completed nil payload also yields the zero value of `A`, and an interface holding a typed nil retains its dynamic type.

Copies of a view share one suspension. Resuming or discarding any copy consumes it for all copies. The caller decides when to dispatch or retry. After `Discard`, the caller still has to handle outstanding I/O and return borrowed resources.

### Carrying context

- `StepWith` runs a `kont.Cont` to its first return or operation. `StepExprWith` does the same for a `kont.Expr`. Use `Step` or `StepExpr` for the bare suspension.
- `ObserveSuspension` attaches context to an existing handle. `MapContextSuspension` transforms that context and `WithContextSuspension` replaces it. All three preserve the pending operation.
- `Resume` keeps the context. `ResumeWith` advances first, then maps the context, including on the final return. Check any permission needed to resume **before** calling it.

`Reify` captures one run of a `Cont` up to its first return or operation. A completed result is reusable. A pending result shares one invocation across copies and through `Reflect`. Stepping it twice panics. For another run, call `Reify` again on the original reusable computation.

### Checking current facts

In the [event example](temporal_example_test.go), generation 7 must be ready and its prerequisite must have completed. Either event can arrive first. The owner uses `tempo.Both` from [tempo](https://code.hybscloud.com/tempo) to track the two conditions independently. It filters events by generation, updates the state with `state = state.Step(event)` and passes `state.Observe()` to `CheckSuspension`.

| Event | Decision |
|---|---|
| Completion for generation 6 | Ignore the stale receipt. |
| Generation 7 becomes ready | Keep waiting for its receipt. |
| Completion for generation 7 | If still ready, resume and obtain `42`. |

Protect the checked condition through the action it authorizes, including callback reentry.

For I/O, [takt](https://code.hybscloud.com/takt) can dispatch a checked view directly. For a session, [sess](https://code.hybscloud.com/sess) takes the underlying suspension and its endpoint. On `iox.ErrWouldBlock`, `takt.AdvanceSuspension` and `sess.Advance` return the same pending handle. Check fresh facts before retrying. The [resumption guide](agents/resume.md) covers ownership while waiting for a reply.

## Requirements

A `Req[C]` is a predicate `func(C) bool`. `Need` evaluates it. A `ReqExpr[C]` stores the Boolean structure as data and leaves the individual predicates as Go functions. `NeedExpr` evaluates that structure.

| Condition | Predicate | Expression |
|---|---|---|
| All hold | `All` | `ExprAll` |
| At least one holds | `Any` | `ExprAny` |
| Negation | `Not` | `ExprNot` |
| Always or never | `True`, `False` | `ExprTrue`, `ExprFalse` |

Both forms short-circuit from left to right. An empty conjunction passes and an empty disjunction fails. With several operands, the constructors retain the supplied slice. Keep its elements unchanged while the requirement is in use.

A nil `Req` and the zero `ReqExpr` both pass. `ReflectReq` turns an expression into a predicate. `ReifyReq` wraps a predicate as a single opaque atom. Supply non-nil predicates to `ReifyReq` and `ExprAtom`. Evaluating a nil atom panics.

Choose a predicate that expresses the fact you need. `Not(delivered)` also holds while the outcome is unknown. A retry that requires confirmed rejection needs evidence of rejection.

## Gated values

A worker may send a packet only if it has budget and permission. `Pullback` adapts an integer check to the budget field of the worker’s context. `Guard` pairs the packet with the combined requirement. `IntoView` checks it at the point of use.

```go
type access struct {
	Budget  int
	Enabled bool
}
positive := func(n int) bool { return n > 0 }
funded := cove.Pullback(positive, func(a access) int { return a.Budget })
enabled := func(a access) bool { return a.Enabled }
send := cove.All(funded, enabled)
packet := cove.Guard(send, "packet")

ctx := access{Budget: 1}
fmt.Println(cove.Need(ctx, send)) // false
ctx.Enabled = true
if v, ok := packet.IntoView(ctx); ok {
	fmt.Println(v.Extract()) // packet
}
```

To explain a refusal, name the conditions with `Require` or `RequireExpr`. `CheckRules` and `CheckRulesExpr` stop at the first failure. Here the budget check passes, so the report names the second rule.

```go
type access struct {
	Budget  int
	Enabled bool
}
funded := cove.ExprAtom(func(a access) bool { return a.Budget > 0 })
enabled := cove.ExprAtom(func(a access) bool { return a.Enabled })
ctx := access{Budget: 1}
fmt.Println(cove.NeedExpr(ctx, cove.ExprAll(funded, enabled))) // false

budget := cove.RequireExpr("budget", funded)
permission := cove.RequireExpr("permission", enabled)
report := cove.CheckRulesExpr(ctx, budget, permission)
fmt.Println(report.Failed, report.Checked) // permission 2
```

`Guard` returns a `Checked` value. `GuardRule` returns a `Guarded` value whose `IntoView` reports success through `report.OK()`. Both return a zero view on failure. `GuardExpr` and `GuardRuleExpr` accept the corresponding expression forms.

`MapChecked` and `MapGuarded` transform the value immediately and preserve the condition without evaluating it. `PullbackChecked` and `PullbackGuarded` adapt the context. These helpers also have `Expr` variants. See the [requirement guide](agents/requirements.md).

## View operations

`Observe(ctx, value)` creates a `View[C, A]`. `Ask` reads the context and `Extract` reads the value. `Map` and `Replace` change the value in the returned view. `MapContext` and `WithContext` change the context. Copies share any referenced storage.

## Commands

A `Cmd[C, A, B]` reads a `View[C, A]` and returns a `B`. `LiftCmd` adapts a function that needs only the value. In `Compose(format, increment)`, the increment runs first and the formatter sees the new value with the original budget.

```go
v := cove.Observe(8, 41)
increment := cove.LiftCmd[int](func(n int) int { return n + 1 })
format := func(v cove.View[int, int]) string {
	return fmt.Sprintf("budget=%d value=%d", v.Ask(), v.Extract())
}
fmt.Println(cove.Run(v, cove.Compose(format, increment))) // budget=8 value=42
```

## Step-indexed Kripke evidence

Treat a context as a *world* when you need to describe which changes are allowed. A `Preorder` specifies a reflexive, transitive relation between worlds. For example, a version may stay the same or increase.

```go
order := cove.Preorder[int](func(w, next int) bool { return w <= next })
started := cove.Force(order, func(w int) bool { return w > 0 })
edge := cove.Transition[int]{Before: 0, After: 1}
fmt.Println(cove.CheckTransition(order, edge))          // true
fmt.Println(started.MonotoneAt(0, 1))                   // true
fmt.Println(cove.CheckForcingTransition(started, edge)) // false
```

The transition from 0 to 1 is allowed. `MonotoneAt` checks an implication. Since `started` was false at 0, there was no fact to preserve. `CheckForcingTransition` requires an allowed transition **and** the fact at both endpoints. `CheckInvariantTransition` applies the same test to an order and a predicate. `ForceExpr` pairs an order with a requirement expression.

`ReflexiveAt` and `TransitiveAt` check specific inputs. Establish the general laws for your model separately. `DiscreteWorlds` uses Go equality, so every world must compare equal to itself. `TotalWorlds` permits every pair. A permission that can be revoked needs a fresh check.

### Limiting resumptions

`StepIndex` counts logical credit independently of elapsed time. `StepWithIndex` and `StepExprWithIndex` preserve all credit on the first observation, even for an immediate return. Each resume spends one unit. This worker discards a pending read if it has no credit left. `ResumeTo` also checks that the supplied next world extends the current one.

```go
type readVersion struct{ kont.Phantom[int] }
order := cove.Preorder[int](func(w, next int) bool { return w <= next })
expr := kont.ExprPerform(readVersion{})
value, step := cove.StepExprWithIndex(2, 1, expr)
for !step.Completed() {
	if step.Index.IsZero() {
		step.Discard()
		return
	}
	version := step.Ask()
	value, step = step.ResumeTo(order, version, version+1)
}
valid := cove.Relate(order, func(w int, n cove.StepIndex, v int) bool {
	return 0 <= v && v <= w && n <= cove.StepIndex(w-v)
})
fmt.Println(value, step.Ask(), step.Index)                   // 2 3 0
fmt.Println(cove.CheckCompletedRelation(step, value, valid)) // true
```

The read returns version 2, the world advances to 3 and no credit remains. The relation requires the result to be a nonnegative version at least `n` versions behind the current one. `CheckCompletedRelation` checks the value you supply at the final world and index. Pass the actual result.

`CheckRelation` tests an `IndexedView`. `WeakenIndexedView` and `WeakenIndexedSuspension` allow an equal or smaller index. `Later(r)` holds at zero and checks `r` at `n` for index `n+1`. See the [transition guide](agents/worlds.md) and [indexed tests](kripke_test.go).

## Formal structure

For a fixed context type `C`, `View[C, A]` is the environment comonad `W_C(A) = C × A`. Its counit `ε = π₂` extracts the value. `Duplicate` implements `δ(c, a) = (c, (c, a))`. `Extend(v, f)` pairs the original context with `f(v)`. This gives the coKleisli composition `Compose(g, f)(v) ≈ g(Extend(v, f))` with identity `ExtractCmd`.

The [view laws](view_test.go) assume stable context and pure, total callbacks. The symbol `≈` means observational equality, including for values such as slices and functions that Go cannot compare directly.

| Law | Equation |
|---|---|
| Counit | `Duplicate(v).Extract() ≈ v` |
| Identity | `Extend(v, ExtractCmd) ≈ v` |
| Associativity | `Extend(Extend(v, f), g) ≈ Extend(v, Compose(g, f))` |

A projection `f: C → D` pulls a requirement on `D` back to one on `C`. For pure predicates and projections, `Need(c, Pullback(p, f)) == Need(f(c), p)`. `ExprPullback` distributes over `ExprAll`, `ExprAny` and `ExprNot`. It may call the projection once per visited atom.

## Platform support

Package cove uses pure Go and requires Go 1.27 or later. The [benchmark guide](BENCHMARKS.md) covers workloads, measurement commands and allocation boundaries.

## References

- John C. Reynolds. 1972. Definitional Interpreters for Higher-Order Programming Languages. In *Proc. ACM Annual Conference (ACM '72)*. 717–740. <https://doi.org/10.1145/800194.805852>
- Tarmo Uustalu and Varmo Vene. 2008. Comonadic Notions of Computation. *Electronic Notes in Theoretical Computer Science* 203, 5 (June 2008), 263–284. <https://doi.org/10.1016/j.entcs.2008.05.029>
- Tomas Petricek, Dominic Orchard, and Alan Mycroft. 2014. Coeffects: A Calculus of Context-Dependent Computation. In *Proc. 19th ACM SIGPLAN International Conference on Functional Programming (ICFP '14)*. 123–135. <https://tomasp.net/academic/papers/structural/coeffects-icfp.pdf>
- Marco Gaboardi, Shin-ya Katsumata, Dominic Orchard, Flavien Breuvart, and Tarmo Uustalu. 2016. Combining Effects and Coeffects via Grading. In *Proc. 21st ACM SIGPLAN International Conference on Functional Programming (ICFP '16)*. 476–489. <https://doi.org/10.1145/2951913.2951939>
- Jonathan Immanuel Brachthäuser, Philipp Schuster, and Klaus Ostermann. 2020. Effects as Capabilities: Effect Handlers and Lightweight Effect Polymorphism. *Proc. ACM on Programming Languages* 4, OOPSLA (Nov. 2020), Article 126, 30 pages. <https://se.cs.uni-tuebingen.de/publications/brachthaeuser20effekt.pdf>
- Daniel Gratzer, G. A. Kavvos, Andreas Nuyts, and Lars Birkedal. 2021. Multimodal Dependent Type Theory. *Logical Methods in Computer Science* 17, 3 (2021), Paper 11, 67 pages. <https://doi.org/10.46298/lmcs-17(3:11)2021>
- Wenhao Tang, Leo White, Stephen Dolan, Daniel Hillerström, Sam Lindley, and Anton Lorenzen. 2025. Modal Effect Types. *Proc. ACM Program. Lang.* 9, OOPSLA1 (Apr. 2025), Article 120, 1130–1157. <https://arxiv.org/abs/2407.11816>
- Wenhao Tang and Sam Lindley. 2026. Rows and Capabilities as Modal Effects. *Proc. ACM Program. Lang.* 10, POPL (Jan. 2026), 923–950. <https://arxiv.org/abs/2507.10301>

## License

MIT License. See [LICENSE](LICENSE).

©2026 [Hayabusa Cloud Co., Ltd.](https://code.hybscloud.com)
