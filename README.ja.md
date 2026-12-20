# cove

[![Go Reference](https://pkg.go.dev/badge/code.hybscloud.com/cove.svg)](https://pkg.go.dev/code.hybscloud.com/cove)
[![Benchmarks](https://github.com/hayabusa-cloud/cove/actions/workflows/benchmarks.yml/badge.svg)](https://github.com/hayabusa-cloud/cove/actions/workflows/benchmarks.yml)
[![Coverage Status](https://codecov.io/gh/hayabusa-cloud/cove/graph/badge.svg)](https://codecov.io/gh/hayabusa-cloud/cove)
[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)

[English](README.md) | [简体中文](README.zh-CN.md) | [Español](README.es.md) | **日本語** | [Français](README.fr.md)

Go の値や中断中の計算にコンテキストを明示的に関連付けます。

## 概要

Go パッケージ cove は、現在のコンテキストのもとで計算を次のステップに進めてよいかを判定するライブラリです。コンテキストには、たとえばワーカーが今回の処理サイクルであと何回検索できるかを表す整数を使えます。

プライマリノードのアドレスを調べるには、まずノード名を検索し、その名前をキーにもう一度検索する必要があるとします。1 サイクルに 1 回しか検索できなければ、2 回目の検索は次のサイクルまで待つことになります。

[kont](https://code.hybscloud.com/kont) の *サスペンション* は、保留中の操作と、応答を受け取った後に実行する計算の続きを保持します。`cove.SuspensionView` はこのサスペンションに検索の残り回数を関連付けます。残り回数がゼロになっても、ワーカーは 2 回目の検索を保留したまま次のサイクルで回数を補充し、最初の検索を繰り返さずに処理を終えられます。

## インストール

```bash
go get code.hybscloud.com/cove
```

以下の例では `fmt` と `code.hybscloud.com/cove` を使います。サスペンションを扱う例では `code.hybscloud.com/kont` も使います。

## コンテキストを伴うステップ実行

この[実行例](example_test.go#L75)では、どちらのレコードもローカルにあります。`kont.Phantom[string]` は検索の応答の型を宣言します。`kont.ExprBind` によって、最初の応答が 2 回目の検索のキーになります。ワーカーは各レコードを読み取る前に残り回数を確認します。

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

最初の検索が終わると、`step` はキー `node-7` と残り回数 0 を保持しています。条件を満たさないと `CheckSuspension` はビューのゼロ値を返すため、ワーカーは元の `step` を保持します。`WithContextSuspension` で同じ検索の残り回数を補充できます。最後の応答を受け取ると残り回数は再びゼロになりますが、今度は計算が完了しています。

### ステップの結果を読む

| 観測結果 | 呼び出し側の処理 |
|---|---|
| `step.Suspension == nil` | 返された結果を使います。`step.Ask()` で最終コンテキストも取得できます。 |
| 操作が保留中で、条件を満たさない | 後で再確認するために元のサスペンションを保持するか、`Discard` で破棄します。 |
| 操作が保留中で、条件を満たす | `Op()` で操作を確認して処理します。応答を渡して一度だけ再開し、返された次のビューだけを保持します。 |

計算の完了と操作の許可は別々に判定します。`CheckSuspension` と `CheckSuspensionExpr` が調べるのは、サスペンションが nil の場合も、渡されたコンテキストの条件だけです。保留中のステップが `A` のゼロ値を返すこともあります。完了時の結果が nil のときも `A` のゼロ値になります。型付きの nil がインターフェースに入っている場合は、その動的な型が保持されます。

ビューをコピーしても、サスペンションはすべてのコピーで共有されます。いずれかのコピーで再開または破棄すると、ほかのコピーからも使えなくなります。スケジューリングと再試行は呼び出し側が担当します。`Discard` を呼んだ場合も、外部リクエストの完了処理や借りたリソースの返却は別途必要です。

### コンテキストを引き継ぐ

- `StepWith` は `kont.Cont` が結果を返すか、最初の操作を要求するまで実行します。`StepExprWith` は `kont.Expr` に対して同じ処理を行います。コンテキストを付けずにサスペンションを取得するには `Step` または `StepExpr` を使います。
- `ObserveSuspension` は既存のサスペンションにコンテキストを関連付けます。`MapContextSuspension` はコンテキストを変換し、`WithContextSuspension` は置き換えます。いずれも保留中の操作はそのままです。
- `Resume` はコンテキストを引き継ぎます。`ResumeWith` はまず計算を進め、その後にコンテキストを変換します。計算が完了するステップでも同様です。再開に許可が必要であれば、**呼び出す前**に確認します。

`Reify` は `Cont` を実行し、最初の結果または操作までの 1 回分の実行を取り出します。完了した結果は再利用できます。操作が保留中の場合は、コピーも `Reflect` を通した計算も同じ 1 回分の実行を共有します。これを 2 回ステップ実行すると panic が発生します。もう一度実行するには、再利用可能な元の計算に対して改めて `Reify` を呼びます。

### 最新の状態を確認する

[イベントの例](temporal_example_test.go)では、第 7 世代が実行可能な状態にあり、かつ同じ世代の前提となる処理が完了している必要があります。どちらのイベントが先に届いても構いません。サスペンションの所有者は [tempo](https://code.hybscloud.com/tempo) の `tempo.Both` で独立した 2 つの条件を組み合わせ、世代が一致するイベントだけを `state = state.Step(event)` で反映し、`state.Observe()` を `CheckSuspension` に渡します。

| イベント | 判断 |
|---|---|
| 第 6 世代の前提処理が完了 | 古い完了通知を無視します。 |
| 第 7 世代の準備が完了 | 同じ世代の完了通知を待ちます。 |
| 第 7 世代の前提処理が完了 | 引き続き実行可能なら計算を再開し、`42` を得ます。 |

コールバックから再入する場合も、条件を確認してから許可された操作を実行するまで、その条件が保たれるようにします。

I/O 操作では、[takt](https://code.hybscloud.com/takt) に確認済みのビューを直接渡して操作を実行できます。セッションでは、[sess](https://code.hybscloud.com/sess) にビュー内のサスペンションと対応するエンドポイントを渡します。`iox.ErrWouldBlock` の場合、`takt.AdvanceSuspension` と `sess.Advance` は保留中の同じサスペンションを返します。再試行の前に最新の状態で条件を再確認します。応答を待つ間の所有権については[再開のガイド](agents/resume.md)を参照してください。

## 要件

`Req[C]` は `func(C) bool` 型の述語で、`Need` で評価します。`ReqExpr[C]` は論理式の構造をデータとして保持し、個々の述語には Go の関数を使います。この構造を評価するのが `NeedExpr` です。

| 条件 | 述語 | 式 |
|---|---|---|
| すべて成立 | `All` | `ExprAll` |
| 少なくとも 1 つ成立 | `Any` | `ExprAny` |
| 否定 | `Not` | `ExprNot` |
| 常に真、常に偽 | `True`、`False` | `ExprTrue`、`ExprFalse` |

どちらの形式も左から右へ短絡評価します。空の論理積は真、空の論理和は偽です。複数のオペランドを渡すと、コンストラクターは渡されたスライスを保持します。要件を使う間はその要素を変更しないでください。

nil の `Req` と `ReqExpr` のゼロ値はどちらも真になります。`ReflectReq` は式を述語に変換します。`ReifyReq` は述語の内部構造を展開せず、1 つの原子として包みます。`ReifyReq` と `ExprAtom` には nil 以外の述語を渡してください。nil の原子を評価すると panic が発生します。

操作に必要な事実を直接表す述語を選びます。結果がまだ分からない段階でも `Not(delivered)` は成立します。拒否が確認できた場合に限って再試行するには、拒否を示す情報が必要です。

## 条件付きの値

パケットを送るには、残り回数があり、かつ送信が許可されている必要があります。`Pullback` は整数に対する判定をコンテキストの残り回数フィールドに適用できるようにします。`Guard` は両方の要件をまとめてパケットに関連付け、`IntoView` は値を使う時点でその要件を確認します。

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

どの条件を満たさなかったかを示すには、`Require` または `RequireExpr` で各条件に名前を付けます。`CheckRules` と `CheckRulesExpr` は最初の失敗で評価を止めます。この例では残り回数の確認に成功し、2 番目のルールが失敗として報告されます。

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

`Guard` は `Checked` を返します。`GuardRule` は `Guarded` を返し、その `IntoView` の成否は `report.OK()` で確認できます。どちらも失敗時はビューのゼロ値を返します。`GuardExpr` と `GuardRuleExpr` はそれぞれ対応する式形式を受け取ります。

`MapChecked` と `MapGuarded` は値を直ちに変換し、条件は評価せずに保持します。`PullbackChecked` と `PullbackGuarded` はコンテキストを適合させます。これらの関数には `Expr` 版もあります。[要件の選び方](agents/requirements.md)も参照してください。

## ビューの操作

`Observe(ctx, value)` は `View[C, A]` を作ります。`Ask` はコンテキストを、`Extract` は値を読み取ります。`Map` と `Replace` は返すビューの値を変更し、`MapContext` と `WithContext` はコンテキストを変更します。ビューのコピーは参照先のメモリを共有します。

## コマンド

`Cmd[C, A, B]` は `View[C, A]` を読み取り、型 `B` の値を返します。`LiftCmd` は値だけを必要とする関数をコマンドに変換します。`Compose(format, increment)` では最初に値を 1 増やし、その新しい値と元の残り回数を使って文字列を組み立てます。

```go
v := cove.Observe(8, 41)
increment := cove.LiftCmd[int](func(n int) int { return n + 1 })
format := func(v cove.View[int, int]) string {
	return fmt.Sprintf("budget=%d value=%d", v.Ask(), v.Extract())
}
fmt.Println(cove.Run(v, cove.Compose(format, increment))) // budget=8 value=42
```

## ステップ添字付き Kripke モデル

コンテキストにどのような変化を許すかを記述するときは、コンテキストを一つの *世界* とみなします。`Preorder` は世界の間の反射的かつ推移的な関係を定めます。たとえば、バージョン番号は同じままか増加するものとします。

```go
order := cove.Preorder[int](func(w, next int) bool { return w <= next })
started := cove.Force(order, func(w int) bool { return w > 0 })
edge := cove.Transition[int]{Before: 0, After: 1}
fmt.Println(cove.CheckTransition(order, edge))          // true
fmt.Println(started.MonotoneAt(0, 1))                   // true
fmt.Println(cove.CheckForcingTransition(started, edge)) // false
```

0 から 1 への遷移は許されます。`MonotoneAt` が確認するのは含意です。バージョン 0 では `started` が偽なので、引き継ぐべき事実はありません。`CheckForcingTransition` は遷移が許され、**かつ**遷移の前後で事実が成立することを求めます。`CheckInvariantTransition` は前順序と述語を受け取って同じ判定を行います。`ForceExpr` は前順序と要件の式を組み合わせます。

`ReflexiveAt` と `TransitiveAt` が調べるのは指定した入力だけです。モデル全体の法則は別途示す必要があります。`DiscreteWorlds` は Go の等値比較を使うため、すべての世界が自分自身と等しくなければなりません。`TotalWorlds` はすべての世界の組を許します。取り消される可能性のある許可は、その都度確認します。

### 再開回数を制限する

`StepIndex` は経過時間とは独立した論理上の残りステップ数です。`StepWithIndex` と `StepExprWithIndex` は、計算がすぐに戻る場合も含め、最初の観測ではステップを消費しません。再開するたびに 1 ステップを消費します。この例では残りがゼロなら保留中の読み取りを破棄します。`ResumeTo` は指定した次の世界が現在の世界の拡張であることも確認します。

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

読み取りはバージョン 2 を返し、世界はバージョン 3 に進み、残りステップ数はゼロになります。この関係では、読み取ったバージョンが非負で、現在のバージョンからその値を引いた差が `n` 以上であることを求めます。`CheckCompletedRelation` は、最終的な世界と添字で渡された値を検査します。計算が実際に返した結果を渡してください。

`CheckRelation` は `IndexedView` を検査します。`WeakenIndexedView` と `WeakenIndexedSuspension` では、添字を維持するか小さくできます。`Later(r)` は添字ゼロで常に成立し、添字 `n+1` では `r` を添字 `n` で検査します。[遷移のガイド](agents/worlds.md)と[添字付きのテスト](kripke_test.go)も参照してください。

## 形式的構造

コンテキストの型 `C` を固定すると、`View[C, A]` は環境コモナド `W_C(A) = C × A` をなします。余単位 `ε = π₂` は値を取り出します。`Duplicate` は `δ(c, a) = (c, (c, a))` を実装します。`Extend(v, f)` は元のコンテキストと `f(v)` を組にします。これにより、`ExtractCmd` を恒等射とする coKleisli 合成 `Compose(g, f)(v) ≈ g(Extend(v, f))` が得られます。

[ビューの法則](view_test.go)はコンテキストが安定し、コールバックがすべての入力で定義された純粋関数であることを前提とします。`≈` は観測同値を表し、スライスや関数など Go で直接比較できない値にも使えます。

| 法則 | 等式 |
|---|---|
| 余単位律 | `Duplicate(v).Extract() ≈ v` |
| 恒等律 | `Extend(v, ExtractCmd) ≈ v` |
| 結合律 | `Extend(Extend(v, f), g) ≈ Extend(v, Compose(g, f))` |

射影 `f: C → D` によって、`D` 上の要件を `C` 上に引き戻せます。述語と射影が純粋なら `Need(c, Pullback(p, f)) == Need(f(c), p)` が成立します。`ExprPullback` は `ExprAll`、`ExprAny`、`ExprNot` に対して分配されます。評価が到達する原子ごとに射影を呼び出すことがあります。

## 対応環境

パッケージ cove は Go のみで実装されており、Go 1.27 以降が必要です。[ベンチマークガイド](BENCHMARKS.md)では、負荷の設定、計測コマンド、メモリ割り当ての計測範囲について説明しています。

## 参考文献

- John C. Reynolds. 1972. Definitional Interpreters for Higher-Order Programming Languages. In *Proc. ACM Annual Conference (ACM '72)*. 717–740. <https://doi.org/10.1145/800194.805852>
- Tarmo Uustalu and Varmo Vene. 2008. Comonadic Notions of Computation. *Electronic Notes in Theoretical Computer Science* 203, 5 (June 2008), 263–284. <https://doi.org/10.1016/j.entcs.2008.05.029>
- Tomas Petricek, Dominic Orchard, and Alan Mycroft. 2014. Coeffects: A Calculus of Context-Dependent Computation. In *Proc. 19th ACM SIGPLAN International Conference on Functional Programming (ICFP '14)*. 123–135. <https://tomasp.net/academic/papers/structural/coeffects-icfp.pdf>
- Marco Gaboardi, Shin-ya Katsumata, Dominic Orchard, Flavien Breuvart, and Tarmo Uustalu. 2016. Combining Effects and Coeffects via Grading. In *Proc. 21st ACM SIGPLAN International Conference on Functional Programming (ICFP '16)*. 476–489. <https://doi.org/10.1145/2951913.2951939>
- Jonathan Immanuel Brachthäuser, Philipp Schuster, and Klaus Ostermann. 2020. Effects as Capabilities: Effect Handlers and Lightweight Effect Polymorphism. *Proc. ACM on Programming Languages* 4, OOPSLA (Nov. 2020), Article 126, 30 pages. <https://se.cs.uni-tuebingen.de/publications/brachthaeuser20effekt.pdf>
- Daniel Gratzer, G. A. Kavvos, Andreas Nuyts, and Lars Birkedal. 2021. Multimodal Dependent Type Theory. *Logical Methods in Computer Science* 17, 3 (2021), Paper 11, 67 pages. <https://doi.org/10.46298/lmcs-17(3:11)2021>
- Wenhao Tang, Leo White, Stephen Dolan, Daniel Hillerström, Sam Lindley, and Anton Lorenzen. 2025. Modal Effect Types. *Proc. ACM Program. Lang.* 9, OOPSLA1 (Apr. 2025), Article 120, 1130–1157. <https://arxiv.org/abs/2407.11816>
- Wenhao Tang and Sam Lindley. 2026. Rows and Capabilities as Modal Effects. *Proc. ACM Program. Lang.* 10, POPL (Jan. 2026), 923–950. <https://arxiv.org/abs/2507.10301>

## ライセンス

MIT ライセンスです。詳しくは [LICENSE](LICENSE) を参照してください。

©2026 [Hayabusa Cloud Co., Ltd.](https://code.hybscloud.com)
