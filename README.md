# cove

[![Go Reference](https://pkg.go.dev/badge/code.hybscloud.com/cove.svg)](https://pkg.go.dev/code.hybscloud.com/cove)
[![Benchmarks](https://github.com/hayabusa-cloud/cove/actions/workflows/benchmarks.yml/badge.svg)](https://github.com/hayabusa-cloud/cove/actions/workflows/benchmarks.yml)
[![Coverage Status](https://codecov.io/gh/hayabusa-cloud/cove/graph/badge.svg)](https://codecov.io/gh/hayabusa-cloud/cove)
[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)

**English** | [简体中文](README.zh-CN.md) | [Español](README.es.md) | [日本語](README.ja.md) | [Français](README.fr.md)

Explicit context for values and suspended computations in Go.

## Overview

`cove` is a Go package for checking whether the current context allows you to use a value or resume a computation. You define the conditions and can recheck them as the context changes.

Suppose a worker can read only one record per turn. To find the primary node’s address, it first looks up `primary` and gets the node name `node-7`. The worker now has the key to the address record, but no reads left.

A [kont](https://code.hybscloud.com/kont) suspension holds the pending lookup and the computation waiting for its reply. `step.View` pairs that suspension with the remaining read budget. On the next turn, `WithContext(1)` returns a new view of the same lookup with one read available. The worker can now fetch the address for `node-7`.

## Installation

The root package has no imports.

```bash
go get code.hybscloud.com/cove
```

For the lookup example, add `step`. This also adds its dependency `kont`.

```bash
go get code.hybscloud.com/cove/step
```

Each Go snippet is a separate function body. Import `fmt`, `code.hybscloud.com/cove`, its subpackages `expr`, `step`, and `world`, and `code.hybscloud.com/kont` as needed. See the [migration guide](agents/migration.md) for changes since v0.2.1.

Run the examples from the repository root.

```bash
go test -timeout=120s -run '^Example' ./...
```

## Contextual stepping

In the [two-lookup example](step/example_test.go), `kont.Phantom[string]` specifies the reply type. `kont.ExprBind` passes the first reply to `get` as the next key. `PendingIf` checks the budget before each local read.

```go
type lookup struct {
	kont.Phantom[string]
	key string
}
get := func(key string) kont.Expr[string] {
	return kont.ExprPerform(lookup{key: key})
}
records := map[string]string{"primary": "node-7", "node-7": "192.0.2.7"}
address, pending := step.StartExpr(1, kont.ExprBind(get("primary"), get))

canRead := func(left int) bool { return left > 0 }
spend := func(left int) int { return left - 1 }
runTurn := func() {
	for pending.PendingIf(canRead) {
		key := pending.Op().(lookup).key
		fmt.Println("lookup", key)
		address, pending = pending.ResumeWith(records[key], spend)
	}
}

runTurn()
if !pending.Completed() {
	fmt.Println("pending", pending.Op().(lookup).key, "budget", pending.Ctx)
	pending = pending.WithContext(1)
	runTurn()
}
fmt.Println(address, "budget", pending.Ctx, "done", pending.Completed())
```

```text
lookup primary
pending node-7 budget 0
lookup node-7
192.0.2.7 budget 0 done true
```

Both turns end with zero budget. After the first, `Completed()` is `false`, so the worker saves the new view with `pending = pending.WithContext(1)`. After the second, `Completed()` is `true`. Use this flag to recognize a result, even when it is zero or `nil`.

Across all copies, you can resume or discard a suspension only once. `ResumeWith` resumes first, then updates the context even on completion. Keep only the returned view.

Use `step.Match` to inspect an operation. With exclusive access, `step.Answer` computes and delivers a typed reply using a pure local function.

For a reply you already have, `step.ResumeIf` checks whether delivery is allowed. `step.ResumeWhen` also distinguishes waiting from final refusal. If delivery is refused, you keep both the suspension and the reply. See [resuming an operation](agents/resume.md).

## Requirements

A `Req[C]` is a predicate on a context. Call it as `req(ctx)` or `cove.Need(ctx, req)`. A `Cmd` that returns `bool` is a requirement on a view. `All` and `Any` short-circuit from left to right. The predicate returned by `All[C]()` always yields `true`. The one returned by `Any[C]()` always yields `false`.

Keep borrowed operand slices unchanged. A `nil` predicate or an unset `expr.Req` is invalid, even in a branch that evaluation would skip. Specify a fallback with `OrDefault` for predicates or `expr.OrDefault` for trees.

The [bridge example](bridge_test.go) uses `kont.Reify` and `kont.Reflect` to change a computation’s representation. A predicate built with `expr.Atom` and `Predicate()` checks two budgets for the same reply. Only the second check succeeds, so the computation resumes once.

## Gated values

Sending a packet requires both budget and permission. `Pullback` reuses an integer predicate on the `Budget` field. `Guard` stores the combined requirement with the packet. `IntoView` checks it when you need the value.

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

`GuardRule` keeps a named rule with the value. `MapChecked` and `MapGuarded` transform the value immediately. Use `ApplyIf` to skip the work when a check fails. See [choosing a requirement](agents/requirements.md).

### Expression trees and named rules

Use `expr.Fold` to [inspect every node](expr/req_test.go). `Predicate()` returns a function that evaluates the original tree. For repeated checks, [`expr.Compile`](expr/compile_test.go) preserves evaluation order and short-circuiting without retaining the operand slices. Both forms share the predicates and their captured data.

```go
type access struct {
	Budget  int
	Enabled bool
}
funded := expr.Atom(func(a access) bool { return a.Budget > 0 })
enabled := expr.Atom(func(a access) bool { return a.Enabled })
ctx := access{Budget: 1}
allowed := expr.Compile(expr.All(funded, enabled))
fmt.Println(allowed(ctx)) // false

budget := cove.Require("budget", funded.Predicate())
permission := cove.Require("permission", enabled.Predicate())
report := cove.CheckRules(ctx, budget, permission)
fmt.Println(report.Failed, report.Checked) // permission 2
```

Here the budget check passes and the permission check fails. `CheckRules` reports the first failure and counts both checks. Use `AppendFailures` to collect every failure in order.

## View operations

`Observe(ctx, value)` creates a `View[C, A]`. `Ask` reads the context and `Extract` reads the value. The type constraints `Ambient` for `C` and `Focus` for `A` accept any Go type.

`Map` and `Replace` change only the value in the returned view. `MapContext` and `WithContext` change only the context. In the [packet example](example_test.go), `MapContext` computes the available space and `Map` computes the payload size. Copies share referenced storage.

## Commands

A `Cmd[C, A, B]` takes a `View[C, A]` and returns a `B`. Call it as `cmd(v)` or `cove.Run(v, cmd)`. `LiftCmd` adapts a function that needs only the value.

`Compose(format, increment)` runs `increment` first, then passes `42` and the original budget of `8` to `format`.

```go
v := cove.Observe(8, 41)
increment := cove.LiftCmd[int](func(n int) int { return n + 1 })
format := func(v cove.View[int, int]) string {
	return fmt.Sprintf("budget=%d value=%d", v.Ask(), v.Extract())
}
fmt.Println(cove.Run(v, cove.Compose(format, increment))) // budget=8 value=42
```

## Act now, wait, or stop

`Decide(ready, possible)` checks `ready` first. Success gives `Permit`, the only decision that authorizes action. Otherwise, `possible` returns `true` to leave the attempt open (`Hold`, the zero value) or `false` to rule out any remaining opportunity (`Reject`). Here a packet can be sent only at tick 3.

```go
type slot = cove.View[int, int]
check := cove.Decide(
	func(v slot) bool { return v.Ctx == v.Value },
	func(v slot) bool { return v.Ctx <= v.Value },
)
for now := 2; now <= 4; now++ {
	switch check(cove.Observe(now, 3)) {
	case cove.Hold:
		fmt.Println(now, "wait")
	case cove.Permit:
		fmt.Println(now, "send")
	case cove.Reject:
		fmt.Println(now, "expired")
	}
}
```

```text
2 wait
3 send
4 expired
```

`Conjoin` stops at the first `Reject` and `Disjoin` at the first `Permit`. Both continue after `Hold`.

At tick 0, credit starting at tick 1 gives `Hold` and permission expiring at tick 1 gives `Permit`. `Conjoin` returns `Hold`. If you [intersect the intervals](example_test.go) before deciding, the empty intersection gives `Reject` immediately.

`Choose` runs just the selected branch. `ApplyWhen` runs a command only on `Permit`. Use `ExplainAll` or `ExplainAny` to [identify the decisive check](example_test.go) in one pass.

In the [event example](temporal_example_test.go), the caller filters out stale events. `RefreshAfter` advances the [tempo](https://code.hybscloud.com/tempo) state and updates the view from the new observation, preserving both concrete types. Keep the observation valid through the action and recheck if it changes. The caller schedules retries and releases resources held by accepted operations.

## Step-indexed Kripke evidence

A world is a context that can change according to a rule. In `world.Preorder[C]`, `C` is the context type. Its constraint, `cove.World`, accepts any Go type. You supply a reflexive, transitive relation that defines the allowed changes. Here a version number can stay the same or increase.

```go
order := world.Preorder[int](func(w, next int) bool { return w <= next })
started := world.Force(order, func(w int) bool { return w > 0 })
edge := world.Transition[int]{Before: 0, After: 1}
fmt.Println(order.Extends(edge.Before, edge.After))       // true
fmt.Println(started.Holds(edge.Before))                   // false
fmt.Println(started.MonotoneAt(edge.Before, edge.After))  // true
fmt.Println(started.HoldsAcross(edge.Before, edge.After)) // false
```

`MonotoneAt` checks whether a true requirement would stay true along this transition. At version 0, `started` is false, so the implication holds. `HoldsAcross` requires an allowed transition and a true requirement at both ends.

For [bounded resumption](agents/worlds.md), `world.Frontier` binds a single preorder. Read the remaining number of resumptions from `f.Point().Index`. The initial observation is free. Before dispatch, use `CanResumeTo` to check the transition without spending credit. Each successful `ResumeTo` spends one unit, including the final reply.

```go
type readVersion struct{ kont.Phantom[int] }
order := world.Preorder[int](func(w, next int) bool { return w <= next })
at := world.Point[int]{World: 2, Index: 1}
value, f := world.StartExpr(order, at, kont.ExprPerform(readVersion{}))
for !f.Completed() {
	p := f.Ask()
	if !f.CanResumeTo(p.World + 1) {
		f.Discard()
		return
	}
	value, f = f.ResumeTo(p.World, p.World+1)
}
valid := world.Relate(order, func(v world.IndexedView[int, int]) bool {
	w, n := v.Ctx.World, v.Ctx.Index
	return 0 <= v.Value && v.Value <= w && n <= kont.StepIndex(w-v.Value)
})
fmt.Println(value, f.Point().World, f.Point().Index) // 2 3 0
fmt.Println(valid.CheckCompleted(f, value))          // true
```

Here the operation reads version 2 and completes at version 3 with no credit left. Pass the actual result and the final `world.Frontier` from the same computation to `CheckCompleted`.

## Formal structure

For a fixed context type `C`, `View[C, A]` is the environment comonad `W_C(A) = C × A`. Its counit `ε = π₂` extracts the value. `Duplicate` implements `δ(c, a) = (c, (c, a))`. `Extend(v, f)` pairs the original context with `f(v)`. This gives the coKleisli composition `Compose(g, f)(v) ≈ g(Extend(v, f))` with identity `ExtractCmd`.

The [view laws](view_test.go) assume stable context and pure, total callbacks. The symbol `≈` means observational equality, including for values such as slices and functions that Go cannot compare directly.

| Law | Equation |
|---|---|
| Counit | `Duplicate(v).Extract() ≈ v` |
| Identity | `Extend(v, ExtractCmd) ≈ v` |
| Associativity | `Extend(Extend(v, f), g) ≈ Extend(v, Compose(g, f))` |

A projection `f: C → D` pulls a requirement on `D` back to one on `C`. For pure predicates and projections, `Pullback(p, f)(c) == p(f(c))`. `expr.Pullback` distributes over `expr.All`, `expr.Any`, and `expr.Not`. It applies the projection once per visited atom.

## Platform support

Package cove uses pure Go and requires Go 1.27 or later. The [benchmark guide](BENCHMARKS.md) covers workloads, measurement commands and allocation boundaries.

## References

- John C. Reynolds. 1972. Definitional Interpreters for Higher-Order Programming Languages. In *Proc. ACM Annual Conference (ACM '72)*, Vol. 2. 717–740. DOI `10.1145/800194.805852`. <https://homepages.inf.ed.ac.uk/wadler/papers/papers-we-love/reynolds-definitional-interpreters-1972.pdf>
- Tarmo Uustalu and Varmo Vene. 2008. Comonadic Notions of Computation. *Electronic Notes in Theoretical Computer Science* 203, 5 (June 2008), 263–284. DOI `10.1016/j.entcs.2008.05.029`. <https://openalex.org/works/W2114991657>
- Tomas Petricek, Dominic Orchard, and Alan Mycroft. 2014. Coeffects: A Calculus of Context-Dependent Computation. In *Proc. 19th ACM SIGPLAN International Conference on Functional Programming (ICFP '14)*. 123–135. DOI `10.1145/2628136.2628160`. <https://tomasp.net/academic/papers/structural/coeffects-icfp.pdf>
- Marco Gaboardi, Shin-ya Katsumata, Dominic Orchard, Flavien Breuvart, and Tarmo Uustalu. 2016. Combining Effects and Coeffects via Grading. In *Proc. 21st ACM SIGPLAN International Conference on Functional Programming (ICFP '16)*. 476–489. DOI `10.1145/2951913.2951939`. <https://cs-people.bu.edu/gaboardi/publication/GaboardiEtAlIicfp16.pdf>
- Jonathan Immanuel Brachthäuser, Philipp Schuster, and Klaus Ostermann. 2020. Effects as Capabilities: Effect Handlers and Lightweight Effect Polymorphism. *Proc. ACM on Programming Languages* 4, OOPSLA (Nov. 2020), Article 126, 30 pages. DOI `10.1145/3428194`. <https://pl.cs.uni-tuebingen.de/publications/brachthaeuser20effects/>
- Daniel Gratzer, G. A. Kavvos, Andreas Nuyts, and Lars Birkedal. 2021. Multimodal Dependent Type Theory. *Logical Methods in Computer Science* 17, 3 (2021), Paper 11, 67 pages. DOI `10.46298/lmcs-17(3:11)2021`. <https://arxiv.org/abs/2011.15021>
- Wenhao Tang, Leo White, Stephen Dolan, Daniel Hillerström, Sam Lindley, and Anton Lorenzen. 2025. Modal Effect Types. *Proc. ACM Program. Lang.* 9, OOPSLA1 (Apr. 2025), Article 120, 1130–1157. DOI `10.1145/3720476`. <https://arxiv.org/abs/2407.11816>
- Wenhao Tang and Sam Lindley. 2026. Rows and Capabilities as Modal Effects. *Proc. ACM Program. Lang.* 10, POPL (Jan. 2026), Article 32, 923–950. DOI `10.1145/3776674`. <https://arxiv.org/abs/2507.10301>

## License

MIT License. See [LICENSE](LICENSE).

©2026 [Hayabusa Cloud Co., Ltd.](https://code.hybscloud.com)
