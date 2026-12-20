# cove

[![Go Reference](https://pkg.go.dev/badge/code.hybscloud.com/cove.svg)](https://pkg.go.dev/code.hybscloud.com/cove)
[![Benchmarks](https://github.com/hayabusa-cloud/cove/actions/workflows/benchmarks.yml/badge.svg)](https://github.com/hayabusa-cloud/cove/actions/workflows/benchmarks.yml)
[![Coverage Status](https://codecov.io/gh/hayabusa-cloud/cove/graph/badge.svg)](https://codecov.io/gh/hayabusa-cloud/cove)
[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)

[English](README.md) | [简体中文](README.zh-CN.md) | [Español](README.es.md) | [日本語](README.ja.md) | **Français**

Un contexte explicite pour les valeurs et les calculs suspendus en Go.

## Vue d’ensemble

Le paquet cove est une bibliothèque Go qui permet de vérifier si le contexte actuel autorise la prochaine étape d’un calcul. Le contexte peut se résumer au nombre de recherches qu’une tâche peut encore effectuer pendant son tour.

Supposons qu’il faille deux recherches pour trouver l’adresse du nœud principal. La première donne le nom du nœud et la seconde utilise ce nom pour en obtenir l’adresse. Si la tâche ne peut effectuer qu’une recherche par tour, la seconde doit attendre.

Une *suspension* de [kont](https://code.hybscloud.com/kont) conserve l’opération en attente et la suite du calcul qui attend sa réponse. Une vue `cove.SuspensionView` associe cette suspension au budget restant. Une fois le budget épuisé, la tâche peut garder la seconde recherche en attente, renouveler son budget au tour suivant et terminer sans répéter la première recherche.

## Installation

```bash
go get code.hybscloud.com/cove
```

Les exemples utilisent `fmt` et `code.hybscloud.com/cove`. Ceux qui font intervenir des suspensions utilisent également `code.hybscloud.com/kont`.

## Exécution pas à pas avec un contexte

Dans cet [exemple exécutable](example_test.go#L75), les deux enregistrements sont disponibles localement. `kont.Phantom[string]` déclare le type de la réponse à une recherche. Avec `kont.ExprBind`, la première réponse devient la clé de la seconde recherche. La tâche vérifie son budget avant chaque lecture.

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

Après la première recherche, `step` contient la clé `node-7` et un budget nul. En cas de refus, `CheckSuspension` renvoie la valeur zéro de la vue. La tâche conserve donc le `step` d’origine. `WithContextSuspension` attribue un nouveau budget à cette même recherche. Après la dernière réponse, le budget est de nouveau nul, mais le calcul est cette fois terminé.

### Interpréter le résultat d’une étape

| Observation | Action de l’appelant |
|---|---|
| `step.Suspension == nil` | Utiliser le résultat renvoyé. `step.Ask()` donne toujours accès au contexte final. |
| Opération en attente et condition non satisfaite | Garder la suspension d’origine pour une nouvelle vérification ou appeler `Discard` pour l’abandonner. |
| Opération en attente et condition satisfaite | Examiner `Op()` et traiter l’opération. Reprendre le calcul une seule fois avec la réponse et ne conserver que la nouvelle vue renvoyée. |

La fin du calcul et l’autorisation d’agir se vérifient séparément. `CheckSuspension` et `CheckSuspensionExpr` évaluent uniquement le contexte fourni, même si la suspension vaut nil. Une étape en attente peut renvoyer la valeur zéro de `A`. Un résultat final nil donne également la valeur zéro de `A`. Une interface contenant un nil typé conserve son type dynamique.

Les copies d’une vue partagent une seule suspension. Toute reprise ou tout abandon depuis l’une des copies consomme la suspension pour toutes. L’appelant gère l’ordonnancement et les nouvelles tentatives. Même après un appel à `Discard`, il doit traiter séparément la fin des requêtes externes et la restitution des ressources empruntées.

### Transmettre le contexte

- `StepWith` exécute un `kont.Cont` jusqu’au premier résultat ou à la première demande d’opération. `StepExprWith` fait de même pour un `kont.Expr`. Pour obtenir la suspension sans contexte, utiliser `Step` ou `StepExpr`.
- `ObserveSuspension` associe un contexte à une suspension existante. `MapContextSuspension` transforme ce contexte et `WithContextSuspension` le remplace. Ces trois fonctions préservent l’opération en attente.
- `Resume` conserve le contexte. `ResumeWith` fait d’abord avancer le calcul, puis transforme le contexte, y compris à la dernière étape. Toute autorisation nécessaire à la reprise doit être vérifiée **avant** l’appel.

`Reify` capture une exécution d’un `Cont` jusqu’au premier résultat ou à la première opération. Un résultat final est réutilisable. Si une opération reste en attente, les copies et le calcul obtenu par `Reflect` partagent une seule invocation. Exécuter deux fois cette étape provoque un panic. Pour une nouvelle exécution, rappeler `Reify` sur le calcul réutilisable d’origine.

### Vérifier l’état actuel

Dans l’[exemple avec événements](temporal_example_test.go), la génération 7 doit être prête et la tâche préalable de cette génération doit être terminée. Les événements peuvent arriver dans les deux ordres. Le propriétaire de la suspension combine les deux conditions indépendantes avec `tempo.Both` du paquet [tempo](https://code.hybscloud.com/tempo), filtre les événements par génération et met à jour l’état avec `state = state.Step(event)`. Il passe ensuite `state.Observe()` à `CheckSuspension`.

| Événement | Décision |
|---|---|
| Fin de la tâche préalable de la génération 6 | Ignorer cette confirmation périmée. |
| La génération 7 est prête | Continuer à attendre la confirmation de cette génération. |
| Fin de la tâche préalable de la génération 7 | Si la génération est toujours prête, reprendre le calcul et obtenir `42`. |

L’appelant garantit que la condition reste satisfaite de la vérification jusqu’à l’exécution de l’action autorisée, y compris en cas de réentrée depuis une fonction de rappel.

Pour les entrées-sorties, [takt](https://code.hybscloud.com/takt) peut exécuter l’opération à partir de la vue vérifiée. Pour une session, [sess](https://code.hybscloud.com/sess) reçoit la suspension sous-jacente et le point de terminaison correspondant. En présence de `iox.ErrWouldBlock`, `takt.AdvanceSuspension` et `sess.Advance` renvoient la même suspension en attente. Vérifier de nouveau l’état courant avant toute nouvelle tentative. Le [guide de reprise](agents/resume.md) précise qui détient la suspension dans l’attente d’une réponse.

## Conditions

Un `Req[C]` est un prédicat `func(C) bool` évalué par `Need`. Un `ReqExpr[C]` représente la structure booléenne sous forme de données et conserve les prédicats élémentaires sous forme de fonctions Go. `NeedExpr` évalue cette structure.

| Condition | Prédicat | Expression |
|---|---|---|
| Toutes sont satisfaites | `All` | `ExprAll` |
| Au moins une est satisfaite | `Any` | `ExprAny` |
| Négation | `Not` | `ExprNot` |
| Toujours ou jamais | `True`, `False` | `ExprTrue`, `ExprFalse` |

Les deux formes s’évaluent de gauche à droite et s’arrêtent dès que le résultat est connu. Une conjonction vide est vraie et une disjonction vide est fausse. En présence de plusieurs opérandes, les constructeurs conservent la tranche fournie. Ses éléments doivent rester inchangés tant que la condition est utilisée.

Un `Req` nil et la valeur zéro de `ReqExpr` donnent tous deux vrai. `ReflectReq` transforme une expression en prédicat. `ReifyReq` encapsule un prédicat dans un unique atome opaque. Les prédicats fournis à `ReifyReq` et `ExprAtom` doivent être différents de nil. Évaluer un atome nil provoque un panic.

Le prédicat doit exprimer précisément le fait requis. `Not(delivered)` est également vrai tant que l’issue reste inconnue. Si une nouvelle tentative exige un refus confirmé, il faut disposer d’une confirmation de ce refus.

## Valeurs soumises à une condition

Pour envoyer un paquet, la tâche doit disposer à la fois du budget et de l’autorisation nécessaires. `Pullback` adapte une vérification sur un entier au champ du contexte qui indique le budget. `Guard` associe le paquet à la condition composée. `IntoView` vérifie cette condition au moment de l’utilisation.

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

Pour expliquer un refus, nommer les conditions avec `Require` ou `RequireExpr`. `CheckRules` et `CheckRulesExpr` s’arrêtent au premier échec. Ici, le budget est suffisant et le rapport désigne la seconde règle.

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

`Guard` renvoie une valeur `Checked`. `GuardRule` renvoie une valeur `Guarded` dont la méthode `IntoView` fournit un rapport à consulter avec `report.OK()`. Dans les deux cas, un échec donne la valeur zéro de la vue. `GuardExpr` et `GuardRuleExpr` acceptent les expressions correspondantes.

`MapChecked` et `MapGuarded` transforment immédiatement la valeur et conservent la condition sans l’évaluer. `PullbackChecked` et `PullbackGuarded` adaptent le contexte. Ces fonctions existent aussi en version `Expr`. Voir le [guide des conditions](agents/requirements.md).

## Opérations sur les vues

`Observe(ctx, value)` crée une vue `View[C, A]`. `Ask` lit le contexte et `Extract` extrait la valeur. `Map` et `Replace` changent la valeur dans la vue renvoyée. `MapContext` et `WithContext` changent le contexte. Les copies partagent les zones de mémoire auxquelles leurs champs font référence.

## Commandes

Une commande `Cmd[C, A, B]` lit une vue `View[C, A]` et renvoie un résultat de type `B`. `LiftCmd` adapte une fonction qui n’a besoin que de la valeur. Dans `Compose(format, increment)`, l’incrément s’effectue en premier. La fonction de formatage reçoit alors la nouvelle valeur et le budget initial.

```go
v := cove.Observe(8, 41)
increment := cove.LiftCmd[int](func(n int) int { return n + 1 })
format := func(v cove.View[int, int]) string {
	return fmt.Sprintf("budget=%d value=%d", v.Ask(), v.Extract())
}
fmt.Println(cove.Run(v, cove.Compose(format, increment))) // budget=8 value=42
```

## Modèle de Kripke indexé par le nombre de pas

Pour décrire les changements admissibles, on peut considérer chaque contexte comme un *monde*. Un `Preorder` définit une relation réflexive et transitive entre les mondes. Par exemple, un numéro de version peut rester le même ou augmenter.

```go
order := cove.Preorder[int](func(w, next int) bool { return w <= next })
started := cove.Force(order, func(w int) bool { return w > 0 })
edge := cove.Transition[int]{Before: 0, After: 1}
fmt.Println(cove.CheckTransition(order, edge))          // true
fmt.Println(started.MonotoneAt(0, 1))                   // true
fmt.Println(cove.CheckForcingTransition(started, edge)) // false
```

Le passage de 0 à 1 est autorisé. `MonotoneAt` vérifie une implication. Comme `started` était faux à la version 0, il n’y avait aucun fait à préserver. `CheckForcingTransition` exige que la transition soit autorisée **et** que le fait soit vrai aux deux extrémités. `CheckInvariantTransition` applique le même test à un préordre et à un prédicat. `ForceExpr` associe un préordre à une expression booléenne.

`ReflexiveAt` et `TransitiveAt` vérifient les entrées fournies. Les lois générales du modèle restent à établir séparément. `DiscreteWorlds` utilise l’égalité de Go, ce qui suppose que chaque monde soit égal à lui-même. `TotalWorlds` admet toute paire de mondes. Une autorisation révocable doit être vérifiée à nouveau avant d’agir.

### Limiter les reprises

`StepIndex` représente un crédit logique indépendant du temps écoulé. `StepWithIndex` et `StepExprWithIndex` conservent tout le crédit à la première observation, même si le calcul se termine immédiatement. Chaque reprise consomme une unité. Ici, la tâche abandonne la lecture en attente si son crédit est épuisé. `ResumeTo` vérifie aussi que le monde suivant proposé est une extension du monde actuel.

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

La lecture renvoie la version 2, le monde passe à la version 3 et le crédit est épuisé. La relation exige un résultat positif ou nul qui se situe au moins `n` versions en arrière de la version courante. `CheckCompletedRelation` vérifie la valeur fournie dans le monde et à l’indice finaux. Il faut lui passer le résultat effectif du calcul.

`CheckRelation` vérifie une vue `IndexedView`. `WeakenIndexedView` et `WeakenIndexedSuspension` permettent de conserver ou de diminuer l’indice. `Later(r)` est vraie à l’indice zéro et vérifie `r` à l’indice `n` pour un indice de départ `n+1`. Voir le [guide des transitions](agents/worlds.md) et les [tests avec indices](kripke_test.go).

## Structure formelle

Pour un type de contexte `C` fixé, `View[C, A]` est la comonade d’environnement `W_C(A) = C × A`. Sa counité `ε = π₂` extrait la valeur. `Duplicate` implémente `δ(c, a) = (c, (c, a))`. `Extend(v, f)` associe le contexte initial à `f(v)`. On obtient ainsi la composition de coKleisli `Compose(g, f)(v) ≈ g(Extend(v, f))`, d’identité `ExtractCmd`.

Les [lois des vues](view_test.go) supposent un contexte stable et des fonctions pures et totales. Le symbole `≈` désigne l’égalité observationnelle, y compris pour les valeurs que Go ne peut pas comparer directement, comme les tranches et les fonctions.

| Loi | Équation |
|---|---|
| Counité | `Duplicate(v).Extract() ≈ v` |
| Identité | `Extend(v, ExtractCmd) ≈ v` |
| Associativité | `Extend(Extend(v, f), g) ≈ Extend(v, Compose(g, f))` |

Une projection `f: C → D` permet de ramener une condition sur `D` à une condition sur `C`. Pour des prédicats et des projections purs, on a `Need(c, Pullback(p, f)) == Need(f(c), p)`. `ExprPullback` se distribue sur `ExprAll`, `ExprAny` et `ExprNot`. La projection peut être appelée une fois par atome visité.

## Plateformes prises en charge

Le paquet cove est entièrement écrit en Go et nécessite Go 1.27 ou une version ultérieure. Le [guide de mesure des performances](BENCHMARKS.md) décrit les charges de travail, les commandes de mesure et les allocations prises en compte.

## Références

- John C. Reynolds. 1972. Definitional Interpreters for Higher-Order Programming Languages. In *Proc. ACM Annual Conference (ACM '72)*. 717–740. <https://doi.org/10.1145/800194.805852>
- Tarmo Uustalu and Varmo Vene. 2008. Comonadic Notions of Computation. *Electronic Notes in Theoretical Computer Science* 203, 5 (June 2008), 263–284. <https://doi.org/10.1016/j.entcs.2008.05.029>
- Tomas Petricek, Dominic Orchard, and Alan Mycroft. 2014. Coeffects: A Calculus of Context-Dependent Computation. In *Proc. 19th ACM SIGPLAN International Conference on Functional Programming (ICFP '14)*. 123–135. <https://tomasp.net/academic/papers/structural/coeffects-icfp.pdf>
- Marco Gaboardi, Shin-ya Katsumata, Dominic Orchard, Flavien Breuvart, and Tarmo Uustalu. 2016. Combining Effects and Coeffects via Grading. In *Proc. 21st ACM SIGPLAN International Conference on Functional Programming (ICFP '16)*. 476–489. <https://doi.org/10.1145/2951913.2951939>
- Jonathan Immanuel Brachthäuser, Philipp Schuster, and Klaus Ostermann. 2020. Effects as Capabilities: Effect Handlers and Lightweight Effect Polymorphism. *Proc. ACM on Programming Languages* 4, OOPSLA (Nov. 2020), Article 126, 30 pages. <https://se.cs.uni-tuebingen.de/publications/brachthaeuser20effekt.pdf>
- Daniel Gratzer, G. A. Kavvos, Andreas Nuyts, and Lars Birkedal. 2021. Multimodal Dependent Type Theory. *Logical Methods in Computer Science* 17, 3 (2021), Paper 11, 67 pages. <https://doi.org/10.46298/lmcs-17(3:11)2021>
- Wenhao Tang, Leo White, Stephen Dolan, Daniel Hillerström, Sam Lindley, and Anton Lorenzen. 2025. Modal Effect Types. *Proc. ACM Program. Lang.* 9, OOPSLA1 (Apr. 2025), Article 120, 1130–1157. <https://arxiv.org/abs/2407.11816>
- Wenhao Tang and Sam Lindley. 2026. Rows and Capabilities as Modal Effects. *Proc. ACM Program. Lang.* 10, POPL (Jan. 2026), 923–950. <https://arxiv.org/abs/2507.10301>

## Licence

Licence MIT. Voir [LICENSE](LICENSE).

©2026 [Hayabusa Cloud Co., Ltd.](https://code.hybscloud.com)
