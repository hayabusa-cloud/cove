# cove

[![Go Reference](https://pkg.go.dev/badge/code.hybscloud.com/cove.svg)](https://pkg.go.dev/code.hybscloud.com/cove)
[![Benchmarks](https://github.com/hayabusa-cloud/cove/actions/workflows/benchmarks.yml/badge.svg)](https://github.com/hayabusa-cloud/cove/actions/workflows/benchmarks.yml)
[![Coverage Status](https://codecov.io/gh/hayabusa-cloud/cove/graph/badge.svg)](https://codecov.io/gh/hayabusa-cloud/cove)
[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)

[English](README.md) | [简体中文](README.zh-CN.md) | **Español** | [日本語](README.ja.md) | [Français](README.fr.md)

Contexto explícito para valores y cálculos suspendidos en Go.

## Descripción general

`cove` es un paquete de Go que permite comprobar si el contexto actual autoriza el uso de un valor o la reanudación de un cálculo. Tú defines las condiciones y puedes volver a evaluarlas cuando cambia el contexto.

Supongamos que un proceso solo puede leer un registro por turno. Para averiguar la dirección del nodo principal, primero consulta `primary` y obtiene el nombre del nodo, `node-7`. Ya sabe qué registro contiene la dirección, pero ha agotado su cupo de lecturas para ese turno.

Una suspensión de [kont](https://code.hybscloud.com/kont) conserva la consulta pendiente y el cálculo que espera la respuesta. `step.View` asocia esa suspensión con el cupo de lecturas restante. En el turno siguiente, `WithContext(1)` devuelve una nueva vista de la misma consulta con una lectura disponible. El proceso ya puede consultar `node-7` para obtener la dirección.

## Instalación

El paquete raíz no tiene importaciones.

```bash
go get code.hybscloud.com/cove
```

Para el ejemplo de las consultas, instala `step` junto con su dependencia `kont`.

```bash
go get code.hybscloud.com/cove/step
```

Cada fragmento de Go es el cuerpo de una función independiente. Importa según corresponda `fmt`, `code.hybscloud.com/cove`, sus subpaquetes `expr`, `step` y `world`, y `code.hybscloud.com/kont`. La [guía de migración](agents/migration.md) recoge los cambios desde v0.2.1.

Para ejecutar los ejemplos desde la raíz del repositorio, usa el siguiente comando.

```bash
go test -timeout=120s -run '^Example' ./...
```

## Ejecución paso a paso con contexto

En el [ejemplo de las dos consultas](step/example_test.go), `kont.Phantom[string]` especifica el tipo de respuesta. `kont.ExprBind` pasa la primera respuesta a `get` como clave de la siguiente consulta. `PendingIf` comprueba el cupo antes de cada lectura local.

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

Al final de ambos turnos, el cupo es cero. Tras el primero, `Completed()` devuelve `false`, así que el proceso guarda la nueva vista con `pending = pending.WithContext(1)`. Tras el segundo, `Completed()` devuelve `true`. Este indicador te permite saber si el resultado está listo, incluso si es el valor cero o `nil`.

Por muchas copias que haya, solo puedes reanudar o descartar una suspensión una vez. `ResumeWith` reanuda el cálculo y después actualiza el contexto, incluso cuando el cálculo termina. Conserva solo la vista devuelta.

Usa `step.Match` para examinar una operación. Si tienes acceso exclusivo a la suspensión, `step.Answer` calcula y entrega una respuesta del tipo esperado mediante una función local pura.

Si ya tienes la respuesta, `step.ResumeIf` comprueba si puedes entregarla. `step.ResumeWhen` también distingue la espera del rechazo definitivo. Si se deniega la entrega, conservas tanto la suspensión como la respuesta. Consulta la [guía de reanudación](agents/resume.md).

## Requisitos

Un `Req[C]` es un predicado sobre un contexto. Evalúalo con `req(ctx)` o `cove.Need(ctx, req)`. Un `Cmd` que devuelve `bool` es un requisito sobre una vista. `All` y `Any` evalúan de izquierda a derecha con cortocircuito. Sin operandos, `All[C]()` devuelve un predicado que siempre da `true` y `Any[C]()` devuelve uno que siempre da `false`.

Mantén intactos los slices de operandos mientras estén en uso. Un predicado `nil` o una expresión `expr.Req` sin definir son inválidos incluso en una rama que se omitiría al evaluar. Usa `OrDefault` para dar un valor predeterminado a un predicado y `expr.OrDefault` para hacerlo con un árbol.

En el [ejemplo de conversión](bridge_test.go), `kont.Reify` y `kont.Reflect` cambian la representación de un cálculo. Un predicado creado con `expr.Atom` y `Predicate()` comprueba el cupo dos veces para la misma respuesta. La primera comprobación falla. La segunda tiene éxito y el cálculo se reanuda una sola vez.

## Valores sujetos a condiciones

Para enviar un paquete hace falta tanto cupo como permiso. `Pullback` permite reutilizar un predicado sobre enteros para comprobar el campo `Budget`. `Guard` guarda el requisito combinado junto con el paquete. `IntoView` lo comprueba cuando necesitas el valor.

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

`GuardRule` conserva una regla con nombre junto con el valor. `MapChecked` y `MapGuarded` transforman el valor de inmediato. Para omitir el cálculo si falla una comprobación, usa `ApplyIf`. Consulta la [guía de requisitos](agents/requirements.md).

### Árboles de expresiones y reglas con nombre

Usa `expr.Fold` para [examinar cada nodo](expr/req_test.go). `Predicate()` devuelve una función que evalúa el árbol original. Para comprobaciones repetidas, [`expr.Compile`](expr/compile_test.go) mantiene el orden de evaluación y el cortocircuito sin retener los slices de operandos. Ambas formas comparten los predicados y los datos que estos capturan.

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

Aquí se cumple el requisito de cupo y falla el de permiso. `CheckRules` indica la primera regla que falla y cuenta las dos comprobaciones. Para recoger todos los fallos en orden, usa `AppendFailures`.

## Operaciones sobre vistas

`Observe(ctx, value)` crea una vista `View[C, A]`. `Ask` lee el contexto y `Extract` obtiene el valor. Las restricciones de tipo `Ambient` para `C` y `Focus` para `A` admiten cualquier tipo de Go.

En la vista devuelta, `Map` y `Replace` solo cambian el valor, mientras que `MapContext` y `WithContext` solo cambian el contexto. En el [ejemplo del paquete de datos](example_test.go), `MapContext` calcula el espacio disponible y `Map` el tamaño de la carga útil. Las copias comparten la memoria a la que apuntan sus campos.

## Comandos

Un `Cmd[C, A, B]` recibe una vista `View[C, A]` y devuelve un valor de tipo `B`. Invócalo con `cmd(v)` o `cove.Run(v, cmd)`. `LiftCmd` adapta una función que solo necesita el valor.

`Compose(format, increment)` ejecuta primero `increment` y luego pasa a `format` el nuevo valor `42` junto con el cupo original de `8`.

```go
v := cove.Observe(8, 41)
increment := cove.LiftCmd[int](func(n int) int { return n + 1 })
format := func(v cove.View[int, int]) string {
	return fmt.Sprintf("budget=%d value=%d", v.Ask(), v.Extract())
}
fmt.Println(cove.Run(v, cove.Compose(format, increment))) // budget=8 value=42
```

## Actuar, esperar o detenerse

`Decide(ready, possible)` evalúa primero `ready`. Si se cumple, devuelve `Permit`, la única decisión que autoriza la acción. En caso contrario, evalúa `possible`. Si devuelve `true`, cabe esperar (`Hold`, el valor cero). Si devuelve `false`, ya no queda ninguna oportunidad para este intento (`Reject`). Aquí solo se puede enviar en el instante 3.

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

`Conjoin` se detiene ante el primer `Reject` y `Disjoin` ante el primer `Permit`. Ambas funciones siguen evaluando tras `Hold`.

En el instante 0, el crédito que estará disponible a partir del instante 1 da `Hold` y el permiso que vence en el instante 1 da `Permit`. `Conjoin` devuelve `Hold`. Si [calculas la intersección de los intervalos](example_test.go) antes de decidir, ves que está vacía y obtienes `Reject` de inmediato.

`Choose` ejecuta solo la rama elegida. `ApplyWhen` ejecuta el comando solo si obtiene `Permit`. Usa `ExplainAll` o `ExplainAny` para [identificar la comprobación decisiva](example_test.go) en una sola pasada.

En el [ejemplo con eventos](temporal_example_test.go), quien llama descarta los eventos obsoletos. `RefreshAfter` hace avanzar el estado de [tempo](https://code.hybscloud.com/tempo) y actualiza la vista con la nueva observación, conservando los dos tipos concretos. Mantén la observación vigente hasta ejecutar la acción y repite la comprobación si cambia. Te corresponde programar los reintentos y liberar los recursos de las operaciones aceptadas.

## Modelo de Kripke con índices de pasos

Un mundo es un contexto que puede cambiar según una regla. En `world.Preorder[C]`, `C` es el tipo de contexto. Su restricción, `cove.World`, admite cualquier tipo de Go. Tú defines los cambios permitidos mediante una relación reflexiva y transitiva. Aquí el número de versión puede mantenerse o aumentar.

```go
order := world.Preorder[int](func(w, next int) bool { return w <= next })
started := world.Force(order, func(w int) bool { return w > 0 })
edge := world.Transition[int]{Before: 0, After: 1}
fmt.Println(order.Extends(edge.Before, edge.After))       // true
fmt.Println(started.Holds(edge.Before))                   // false
fmt.Println(started.MonotoneAt(edge.Before, edge.After))  // true
fmt.Println(started.HoldsAcross(edge.Before, edge.After)) // false
```

`MonotoneAt` comprueba si un requisito que se cumple antes de la transición seguiría cumpliéndose después. En la versión 0, `started` es falso, por lo que la implicación se cumple. `HoldsAcross` exige que la transición esté permitida y que el requisito se cumpla en ambos extremos.

Para [limitar las reanudaciones](agents/worlds.md), `world.Frontier` fija un único preorden. Consulta `f.Point().Index` para saber cuántas reanudaciones quedan. La primera observación no consume crédito. Antes de iniciar una operación, usa `CanResumeTo` para comprobar la transición sin gastar crédito. Cada llamada exitosa a `ResumeTo` consume una unidad, incluso al entregar la última respuesta.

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

Aquí la operación lee la versión 2 y termina en la versión 3 sin crédito restante. Pasa a `CheckCompleted` el resultado real y el `world.Frontier` final del mismo cálculo.

## Estructura formal

Para un tipo de contexto fijo `C`, `View[C, A]` es la comónada de entorno `W_C(A) = C × A`. La counidad `ε = π₂` extrae el valor. `Duplicate` implementa `δ(c, a) = (c, (c, a))`. `Extend(v, f)` empareja el contexto original con `f(v)`. De ahí se obtiene la composición de coKleisli `Compose(g, f)(v) ≈ g(Extend(v, f))`, cuya identidad es `ExtractCmd`.

Las [leyes de las vistas](view_test.go) presuponen un contexto estable y funciones puras y totales. El símbolo `≈` denota igualdad observacional, incluso para valores que Go no puede comparar directamente, como los slices y las funciones.

| Ley | Ecuación |
|---|---|
| Counidad | `Duplicate(v).Extract() ≈ v` |
| Identidad | `Extend(v, ExtractCmd) ≈ v` |
| Asociatividad | `Extend(Extend(v, f), g) ≈ Extend(v, Compose(g, f))` |

Una proyección `f: C → D` permite trasladar un requisito sobre `D` a uno sobre `C`. Para predicados y proyecciones puros se cumple `Pullback(p, f)(c) == p(f(c))`. `expr.Pullback` se distribuye sobre `expr.All`, `expr.Any` y `expr.Not`. Aplica la proyección una vez por cada átomo visitado.

## Plataformas compatibles

El paquete cove está escrito íntegramente en Go y requiere Go 1.27 o posterior. La [guía de medición](BENCHMARKS.md) describe las cargas de trabajo, los comandos de medición y las asignaciones de memoria que se contabilizan.

## Referencias

- John C. Reynolds. 1972. Definitional Interpreters for Higher-Order Programming Languages. In *Proc. ACM Annual Conference (ACM '72)*, Vol. 2. 717–740. DOI `10.1145/800194.805852`. <https://homepages.inf.ed.ac.uk/wadler/papers/papers-we-love/reynolds-definitional-interpreters-1972.pdf>
- Tarmo Uustalu and Varmo Vene. 2008. Comonadic Notions of Computation. *Electronic Notes in Theoretical Computer Science* 203, 5 (June 2008), 263–284. DOI `10.1016/j.entcs.2008.05.029`. <https://openalex.org/works/W2114991657>
- Tomas Petricek, Dominic Orchard, and Alan Mycroft. 2014. Coeffects: A Calculus of Context-Dependent Computation. In *Proc. 19th ACM SIGPLAN International Conference on Functional Programming (ICFP '14)*. 123–135. DOI `10.1145/2628136.2628160`. <https://tomasp.net/academic/papers/structural/coeffects-icfp.pdf>
- Marco Gaboardi, Shin-ya Katsumata, Dominic Orchard, Flavien Breuvart, and Tarmo Uustalu. 2016. Combining Effects and Coeffects via Grading. In *Proc. 21st ACM SIGPLAN International Conference on Functional Programming (ICFP '16)*. 476–489. DOI `10.1145/2951913.2951939`. <https://cs-people.bu.edu/gaboardi/publication/GaboardiEtAlIicfp16.pdf>
- Jonathan Immanuel Brachthäuser, Philipp Schuster, and Klaus Ostermann. 2020. Effects as Capabilities: Effect Handlers and Lightweight Effect Polymorphism. *Proc. ACM on Programming Languages* 4, OOPSLA (Nov. 2020), Article 126, 30 pages. DOI `10.1145/3428194`. <https://pl.cs.uni-tuebingen.de/publications/brachthaeuser20effects/>
- Daniel Gratzer, G. A. Kavvos, Andreas Nuyts, and Lars Birkedal. 2021. Multimodal Dependent Type Theory. *Logical Methods in Computer Science* 17, 3 (2021), Paper 11, 67 pages. DOI `10.46298/lmcs-17(3:11)2021`. <https://arxiv.org/abs/2011.15021>
- Wenhao Tang, Leo White, Stephen Dolan, Daniel Hillerström, Sam Lindley, and Anton Lorenzen. 2025. Modal Effect Types. *Proc. ACM Program. Lang.* 9, OOPSLA1 (Apr. 2025), Article 120, 1130–1157. DOI `10.1145/3720476`. <https://arxiv.org/abs/2407.11816>
- Wenhao Tang and Sam Lindley. 2026. Rows and Capabilities as Modal Effects. *Proc. ACM Program. Lang.* 10, POPL (Jan. 2026), Article 32, 923–950. DOI `10.1145/3776674`. <https://arxiv.org/abs/2507.10301>

## Licencia

Licencia MIT. Véase [LICENSE](LICENSE).

©2026 [Hayabusa Cloud Co., Ltd.](https://code.hybscloud.com)
