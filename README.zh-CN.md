# cove

[![Go Reference](https://pkg.go.dev/badge/code.hybscloud.com/cove.svg)](https://pkg.go.dev/code.hybscloud.com/cove)
[![Benchmarks](https://github.com/hayabusa-cloud/cove/actions/workflows/benchmarks.yml/badge.svg)](https://github.com/hayabusa-cloud/cove/actions/workflows/benchmarks.yml)
[![Coverage Status](https://codecov.io/gh/hayabusa-cloud/cove/graph/badge.svg)](https://codecov.io/gh/hayabusa-cloud/cove)
[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)

[English](README.md) | **简体中文** | [Español](README.es.md) | [日本語](README.ja.md) | [Français](README.fr.md)

在 Go 中为值和挂起的计算显式指定上下文。

## 概览

`cove` 是一个 Go 包，用于判断当前上下文是否允许使用某个值或恢复一项计算。判断条件由调用方定义。上下文变化后，调用方可以重新检查这些条件。

假设一个工作进程每轮只能读取一条记录。为了查找主节点的地址，它先用 `primary` 查到节点名 `node-7`。这时进程已经知道该读哪条记录，却用完了本轮的读取额度。

[kont](https://code.hybscloud.com/kont) 的挂起对象保存着待执行的查询和等待结果的计算。`step.View` 将挂起对象与剩余读取额度配对。下一轮，`WithContext(1)` 返回一个新视图，保留同一个待执行的查询，并将可用额度设为一次。进程就能用 `node-7` 查到地址。

## 安装

根包不导入其他包。

```bash
go get code.hybscloud.com/cove
```

运行查询示例时，可以用一条命令同时安装 `step` 及其依赖 `kont`。

```bash
go get code.hybscloud.com/cove/step
```

每段 Go 代码都是独立的函数体。按需导入 `fmt`、`code.hybscloud.com/cove` 及其子包 `expr`、`step`、`world`，以及 `code.hybscloud.com/kont`。自 v0.2.1 以来的变化见[迁移指南](agents/migration.md)。

在仓库根目录下运行示例。

```bash
go test -timeout=120s -run '^Example' ./...
```

## 按上下文逐步执行

在[两次查询的示例](step/example_test.go)中，`kont.Phantom[string]` 指定查询结果的类型。`kont.ExprBind` 将第一次查询的结果作为下一个键传给 `get`。每次读取本地记录前，`PendingIf` 都会检查剩余额度。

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

两轮结束时的剩余额度都为零。第一轮结束时，`Completed()` 返回 `false`，进程用 `pending = pending.WithContext(1)` 保存新视图。第二轮结束时，`Completed()` 返回 `true`。即使结果是零值或 `nil`，也可以通过这个标志判断结果是否就绪。

无论有多少份副本，同一个挂起对象只能恢复或丢弃一次。`ResumeWith` 先恢复计算，再更新上下文，计算完成时也会更新。此后只保留返回的视图。

用 `step.Match` 查看操作。独占挂起对象时，可用 `step.Answer` 调用本地纯函数，计算并交付类型匹配的结果。

若结果已就绪，`step.ResumeIf` 可检查能否交付，`step.ResumeWhen` 还能区分暂时等待和最终拒绝。若未获准交付，挂起对象和结果仍由调用方持有。见[恢复操作](agents/resume.md)。

## 条件

`Req[C]` 是上下文上的谓词，用 `req(ctx)` 或 `cove.Need(ctx, req)` 求值。返回 `bool` 的 `Cmd` 是视图上的条件。`All` 和 `Any` 从左到右短路求值。没有操作数时，`All[C]()` 返回一个恒为 `true` 的谓词，`Any[C]()` 返回一个恒为 `false` 的谓词。

请勿修改借出的操作数切片。即使某个分支会被短路跳过，其中的 `nil` 谓词或未设置的 `expr.Req` 也无效。用 `OrDefault` 为谓词指定默认值，用 `expr.OrDefault` 为表达式树指定默认值。

[转换示例](bridge_test.go)用 `kont.Reify` 和 `kont.Reflect` 改变计算的表示形式。对于同一个待交付的结果，用 `expr.Atom` 和 `Predicate()` 构造的谓词先后检查两次额度。第一次检查未通过，第二次通过后，计算恢复一次。

## 带条件的值

发送数据包需要同时具备额度和许可。`Pullback` 让已有的整数谓词也能用于检查 `Budget` 字段。`Guard` 把组合条件和数据包保存在一起，`IntoView` 在取用数据包时检查条件。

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

`GuardRule` 将具名规则和值保存在一起。`MapChecked` 和 `MapGuarded` 立即转换值。如果希望检查失败时跳过计算，请用 `ApplyIf`。见[选择条件](agents/requirements.md)。

### 表达式树与具名规则

用 `expr.Fold` [检查树中的每个节点](expr/req_test.go)。`Predicate()` 返回一个对原树求值的函数。若需反复检查，[`expr.Compile`](expr/compile_test.go) 可以保留求值顺序和短路行为，无需保留操作数切片。两种方式都与原树共享谓词及其捕获的数据。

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

这里额度检查通过，许可检查失败。`CheckRules` 报告首条失败的规则，检查次数为 2。用 `AppendFailures` 可以按顺序收集所有失败项。

## 视图操作

`Observe(ctx, value)` 创建一个 `View[C, A]`。`Ask` 读取上下文，`Extract` 读取值。`C` 的类型约束 `Ambient` 和 `A` 的类型约束 `Focus` 都允许使用任意 Go 类型。

`Map` 和 `Replace` 只改变返回视图中的值，`MapContext` 和 `WithContext` 只改变其中的上下文。在[数据包示例](example_test.go)中，`MapContext` 计算剩余空间，`Map` 计算载荷大小。视图的副本共享所引用的存储空间。

## 命令

`Cmd[C, A, B]` 读取 `View[C, A]` 并返回 `B` 类型的结果。可以用 `cmd(v)` 或 `cove.Run(v, cmd)` 调用命令。`LiftCmd` 将只需要值的函数转换为命令。

`Compose(format, increment)` 先执行 `increment`，再把新值 `42` 和原来的额度 `8` 一起传给 `format`。

```go
v := cove.Observe(8, 41)
increment := cove.LiftCmd[int](func(n int) int { return n + 1 })
format := func(v cove.View[int, int]) string {
	return fmt.Sprintf("budget=%d value=%d", v.Ask(), v.Extract())
}
fmt.Println(cove.Run(v, cove.Compose(format, increment))) // budget=8 value=42
```

## 执行、等待或停止

`Decide(ready, possible)` 先检查 `ready`。检查通过时返回 `Permit`，只有这时才能执行操作。否则，再检查 `possible`。若为 `true`，则等待（零值 `Hold`）。若为 `false`，则本次尝试已无机会（`Reject`）。这里仅允许在时刻 3 发送数据包。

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

`Conjoin` 遇到第一个 `Reject` 就停止检查，`Disjoin` 遇到第一个 `Permit` 就停止检查。两者遇到 `Hold` 都会继续。

在时刻 0，额度要到时刻 1 才可用，因此返回 `Hold`。许可到时刻 1 失效，当前仍返回 `Permit`。`Conjoin` 合并这两个判断后返回 `Hold`。若先[求出两个区间的交集](example_test.go)，就会发现交集为空，可以立即返回 `Reject`。

`Choose` 只执行选中的分支。`ApplyWhen` 仅在收到 `Permit` 时执行命令。用 `ExplainAll` 或 `ExplainAny` 可在一次求值中[找出决定结果的检查项](example_test.go)。

在[事件示例](temporal_example_test.go)中，调用方先滤掉过期事件。`RefreshAfter` 推进 [tempo](https://code.hybscloud.com/tempo) 状态，再根据新的观测结果更新视图，保留两者的具体类型。确保判断依据在执行操作时仍然有效，发生变化时重新检查。调用方负责安排重试，并按约定释放已受理操作占用的资源。

## 带步数索引的 Kripke 模型

世界是按一定规则变化的上下文。在 `world.Preorder[C]` 中，`C` 是上下文类型。它的约束 `cove.World` 接受任意 Go 类型。调用方提供一个满足自反性和传递性的关系，规定哪些变化是允许的。在这个例子中，版本号只能保持不变或递增。

```go
order := world.Preorder[int](func(w, next int) bool { return w <= next })
started := world.Force(order, func(w int) bool { return w > 0 })
edge := world.Transition[int]{Before: 0, After: 1}
fmt.Println(order.Extends(edge.Before, edge.After))       // true
fmt.Println(started.Holds(edge.Before))                   // false
fmt.Println(started.MonotoneAt(edge.Before, edge.After))  // true
fmt.Println(started.HoldsAcross(edge.Before, edge.After)) // false
```

`MonotoneAt` 检查一个条件在变化前为真时，变化后是否仍为真。在版本 0，`started` 为假，因此这个蕴含式成立。`HoldsAcross` 则要求变化符合预序，并且条件在变化前后都为真。

要[限制恢复次数](agents/worlds.md)，可用 `world.Frontier` 绑定一个固定的预序，通过 `f.Point().Index` 读取剩余次数。首次观测不消耗次数。派发操作前，用 `CanResumeTo` 检查能否转换，这一步不扣次数。每次成功调用 `ResumeTo` 都会扣除一次，包括交付最后一个结果时。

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

这里的操作读取版本号 2，在版本 3 完成，剩余恢复次数为零。调用 `CheckCompleted` 时，请传入同一次计算的实际结果和最终的 `world.Frontier`。

## 形式结构

固定上下文类型 `C` 后，`View[C, A]` 构成环境余单子 `W_C(A) = C × A`。余单位 `ε = π₂` 提取值。`Duplicate` 实现 `δ(c, a) = (c, (c, a))`。`Extend(v, f)` 将原上下文与 `f(v)` 配对，由此得到以 `ExtractCmd` 为恒等命令的 coKleisli 复合 `Compose(g, f)(v) ≈ g(Extend(v, f))`。

[视图定律](view_test.go)假设上下文稳定，回调是对所有输入都有定义的纯函数。`≈` 表示观察等价，也适用于 Go 无法直接比较的值，如切片和函数。

| 定律 | 等式 |
|---|---|
| 余单位律 | `Duplicate(v).Extract() ≈ v` |
| 恒等律 | `Extend(v, ExtractCmd) ≈ v` |
| 结合律 | `Extend(Extend(v, f), g) ≈ Extend(v, Compose(g, f))` |

投影 `f: C → D` 可以把 `D` 上的条件拉回到 `C` 上。若谓词和投影都是纯函数，则 `Pullback(p, f)(c) == p(f(c))`。`expr.Pullback` 对 `expr.All`、`expr.Any` 和 `expr.Not` 满足分配律。求值时，每访问一个原子就调用一次投影。

## 平台支持

cove 是纯 Go 包，需要 Go 1.27 或更高版本。[基准测试指南](BENCHMARKS.md)介绍了测试负载、测量命令和内存分配的统计范围。

## 参考文献

- John C. Reynolds. 1972. Definitional Interpreters for Higher-Order Programming Languages. In *Proc. ACM Annual Conference (ACM '72)*, Vol. 2. 717–740. DOI `10.1145/800194.805852`. <https://homepages.inf.ed.ac.uk/wadler/papers/papers-we-love/reynolds-definitional-interpreters-1972.pdf>
- Tarmo Uustalu and Varmo Vene. 2008. Comonadic Notions of Computation. *Electronic Notes in Theoretical Computer Science* 203, 5 (June 2008), 263–284. DOI `10.1016/j.entcs.2008.05.029`. <https://openalex.org/works/W2114991657>
- Tomas Petricek, Dominic Orchard, and Alan Mycroft. 2014. Coeffects: A Calculus of Context-Dependent Computation. In *Proc. 19th ACM SIGPLAN International Conference on Functional Programming (ICFP '14)*. 123–135. DOI `10.1145/2628136.2628160`. <https://tomasp.net/academic/papers/structural/coeffects-icfp.pdf>
- Marco Gaboardi, Shin-ya Katsumata, Dominic Orchard, Flavien Breuvart, and Tarmo Uustalu. 2016. Combining Effects and Coeffects via Grading. In *Proc. 21st ACM SIGPLAN International Conference on Functional Programming (ICFP '16)*. 476–489. DOI `10.1145/2951913.2951939`. <https://cs-people.bu.edu/gaboardi/publication/GaboardiEtAlIicfp16.pdf>
- Jonathan Immanuel Brachthäuser, Philipp Schuster, and Klaus Ostermann. 2020. Effects as Capabilities: Effect Handlers and Lightweight Effect Polymorphism. *Proc. ACM on Programming Languages* 4, OOPSLA (Nov. 2020), Article 126, 30 pages. DOI `10.1145/3428194`. <https://pl.cs.uni-tuebingen.de/publications/brachthaeuser20effects/>
- Daniel Gratzer, G. A. Kavvos, Andreas Nuyts, and Lars Birkedal. 2021. Multimodal Dependent Type Theory. *Logical Methods in Computer Science* 17, 3 (2021), Paper 11, 67 pages. DOI `10.46298/lmcs-17(3:11)2021`. <https://arxiv.org/abs/2011.15021>
- Wenhao Tang, Leo White, Stephen Dolan, Daniel Hillerström, Sam Lindley, and Anton Lorenzen. 2025. Modal Effect Types. *Proc. ACM Program. Lang.* 9, OOPSLA1 (Apr. 2025), Article 120, 1130–1157. DOI `10.1145/3720476`. <https://arxiv.org/abs/2407.11816>
- Wenhao Tang and Sam Lindley. 2026. Rows and Capabilities as Modal Effects. *Proc. ACM Program. Lang.* 10, POPL (Jan. 2026), Article 32, 923–950. DOI `10.1145/3776674`. <https://arxiv.org/abs/2507.10301>

## 许可证

采用 MIT 许可证，详见 [LICENSE](LICENSE)。

©2026 [Hayabusa Cloud Co., Ltd.](https://code.hybscloud.com)
