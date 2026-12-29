# cove

[![Go Reference](https://pkg.go.dev/badge/code.hybscloud.com/cove.svg)](https://pkg.go.dev/code.hybscloud.com/cove)
[![Benchmarks](https://github.com/hayabusa-cloud/cove/actions/workflows/benchmarks.yml/badge.svg)](https://github.com/hayabusa-cloud/cove/actions/workflows/benchmarks.yml)
[![Coverage Status](https://codecov.io/gh/hayabusa-cloud/cove/graph/badge.svg)](https://codecov.io/gh/hayabusa-cloud/cove)
[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)

[English](README.md) | [简体中文](README.zh-CN.md) | [Español](README.es.md) | [日本語](README.ja.md) | **Français**

Un contexte explicite pour les valeurs et les calculs suspendus en Go.

## Vue d’ensemble

`cove` est un paquet Go qui permet de vérifier si le contexte actuel autorise l’utilisation d’une valeur ou la reprise d’un calcul. Vous définissez les conditions et pouvez les réévaluer lorsque le contexte change.

Supposons qu’une tâche ne puisse lire qu’un enregistrement par tour. Pour trouver l’adresse du nœud principal, elle consulte d’abord `primary` et obtient le nom du nœud, `node-7`. Elle sait désormais quel enregistrement contient l’adresse, mais elle a épuisé son budget de lecture pour ce tour.

Une suspension de [kont](https://code.hybscloud.com/kont) conserve la recherche à effectuer et le calcul qui en attend le résultat. `step.View` associe cette suspension au budget de lecture restant. Au tour suivant, `WithContext(1)` renvoie une nouvelle vue de la même recherche avec une lecture disponible. La tâche peut alors consulter `node-7` pour obtenir l’adresse.

## Installation

Le paquet racine n’importe aucun autre paquet.

```bash
go get code.hybscloud.com/cove
```

Pour l’exemple des deux recherches, installez `step` et sa dépendance `kont` en une seule commande.

```bash
go get code.hybscloud.com/cove/step
```

Chaque extrait Go constitue le corps d’une fonction distincte. Importez au besoin `fmt`, `code.hybscloud.com/cove`, ses sous-paquets `expr`, `step` et `world`, ainsi que `code.hybscloud.com/kont`. Le [guide de migration](agents/migration.md) décrit les changements depuis la version v0.2.1.

Depuis la racine du dépôt, exécutez les exemples avec la commande suivante.

```bash
go test -timeout=120s -run '^Example' ./...
```

## Exécution pas à pas avec un contexte

Dans l’[exemple des deux recherches](step/example_test.go), `kont.Phantom[string]` indique le type de réponse. `kont.ExprBind` transmet la première réponse à `get` comme clé de la recherche suivante. `PendingIf` vérifie le budget avant chaque lecture locale.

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

Le budget est nul à la fin de chaque tour. Après le premier, `Completed()` renvoie `false`. La tâche conserve alors la nouvelle vue avec `pending = pending.WithContext(1)`. Après le second, `Completed()` renvoie `true`. Ce booléen permet de savoir si le résultat est disponible, même s’il vaut zéro ou `nil`.

Quel que soit le nombre de copies, vous ne pouvez reprendre ou abandonner une suspension qu’une fois. `ResumeWith` reprend le calcul, puis actualise le contexte, même si le calcul se termine. Ne conservez que la vue renvoyée.

Utilisez `step.Match` pour examiner une opération. Si vous avez l’usage exclusif de la suspension, `step.Answer` calcule et transmet une réponse du type attendu à l’aide d’une fonction locale pure.

Si vous disposez déjà de la réponse, `step.ResumeIf` vérifie si vous pouvez la transmettre. `step.ResumeWhen` distingue aussi l’attente du refus définitif. Si la transmission est refusée, vous gardez la suspension et la réponse. Consultez le [guide de reprise](agents/resume.md).

## Conditions

Un `Req[C]` est un prédicat sur un contexte. Évaluez-le avec `req(ctx)` ou `cove.Need(ctx, req)`. Un `Cmd` qui renvoie un `bool` est une condition sur une vue. `All` et `Any` évaluent les conditions de gauche à droite et s’arrêtent dès que le résultat est connu. Sans argument, `All[C]()` renvoie un prédicat qui vaut toujours `true` et `Any[C]()` un prédicat qui vaut toujours `false`.

Gardez les tranches d’opérandes intactes pendant leur utilisation. Un prédicat `nil` ou une expression `expr.Req` non définie sont invalides, même dans une branche que l’évaluation ignorerait. Spécifiez une valeur par défaut avec `OrDefault` pour un prédicat ou `expr.OrDefault` pour un arbre.

Dans l’[exemple de conversion](bridge_test.go), `kont.Reify` et `kont.Reflect` changent la représentation du calcul. Un prédicat construit avec `expr.Atom` et `Predicate()` vérifie deux fois le budget pour la même réponse. La première vérification échoue. La seconde réussit et le calcul reprend une seule fois.

## Valeurs soumises à une condition

L’envoi d’un paquet exige à la fois un budget suffisant et une autorisation. `Pullback` permet de réutiliser un prédicat sur les entiers pour vérifier le champ `Budget`. `Guard` associe la condition composée au paquet. `IntoView` la vérifie au moment d’utiliser la valeur.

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

`GuardRule` conserve une règle nommée avec la valeur. `MapChecked` et `MapGuarded` transforment la valeur immédiatement. Pour éviter le calcul si la vérification échoue, utilisez `ApplyIf`. Consultez le [guide des conditions](agents/requirements.md).

### Arbres d’expressions et règles nommées

Utilisez `expr.Fold` pour [examiner chaque nœud](expr/req_test.go). `Predicate()` renvoie une fonction qui évalue l’arbre d’origine. Pour les vérifications répétées, [`expr.Compile`](expr/compile_test.go) préserve l’ordre d’évaluation et le court-circuit sans retenir les tranches d’opérandes. Les deux formes partagent les prédicats et les données qu’ils capturent.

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

Ici, le budget suffit mais l’autorisation manque. `CheckRules` indique la première règle qui échoue et compte les deux vérifications. Utilisez `AppendFailures` pour recueillir tous les échecs dans l’ordre.

## Opérations sur les vues

`Observe(ctx, value)` crée une vue `View[C, A]`. `Ask` lit le contexte et `Extract` extrait la valeur. Les contraintes de type `Ambient` pour `C` et `Focus` pour `A` acceptent tous les types Go.

Dans la vue renvoyée, `Map` et `Replace` changent uniquement la valeur, tandis que `MapContext` et `WithContext` changent uniquement le contexte. Dans l’[exemple du paquet de données](example_test.go), `MapContext` calcule l’espace disponible et `Map` la taille de la charge utile. Les copies partagent la mémoire à laquelle leurs champs font référence.

## Commandes

Une commande `Cmd[C, A, B]` reçoit une vue `View[C, A]` et renvoie un résultat de type `B`. Appelez-la avec `cmd(v)` ou `cove.Run(v, cmd)`. `LiftCmd` adapte une fonction qui n’a besoin que de la valeur.

`Compose(format, increment)` exécute d’abord `increment`, puis transmet à `format` la nouvelle valeur `42` et le budget initial de `8`.

```go
v := cove.Observe(8, 41)
increment := cove.LiftCmd[int](func(n int) int { return n + 1 })
format := func(v cove.View[int, int]) string {
	return fmt.Sprintf("budget=%d value=%d", v.Ask(), v.Extract())
}
fmt.Println(cove.Run(v, cove.Compose(format, increment))) // budget=8 value=42
```

## Agir, attendre ou renoncer

`Decide(ready, possible)` évalue d’abord `ready`. Si la condition est remplie, la fonction renvoie `Permit`, la seule décision qui autorise l’action. Sinon, elle évalue `possible`. Si le résultat est `true`, il faut attendre (`Hold`, la valeur zéro). S’il est `false`, il ne reste aucune possibilité pour cette tentative (`Reject`). Ici, l’envoi ne peut avoir lieu qu’à l’instant 3.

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

`Conjoin` s’arrête au premier `Reject` et `Disjoin` au premier `Permit`. Les deux fonctions poursuivent l’évaluation après `Hold`.

À l’instant 0, le crédit disponible à partir de l’instant 1 donne `Hold` et l’autorisation qui expire à l’instant 1 donne `Permit`. `Conjoin` renvoie `Hold`. Si vous [calculez l’intersection des intervalles](example_test.go) avant de décider, vous constatez qu’elle est vide et obtenez aussitôt `Reject`.

`Choose` exécute uniquement la branche choisie. `ApplyWhen` exécute une commande uniquement sur `Permit`. Utilisez `ExplainAll` ou `ExplainAny` pour [identifier la vérification décisive](example_test.go) en un seul passage.

Dans l’[exemple avec événements](temporal_example_test.go), le code appelant écarte les événements obsolètes. `RefreshAfter` fait avancer l’état de [tempo](https://code.hybscloud.com/tempo) et actualise la vue à partir de la nouvelle observation, en conservant les deux types concrets. Veillez à ce que l’observation reste valable jusqu’à l’action et répétez la vérification si elle change. Il vous revient de planifier les nouvelles tentatives et de libérer les ressources des opérations acceptées.

## Modèle de Kripke indexé par le nombre de pas

Un monde est un contexte qui peut évoluer selon une règle. Dans `world.Preorder[C]`, `C` est le type du contexte. Sa contrainte, `cove.World`, accepte tout type Go. Vous définissez les changements autorisés par une relation réflexive et transitive. Ici, le numéro de version peut rester le même ou augmenter.

```go
order := world.Preorder[int](func(w, next int) bool { return w <= next })
started := world.Force(order, func(w int) bool { return w > 0 })
edge := world.Transition[int]{Before: 0, After: 1}
fmt.Println(order.Extends(edge.Before, edge.After))       // true
fmt.Println(started.Holds(edge.Before))                   // false
fmt.Println(started.MonotoneAt(edge.Before, edge.After))  // true
fmt.Println(started.HoldsAcross(edge.Before, edge.After)) // false
```

`MonotoneAt` vérifie qu’une condition vraie avant la transition le resterait ensuite. À la version 0, `started` est faux, donc l’implication est vraie. `HoldsAcross` exige que la transition soit autorisée et que la condition soit vraie aux deux extrémités.

Pour [limiter le nombre de reprises](agents/worlds.md), `world.Frontier` fixe un seul préordre. Consultez `f.Point().Index` pour connaître le nombre de reprises restantes. La première observation ne consomme aucun crédit. Avant de lancer une opération, vérifiez la transition avec `CanResumeTo` sans dépenser de crédit. Chaque appel réussi à `ResumeTo` consomme une unité, y compris pour la dernière réponse.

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

Ici, l’opération lit la version 2 et se termine à la version 3 avec un crédit nul. Passez à `CheckCompleted` le résultat réel et le `world.Frontier` final du même calcul.

## Structure formelle

Pour un type de contexte `C` fixé, `View[C, A]` est la comonade d’environnement `W_C(A) = C × A`. Sa counité `ε = π₂` extrait la valeur. `Duplicate` implémente `δ(c, a) = (c, (c, a))`. `Extend(v, f)` associe le contexte initial à `f(v)`. On obtient ainsi la composition de coKleisli `Compose(g, f)(v) ≈ g(Extend(v, f))`, d’identité `ExtractCmd`.

Les [lois des vues](view_test.go) supposent un contexte stable et des fonctions pures et totales. Le symbole `≈` désigne l’égalité observationnelle, y compris pour les valeurs que Go ne peut pas comparer directement, comme les tranches et les fonctions.

| Loi | Équation |
|---|---|
| Counité | `Duplicate(v).Extract() ≈ v` |
| Identité | `Extend(v, ExtractCmd) ≈ v` |
| Associativité | `Extend(Extend(v, f), g) ≈ Extend(v, Compose(g, f))` |

Une projection `f: C → D` permet de ramener une condition sur `D` à une condition sur `C`. Pour des prédicats et des projections purs, on a `Pullback(p, f)(c) == p(f(c))`. `expr.Pullback` se distribue sur `expr.All`, `expr.Any` et `expr.Not`. La projection est appelée une fois par atome visité.

## Plateformes prises en charge

Le paquet cove est entièrement écrit en Go et nécessite Go 1.27 ou une version ultérieure. Le [guide de mesure des performances](BENCHMARKS.md) décrit les charges de travail, les commandes de mesure et les allocations prises en compte.

## Références

- John C. Reynolds. 1972. Definitional Interpreters for Higher-Order Programming Languages. In *Proc. ACM Annual Conference (ACM '72)*, Vol. 2. 717–740. DOI `10.1145/800194.805852`. <https://homepages.inf.ed.ac.uk/wadler/papers/papers-we-love/reynolds-definitional-interpreters-1972.pdf>
- Tarmo Uustalu and Varmo Vene. 2008. Comonadic Notions of Computation. *Electronic Notes in Theoretical Computer Science* 203, 5 (June 2008), 263–284. DOI `10.1016/j.entcs.2008.05.029`. <https://openalex.org/works/W2114991657>
- Tomas Petricek, Dominic Orchard, and Alan Mycroft. 2014. Coeffects: A Calculus of Context-Dependent Computation. In *Proc. 19th ACM SIGPLAN International Conference on Functional Programming (ICFP '14)*. 123–135. DOI `10.1145/2628136.2628160`. <https://tomasp.net/academic/papers/structural/coeffects-icfp.pdf>
- Marco Gaboardi, Shin-ya Katsumata, Dominic Orchard, Flavien Breuvart, and Tarmo Uustalu. 2016. Combining Effects and Coeffects via Grading. In *Proc. 21st ACM SIGPLAN International Conference on Functional Programming (ICFP '16)*. 476–489. DOI `10.1145/2951913.2951939`. <https://cs-people.bu.edu/gaboardi/publication/GaboardiEtAlIicfp16.pdf>
- Jonathan Immanuel Brachthäuser, Philipp Schuster, and Klaus Ostermann. 2020. Effects as Capabilities: Effect Handlers and Lightweight Effect Polymorphism. *Proc. ACM on Programming Languages* 4, OOPSLA (Nov. 2020), Article 126, 30 pages. DOI `10.1145/3428194`. <https://pl.cs.uni-tuebingen.de/publications/brachthaeuser20effects/>
- Daniel Gratzer, G. A. Kavvos, Andreas Nuyts, and Lars Birkedal. 2021. Multimodal Dependent Type Theory. *Logical Methods in Computer Science* 17, 3 (2021), Paper 11, 67 pages. DOI `10.46298/lmcs-17(3:11)2021`. <https://arxiv.org/abs/2011.15021>
- Wenhao Tang, Leo White, Stephen Dolan, Daniel Hillerström, Sam Lindley, and Anton Lorenzen. 2025. Modal Effect Types. *Proc. ACM Program. Lang.* 9, OOPSLA1 (Apr. 2025), Article 120, 1130–1157. DOI `10.1145/3720476`. <https://arxiv.org/abs/2407.11816>
- Wenhao Tang and Sam Lindley. 2026. Rows and Capabilities as Modal Effects. *Proc. ACM Program. Lang.* 10, POPL (Jan. 2026), Article 32, 923–950. DOI `10.1145/3776674`. <https://arxiv.org/abs/2507.10301>

## Licence

Licence MIT. Voir [LICENSE](LICENSE).

©2026 [Hayabusa Cloud Co., Ltd.](https://code.hybscloud.com)
