# cove

[![Go Reference](https://pkg.go.dev/badge/code.hybscloud.com/cove.svg)](https://pkg.go.dev/code.hybscloud.com/cove)
[![Benchmarks](https://github.com/hayabusa-cloud/cove/actions/workflows/benchmarks.yml/badge.svg)](https://github.com/hayabusa-cloud/cove/actions/workflows/benchmarks.yml)
[![Coverage Status](https://codecov.io/gh/hayabusa-cloud/cove/graph/badge.svg)](https://codecov.io/gh/hayabusa-cloud/cove)
[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)

[English](README.md) | **简体中文** | [Español](README.es.md) | [日本語](README.ja.md) | [Français](README.fr.md)

在 Go 中为值和挂起的计算显式携带上下文。

## 概览

Go 语言库 cove 用于判断当前上下文是否允许计算继续执行下一步。上下文可以很简单，比如一个工作单元在本轮还可以查询几次。

假设查找主节点的地址需要两次查询。第一次查到主节点的名称，第二次用这个名称查找地址。如果每轮只允许查询一次，就得把第二次查询留到下一轮。

[kont](https://code.hybscloud.com/kont) 的*挂起对象*保存了待执行的操作，以及收到回复后要继续的计算。`cove.SuspensionView` 将挂起对象与剩余的查询额度放在一起。本轮额度用完时，调用方可以保留第二次查询，等到下一轮补充额度后继续，无需重新查询节点名称。

## 安装

```bash
go get code.hybscloud.com/cove
```

示例使用 `fmt` 和 `code.hybscloud.com/cove`。涉及挂起操作的示例还使用 `code.hybscloud.com/kont`。

## 上下文步进

在这个[可运行的示例](example_test.go#L75)中，两条记录都在本地。`kont.Phantom[string]` 声明查询的回复类型，`kont.ExprBind` 将第一次查询的结果用作第二次查询的键。每次读取记录前，调用方都会检查剩余额度。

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

第一次查询结束后，`step` 中的键为 `node-7`，剩余额度为零。`CheckSuspension` 在检查未通过时返回视图的零值，因此调用方保留原来的 `step`，再用 `WithContextSuspension` 为同一次查询补充额度。收到最后一次回复后，额度又降为零，此时计算已完成。

### 判断执行状态

| 观察结果 | 调用方的操作 |
|---|---|
| `step.Suspension == nil` | 使用返回的结果。`step.Ask()` 仍可读取最终上下文。 |
| 操作挂起，检查未通过 | 保留原挂起对象以便稍后再检查，或调用 `Discard` 放弃它。 |
| 操作挂起，检查通过 | 用 `Op()` 查看并处理操作。收到回复后恢复一次计算，只保留返回的新视图。 |

计算是否完成和当前条件是否允许执行，需要分别判断。即使挂起对象为 nil，`CheckSuspension` 和 `CheckSuspensionExpr` 也只检查传入的上下文。计算挂起时可能返回 `A` 的零值。计算完成时，nil 结果也会转换为 `A` 的零值，而接口中的有类型 nil 会保留其动态类型。

视图的所有副本共享同一个挂起对象。通过任一副本恢复或放弃计算，都会消耗这一次机会。调度和重试由调用方负责。即使调用了 `Discard`，调用方仍需单独处理外部请求的完成和借用资源的归还。

### 携带上下文

- `StepWith` 执行 `kont.Cont`，直到计算返回或遇到第一个操作。`StepExprWith` 对 `kont.Expr` 做同样的事。只需原始挂起对象时可用 `Step` 或 `StepExpr`。
- `ObserveSuspension` 为已有的挂起对象附加上下文。`MapContextSuspension` 变换上下文，`WithContextSuspension` 替换上下文。这三个函数都保留原来待执行的操作。
- `Resume` 保持上下文不变。`ResumeWith` 先推进计算，再变换上下文，最后一次返回也如此。如果恢复计算需要许可，请在调用**之前**检查。

`Reify` 执行一次 `Cont`，捕获首次返回的结果或第一个操作。已完成的结果可以复用。若计算仍处于挂起状态，所有副本以及通过 `Reflect` 得到的计算共享同一次调用。再次对它步进会引发 panic。要重新运行，请对原来可复用的计算再次调用 `Reify`。

### 检查当前状态

[事件示例](temporal_example_test.go)要求第 7 代操作处于就绪状态，且该代的前置任务已完成。这两个事件到达的顺序不限。调用方用 [tempo](https://code.hybscloud.com/tempo) 的 `tempo.Both` 组合两个独立条件，按代号筛选事件，再用 `state = state.Step(event)` 更新状态，并将 `state.Observe()` 传给 `CheckSuspension`。

| 事件 | 决策 |
|---|---|
| 第 6 代的前置任务完成 | 忽略过期的回执。 |
| 第 7 代就绪 | 继续等待本代的完成回执。 |
| 第 7 代的前置任务完成 | 如果仍然就绪，恢复计算，得到 `42`。 |

从检查开始到执行获准的操作为止，调用方都要保证条件成立，包括回调重入期间。

对于 I/O 操作，[takt](https://code.hybscloud.com/takt) 可以直接调度检查通过的视图。对于会话操作，[sess](https://code.hybscloud.com/sess) 接受视图中的挂起对象和对应的端点。遇到 `iox.ErrWouldBlock` 时，`takt.AdvanceSuspension` 和 `sess.Advance` 会返回原挂起对象。重试前请根据最新状态重新检查。[恢复计算指南](agents/resume.md)介绍了等待回复期间的所有权。

## 条件

`Req[C]` 是形如 `func(C) bool` 的谓词，由 `Need` 求值。`ReqExpr[C]` 用数据表示布尔结构，各个基本谓词仍是 Go 函数。`NeedExpr` 对该结构求值。

| 条件 | 谓词 | 表达式 |
|---|---|---|
| 全部成立 | `All` | `ExprAll` |
| 至少一个成立 | `Any` | `ExprAny` |
| 取反 | `Not` | `ExprNot` |
| 恒真或恒假 | `True`、`False` | `ExprTrue`、`ExprFalse` |

两种形式都从左向右短路求值。空合取为真，空析取为假。传入多个操作数时，构造函数会保留传入的切片。在使用该条件期间，请保持切片元素不变。

nil 的 `Req` 和零值 `ReqExpr` 均为真。`ReflectReq` 将表达式转换为谓词。`ReifyReq` 将谓词封装成一个不透明的原子。传给 `ReifyReq` 和 `ExprAtom` 的谓词必须非 nil。对 nil 原子求值会引发 panic。

谓词应直接表达操作所需的事实。结果尚不明确时，`Not(delivered)` 也成立。如果必须确认对方拒绝后才能重试，就需要明确的拒绝凭据。

## 带条件的值

发送数据包需要同时满足两个条件，即额度充足且已获得许可。`Pullback` 将针对整数的检查用于上下文的额度字段。`Guard` 把数据包与组合条件配对，`IntoView` 在使用时检查条件。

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

要说明检查失败的原因，可以用 `Require` 或 `RequireExpr` 给条件命名。`CheckRules` 和 `CheckRulesExpr` 在第一次失败时停止。这里额度检查通过，因此报告指出第二条规则未通过。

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

`Guard` 返回 `Checked` 值，`GuardRule` 返回 `Guarded` 值，后者的 `IntoView` 通过 `report.OK()` 表明检查是否通过。两者检查失败时都返回视图的零值。`GuardExpr` 和 `GuardRuleExpr` 接受对应的表达式形式。

`MapChecked` 和 `MapGuarded` 立即变换值，保留原条件且不对其求值。`PullbackChecked` 和 `PullbackGuarded` 用于适配上下文。这些函数也有 `Expr` 版本。详见[条件选择指南](agents/requirements.md)。

## 视图操作

`Observe(ctx, value)` 创建一个 `View[C, A]`。`Ask` 读取上下文，`Extract` 读取值。`Map` 和 `Replace` 修改返回视图中的值，`MapContext` 和 `WithContext` 修改其中的上下文。视图的副本共享所引用的存储空间。

## 命令

`Cmd[C, A, B]` 读取 `View[C, A]` 并返回一个 `B` 类型的值。`LiftCmd` 可以把只需要值的函数转换为命令。`Compose(format, increment)` 先执行加一操作，格式化函数随后读到新的值和原来的额度。

```go
v := cove.Observe(8, 41)
increment := cove.LiftCmd[int](func(n int) int { return n + 1 })
format := func(v cove.View[int, int]) string {
	return fmt.Sprintf("budget=%d value=%d", v.Ask(), v.Extract())
}
fmt.Println(cove.Run(v, cove.Compose(format, increment))) // budget=8 value=42
```

## 带步数索引的 Kripke 模型

要描述上下文允许怎样变化，可以把上下文看作一个*世界*。`Preorder` 定义世界之间满足自反性和传递性的关系。例如，版本号可以保持不变或递增。

```go
order := cove.Preorder[int](func(w, next int) bool { return w <= next })
started := cove.Force(order, func(w int) bool { return w > 0 })
edge := cove.Transition[int]{Before: 0, After: 1}
fmt.Println(cove.CheckTransition(order, edge))          // true
fmt.Println(started.MonotoneAt(0, 1))                   // true
fmt.Println(cove.CheckForcingTransition(started, edge)) // false
```

从 0 到 1 的转换符合这个顺序。`MonotoneAt` 检查的是蕴含关系。由于 `started` 在版本 0 时为假，因此没有需要保持的事实。`CheckForcingTransition` 则要求转换符合顺序，**并且**该事实在转换前后都成立。`CheckInvariantTransition` 直接接受预序和谓词，执行相同的检查。`ForceExpr` 将预序与条件表达式配对。

`ReflexiveAt` 和 `TransitiveAt` 检查给定的输入。模型的一般性质需要另行证明。`DiscreteWorlds` 使用 Go 的相等比较，因此每个世界都必须与自身相等。`TotalWorlds` 允许任意两个世界之间的转换。对于可以撤销的许可，每次都要根据最新状态检查。

### 限制恢复次数

`StepIndex` 表示可用的逻辑步数，与经过的时间无关。`StepWithIndex` 和 `StepExprWithIndex` 在首次观察时保留全部步数，即使计算立即返回也是如此。每次恢复消耗一步。本例中，如果没有剩余步数，调用方就放弃挂起的读取操作。`ResumeTo` 还会检查传入的下一个世界是否扩展了当前世界。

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

读取操作返回版本 2，世界前进到版本 3，剩余步数为零。这里的关系要求结果非负，并且比当前版本至少落后 `n` 个版本。`CheckCompletedRelation` 在最终的世界和步数索引上检查传入的值。请传入计算实际返回的结果。

`CheckRelation` 检查 `IndexedView`。`WeakenIndexedView` 和 `WeakenIndexedSuspension` 允许保持或减小索引。`Later(r)` 在索引为零时恒成立，在索引为 `n+1` 时检查索引 `n` 上的 `r`。详见[世界转换指南](agents/worlds.md)和[索引测试](kripke_test.go)。

## 形式结构

固定上下文类型 `C` 后，`View[C, A]` 构成环境余单子 `W_C(A) = C × A`。余单位 `ε = π₂` 提取值。`Duplicate` 实现 `δ(c, a) = (c, (c, a))`。`Extend(v, f)` 将原上下文与 `f(v)` 配对，由此得到以 `ExtractCmd` 为恒等命令的 coKleisli 复合 `Compose(g, f)(v) ≈ g(Extend(v, f))`。

[视图定律](view_test.go)假设上下文稳定，回调是对所有输入都有定义的纯函数。`≈` 表示观察等价，也适用于 Go 无法直接比较的值，如切片和函数。

| 定律 | 等式 |
|---|---|
| 余单位律 | `Duplicate(v).Extract() ≈ v` |
| 恒等律 | `Extend(v, ExtractCmd) ≈ v` |
| 结合律 | `Extend(Extend(v, f), g) ≈ Extend(v, Compose(g, f))` |

投影 `f: C → D` 可以把 `D` 上的条件拉回到 `C` 上。若谓词和投影都是纯函数，则 `Need(c, Pullback(p, f)) == Need(f(c), p)`。`ExprPullback` 对 `ExprAll`、`ExprAny` 和 `ExprNot` 满足分配律。每访问一个原子，都可能调用一次投影。

## 平台支持

cove 是纯 Go 包，需要 Go 1.27 或更高版本。[基准测试指南](BENCHMARKS.md)介绍了测试负载、测量命令和内存分配的统计范围。

## 参考文献

- John C. Reynolds. 1972. Definitional Interpreters for Higher-Order Programming Languages. In *Proc. ACM Annual Conference (ACM '72)*. 717–740. <https://doi.org/10.1145/800194.805852>
- Tarmo Uustalu and Varmo Vene. 2008. Comonadic Notions of Computation. *Electronic Notes in Theoretical Computer Science* 203, 5 (June 2008), 263–284. <https://doi.org/10.1016/j.entcs.2008.05.029>
- Tomas Petricek, Dominic Orchard, and Alan Mycroft. 2014. Coeffects: A Calculus of Context-Dependent Computation. In *Proc. 19th ACM SIGPLAN International Conference on Functional Programming (ICFP '14)*. 123–135. <https://tomasp.net/academic/papers/structural/coeffects-icfp.pdf>
- Marco Gaboardi, Shin-ya Katsumata, Dominic Orchard, Flavien Breuvart, and Tarmo Uustalu. 2016. Combining Effects and Coeffects via Grading. In *Proc. 21st ACM SIGPLAN International Conference on Functional Programming (ICFP '16)*. 476–489. <https://doi.org/10.1145/2951913.2951939>
- Jonathan Immanuel Brachthäuser, Philipp Schuster, and Klaus Ostermann. 2020. Effects as Capabilities: Effect Handlers and Lightweight Effect Polymorphism. *Proc. ACM on Programming Languages* 4, OOPSLA (Nov. 2020), Article 126, 30 pages. <https://se.cs.uni-tuebingen.de/publications/brachthaeuser20effekt.pdf>
- Daniel Gratzer, G. A. Kavvos, Andreas Nuyts, and Lars Birkedal. 2021. Multimodal Dependent Type Theory. *Logical Methods in Computer Science* 17, 3 (2021), Paper 11, 67 pages. <https://doi.org/10.46298/lmcs-17(3:11)2021>
- Wenhao Tang, Leo White, Stephen Dolan, Daniel Hillerström, Sam Lindley, and Anton Lorenzen. 2025. Modal Effect Types. *Proc. ACM Program. Lang.* 9, OOPSLA1 (Apr. 2025), Article 120, 1130–1157. <https://arxiv.org/abs/2407.11816>
- Wenhao Tang and Sam Lindley. 2026. Rows and Capabilities as Modal Effects. *Proc. ACM Program. Lang.* 10, POPL (Jan. 2026), 923–950. <https://arxiv.org/abs/2507.10301>

## 许可证

采用 MIT 许可证，详见 [LICENSE](LICENSE)。

©2026 [Hayabusa Cloud Co., Ltd.](https://code.hybscloud.com)
