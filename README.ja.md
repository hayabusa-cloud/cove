# cove

[![Go Reference](https://pkg.go.dev/badge/code.hybscloud.com/cove.svg)](https://pkg.go.dev/code.hybscloud.com/cove)
[![Benchmarks](https://github.com/hayabusa-cloud/cove/actions/workflows/benchmarks.yml/badge.svg)](https://github.com/hayabusa-cloud/cove/actions/workflows/benchmarks.yml)
[![Coverage Status](https://codecov.io/gh/hayabusa-cloud/cove/graph/badge.svg)](https://codecov.io/gh/hayabusa-cloud/cove)
[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)

[English](README.md) | [简体中文](README.zh-CN.md) | [Español](README.es.md) | **日本語** | [Français](README.fr.md)

Go の値や中断中の計算にコンテキストを明示的に関連付けます。

## 概要

`cove` は、現在のコンテキストで値を使ってよいか、計算を再開してよいかを判定する Go パッケージです。判定条件は呼び出し側で定義し、コンテキストが変わるたびに同じ条件で再判定できます。

ワーカーが 1 サイクルに 1 件だけレコードを読み取れるとします。プライマリノードのアドレスを調べるために、まず `primary` を検索してノード名 `node-7` を取得します。これでアドレスを調べるためのキーがわかりますが、すでにこのサイクルの読み取り上限に達しています。

[kont](https://code.hybscloud.com/kont) の中断オブジェクトは、保留中の検索とその結果を待つ計算を保持します。`step.View` はこのオブジェクトと残りの読み取り回数を組にします。次のサイクルで `WithContext(1)` を呼び出すと、同じ検索を保留したまま、残り回数を 1 回に設定した新しいビューが返ります。これでワーカーは `node-7` をキーにアドレスを取得できます。

## インストール

ルートパッケージは他のパッケージをインポートしません。

```bash
go get code.hybscloud.com/cove
```

検索の例を試すには、`step` とその依存先の `kont` をまとめてインストールします。

```bash
go get code.hybscloud.com/cove/step
```

Go のコード例はそれぞれ独立した関数の本体です。必要に応じて `fmt`、`code.hybscloud.com/cove` とそのサブパッケージ `expr`、`step`、`world`、および `code.hybscloud.com/kont` をインポートしてください。v0.2.1 からの変更点は[移行ガイド](agents/migration.md)を参照してください。

リポジトリのルートで次のコマンドを実行すると、各例を確認できます。

```bash
go test -timeout=120s -run '^Example' ./...
```

## コンテキストに応じたステップ実行

[2 回の検索を行う例](step/example_test.go)では、`kont.Phantom[string]` で応答の型を指定します。`kont.ExprBind` は最初の応答を次のキーとして `get` に渡します。ローカルのレコードを読む前に、その都度 `PendingIf` で残り回数を確認します。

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

どちらのサイクルも終了時の残り回数はゼロです。1 回目は `Completed()` が `false` を返すので、ワーカーは `pending = pending.WithContext(1)` で新しいビューを保存します。2 回目は `Completed()` が `true` を返します。結果がゼロ値や `nil` の場合も、このフラグで結果を使えるかどうかを判断できます。

コピーがいくつあっても、同じ中断オブジェクトを再開または破棄できるのは一度だけです。`ResumeWith` は計算を再開してからコンテキストを更新します。計算が完了したときも同様です。以降は返されたビューだけを使います。

操作を調べるには `step.Match` を使います。中断オブジェクトを排他的に扱える場合は、`step.Answer` でローカルの純粋関数を使い、型の合う応答を計算して渡せます。

応答がすでにある場合は、`step.ResumeIf` で渡してよいかを確認できます。`step.ResumeWhen` なら待機と最終的な拒否も区別できます。許可が得られなければ中断オブジェクトと応答は呼び出し側に残ります。[操作の再開](agents/resume.md)を参照してください。

## 要件

`Req[C]` はコンテキストに対する述語で、`req(ctx)` または `cove.Need(ctx, req)` で評価します。`bool` を返す `Cmd` はビューに対する要件です。`All` と `Any` は左から順に短絡評価します。引数なしで作った `All[C]()` の述語は常に `true` を、`Any[C]()` の述語は常に `false` を返します。

渡したオペランドのスライスは、使い終わるまで変更しないでください。短絡評価で飛ばされる分岐でも、`nil` の述語や未設定の `expr.Req` は無効です。既定値は、述語なら `OrDefault`、式の木なら `expr.OrDefault` で指定します。

[変換の例](bridge_test.go)では、`kont.Reify` と `kont.Reflect` で計算の表現を変えます。`expr.Atom` と `Predicate()` で作った述語を使い、同じ応答を渡すために残り回数を 2 回確認します。条件を満たすのは 2 回目だけなので、計算は一度だけ再開します。

## 条件付きの値

パケットの送信には、残り回数と送信許可の両方が必要です。`Pullback` を使うと、整数に対する述語を `Budget` フィールドの判定に再利用できます。`Guard` は両方の要件をまとめてパケットに関連付け、`IntoView` は値を使う時点で要件を確認します。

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

`GuardRule` は名前付きの規則を値とともに保持します。`MapChecked` と `MapGuarded` はすぐに値を変換します。条件を満たさない場合に計算を省くには `ApplyIf` を使います。[要件の選択](agents/requirements.md)を参照してください。

### 式の木と名前付きの規則

`expr.Fold` で[木の各ノードを調べる](expr/req_test.go)ことができます。`Predicate()` は元の木を評価する関数を返します。繰り返し評価する場合、[`expr.Compile`](expr/compile_test.go) を使うと、オペランドのスライスを保持せずに評価順序と短絡評価の振る舞いを保てます。どちらも述語と、述語が取り込んだデータを共有します。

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

ここでは残り回数の条件を満たしていますが、送信許可がありません。`CheckRules` は最初に満たさなかった規則を報告し、その規則を含めて 2 件と数えます。満たさなかった規則をすべて順に記録するには `AppendFailures` を使います。

## ビューの操作

`Observe(ctx, value)` は `View[C, A]` を作ります。`Ask` はコンテキストを、`Extract` は値を読み取ります。`C` の型制約 `Ambient` も `A` の型制約 `Focus` も、任意の Go の型を受け付けます。

返されるビューで、`Map` と `Replace` は値だけを、`MapContext` と `WithContext` はコンテキストだけを変更します。[パケットの例](example_test.go)では、`MapContext` で空き容量を、`Map` でペイロードのサイズを計算します。ビューのコピーは参照先のメモリを共有します。

## コマンド

`Cmd[C, A, B]` は `View[C, A]` を受け取り、型 `B` の値を返します。`cmd(v)` または `cove.Run(v, cmd)` で呼び出せます。`LiftCmd` は値だけを必要とする関数をコマンドに変換します。

`Compose(format, increment)` は最初に `increment` を実行し、新しい値 `42` と元の残り回数 `8` を `format` に渡します。

```go
v := cove.Observe(8, 41)
increment := cove.LiftCmd[int](func(n int) int { return n + 1 })
format := func(v cove.View[int, int]) string {
	return fmt.Sprintf("budget=%d value=%d", v.Ask(), v.Extract())
}
fmt.Println(cove.Run(v, cove.Compose(format, increment))) // budget=8 value=42
```

## 実行、待機、打ち切り

`Decide(ready, possible)` は `ready` が成り立つと `Permit` を返します。操作を実行できるのはこの場合だけです。それ以外の場合は `possible` を調べます。`true` なら待機します（ゼロ値の `Hold`）。`false` なら今回の試行ではもう機会がありません（`Reject`）。ここでは時刻 3 にだけ送信できます。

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

`Conjoin` は最初の `Reject` で、`Disjoin` は最初の `Permit` で評価を止めます。どちらも `Hold` の後は評価を続けます。

時刻 0 に判定すると、時刻 1 から使える送信枠は `Hold`、時刻 1 に失効する許可は `Permit` になります。`Conjoin` の結果は `Hold` です。判定の前に[区間の共通部分を求める](example_test.go)と、重なりがないとわかり、すぐに `Reject` を返せます。

`Choose` は選んだ分岐だけを実行します。`ApplyWhen` は `Permit` のときだけコマンドを実行します。`ExplainAll` と `ExplainAny` は、1 回の評価で[判定を決めた条件](example_test.go)を示します。

[イベントの例](temporal_example_test.go)では、呼び出し側が古いイベントを除外します。`RefreshAfter` は [tempo](https://code.hybscloud.com/tempo) の状態を進め、新しい観測結果でビューを更新します。どちらの具体型も変わりません。操作を実行するまで観測結果が有効であることを保証し、変化があれば再度確認してください。再試行の手配と、受理済みの操作が使うリソースの解放は呼び出し側が担います。

## ステップ添字付き Kripke モデル

ここでいう世界とは、規則に従って変化するコンテキストです。`world.Preorder[C]` の `C` はコンテキストの型です。型制約 `cove.World` は Go のあらゆる型を受け入れます。呼び出し側は反射性と推移性を満たす関係を指定して、許される変化を定めます。この例ではバージョン番号は同じ値にとどまるか、増加します。

```go
order := world.Preorder[int](func(w, next int) bool { return w <= next })
started := world.Force(order, func(w int) bool { return w > 0 })
edge := world.Transition[int]{Before: 0, After: 1}
fmt.Println(order.Extends(edge.Before, edge.After))       // true
fmt.Println(started.Holds(edge.Before))                   // false
fmt.Println(started.MonotoneAt(edge.Before, edge.After))  // true
fmt.Println(started.HoldsAcross(edge.Before, edge.After)) // false
```

`MonotoneAt` は、遷移前に成り立つ要件が遷移後も成り立つかを調べます。バージョン 0 では `started` が偽なので、この含意は真です。`HoldsAcross` が真になるには、遷移が許され、かつ遷移の前後で要件が成り立つ必要があります。

[再開回数を制限する](agents/worlds.md)場合、`world.Frontier` は単一の前順序を使い続けます。残りの再開回数は `f.Point().Index` で確認できます。最初の観測では回数を消費しません。操作を依頼する前に `CanResumeTo` を使うと、回数を減らさずに遷移の可否を確認できます。`ResumeTo` が成功するたびに、最後の応答も含めて 1 回分を消費します。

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

この操作はバージョン 2 を読み取り、バージョン 3 で完了します。残りの再開回数はゼロです。`CheckCompleted` には同じ計算の実際の結果と最終的な `world.Frontier` を渡します。

## 形式的構造

コンテキストの型 `C` を固定すると、`View[C, A]` は環境コモナド `W_C(A) = C × A` をなします。余単位 `ε = π₂` は値を取り出します。`Duplicate` は `δ(c, a) = (c, (c, a))` を実装します。`Extend(v, f)` は元のコンテキストと `f(v)` を組にします。これにより、`ExtractCmd` を恒等射とする coKleisli 合成 `Compose(g, f)(v) ≈ g(Extend(v, f))` が得られます。

[ビューの法則](view_test.go)はコンテキストが安定し、コールバックがすべての入力で定義された純粋関数であることを前提とします。`≈` は観測同値を表し、スライスや関数など Go で直接比較できない値にも使えます。

| 法則 | 等式 |
|---|---|
| 余単位律 | `Duplicate(v).Extract() ≈ v` |
| 恒等律 | `Extend(v, ExtractCmd) ≈ v` |
| 結合律 | `Extend(Extend(v, f), g) ≈ Extend(v, Compose(g, f))` |

射影 `f: C → D` によって、`D` 上の要件を `C` 上に引き戻せます。述語と射影が純粋なら `Pullback(p, f)(c) == p(f(c))` が成立します。`expr.Pullback` は `expr.All`、`expr.Any`、`expr.Not` に対して分配されます。評価時に各原子を訪れるたびに、射影を 1 回呼び出します。

## 対応環境

パッケージ cove は Go のみで実装されており、Go 1.27 以降が必要です。[ベンチマークガイド](BENCHMARKS.md)では、負荷の設定、計測コマンド、メモリ割り当ての計測範囲について説明しています。

## 参考文献

- John C. Reynolds. 1972. Definitional Interpreters for Higher-Order Programming Languages. In *Proc. ACM Annual Conference (ACM '72)*, Vol. 2. 717–740. DOI `10.1145/800194.805852`. <https://homepages.inf.ed.ac.uk/wadler/papers/papers-we-love/reynolds-definitional-interpreters-1972.pdf>
- Tarmo Uustalu and Varmo Vene. 2008. Comonadic Notions of Computation. *Electronic Notes in Theoretical Computer Science* 203, 5 (June 2008), 263–284. DOI `10.1016/j.entcs.2008.05.029`. <https://openalex.org/works/W2114991657>
- Tomas Petricek, Dominic Orchard, and Alan Mycroft. 2014. Coeffects: A Calculus of Context-Dependent Computation. In *Proc. 19th ACM SIGPLAN International Conference on Functional Programming (ICFP '14)*. 123–135. DOI `10.1145/2628136.2628160`. <https://tomasp.net/academic/papers/structural/coeffects-icfp.pdf>
- Marco Gaboardi, Shin-ya Katsumata, Dominic Orchard, Flavien Breuvart, and Tarmo Uustalu. 2016. Combining Effects and Coeffects via Grading. In *Proc. 21st ACM SIGPLAN International Conference on Functional Programming (ICFP '16)*. 476–489. DOI `10.1145/2951913.2951939`. <https://cs-people.bu.edu/gaboardi/publication/GaboardiEtAlIicfp16.pdf>
- Jonathan Immanuel Brachthäuser, Philipp Schuster, and Klaus Ostermann. 2020. Effects as Capabilities: Effect Handlers and Lightweight Effect Polymorphism. *Proc. ACM on Programming Languages* 4, OOPSLA (Nov. 2020), Article 126, 30 pages. DOI `10.1145/3428194`. <https://pl.cs.uni-tuebingen.de/publications/brachthaeuser20effects/>
- Daniel Gratzer, G. A. Kavvos, Andreas Nuyts, and Lars Birkedal. 2021. Multimodal Dependent Type Theory. *Logical Methods in Computer Science* 17, 3 (2021), Paper 11, 67 pages. DOI `10.46298/lmcs-17(3:11)2021`. <https://arxiv.org/abs/2011.15021>
- Wenhao Tang, Leo White, Stephen Dolan, Daniel Hillerström, Sam Lindley, and Anton Lorenzen. 2025. Modal Effect Types. *Proc. ACM Program. Lang.* 9, OOPSLA1 (Apr. 2025), Article 120, 1130–1157. DOI `10.1145/3720476`. <https://arxiv.org/abs/2407.11816>
- Wenhao Tang and Sam Lindley. 2026. Rows and Capabilities as Modal Effects. *Proc. ACM Program. Lang.* 10, POPL (Jan. 2026), Article 32, 923–950. DOI `10.1145/3776674`. <https://arxiv.org/abs/2507.10301>

## ライセンス

MIT ライセンスです。詳しくは [LICENSE](LICENSE) を参照してください。

©2026 [Hayabusa Cloud Co., Ltd.](https://code.hybscloud.com)
