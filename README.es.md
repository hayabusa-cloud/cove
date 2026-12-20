# cove

[![Go Reference](https://pkg.go.dev/badge/code.hybscloud.com/cove.svg)](https://pkg.go.dev/code.hybscloud.com/cove)
[![Benchmarks](https://github.com/hayabusa-cloud/cove/actions/workflows/benchmarks.yml/badge.svg)](https://github.com/hayabusa-cloud/cove/actions/workflows/benchmarks.yml)
[![Coverage Status](https://codecov.io/gh/hayabusa-cloud/cove/graph/badge.svg)](https://codecov.io/gh/hayabusa-cloud/cove)
[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)

[English](README.md) | [简体中文](README.zh-CN.md) | **Español** | [日本語](README.ja.md) | [Français](README.fr.md)

Contexto explícito para valores y cálculos suspendidos en Go.

## Descripción general

El paquete cove es una biblioteca de Go que permite comprobar si el contexto actual autoriza el siguiente paso de un cálculo. El contexto puede ser tan sencillo como el número de consultas que le quedan a un proceso en su turno.

Supongamos que el proceso necesita dos consultas para averiguar la dirección del nodo principal. La primera devuelve el nombre del nodo y la segunda usa ese nombre para buscar su dirección. Si solo se permite una consulta por turno, la segunda debe esperar.

Una *suspensión* de [kont](https://code.hybscloud.com/kont) conserva la operación pendiente y el resto del cálculo que espera su respuesta. Una vista `cove.SuspensionView` asocia la suspensión con el cupo disponible. Cuando se agota el cupo, el proceso puede conservar la segunda consulta, renovar el cupo en el turno siguiente y terminar sin repetir la primera.

## Instalación

```bash
go get code.hybscloud.com/cove
```

Los ejemplos usan `fmt` y `code.hybscloud.com/cove`. Los que incluyen suspensiones también usan `code.hybscloud.com/kont`.

## Ejecución paso a paso con contexto

En este [ejemplo ejecutable](example_test.go#L75), ambos registros están disponibles localmente. `kont.Phantom[string]` declara el tipo de respuesta de la consulta. `kont.ExprBind` usa la primera respuesta como clave de la segunda consulta. El proceso comprueba el cupo antes de leer cada registro.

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

Tras la primera consulta, `step` contiene la clave `node-7` y el cupo es cero. Si la comprobación falla, `CheckSuspension` devuelve el valor cero de la vista, por lo que el proceso conserva el `step` original. `WithContextSuspension` renueva el cupo para esa misma consulta. La última respuesta vuelve a dejar el cupo a cero, pero esta vez el cálculo ha terminado.

### Interpretación de un paso

| Observación | Acción del llamador |
|---|---|
| `step.Suspension == nil` | Usar el resultado devuelto. `step.Ask()` sigue dando acceso al contexto final. |
| Operación pendiente y comprobación fallida | Conservar la suspensión original para volver a comprobarla o llamar a `Discard` para abandonarla. |
| Operación pendiente y comprobación satisfactoria | Consultar `Op()` y ejecutar la operación. Reanudar el cálculo una sola vez con la respuesta y conservar solo la nueva vista devuelta. |

La finalización del cálculo y el permiso para actuar se comprueban por separado. `CheckSuspension` y `CheckSuspensionExpr` solo evalúan el contexto proporcionado, incluso si la suspensión es nil. Un paso pendiente puede devolver el valor cero de `A`. Un resultado final nil también produce el valor cero de `A`. Una interfaz que contiene un nil con tipo conserva su tipo dinámico.

Todas las copias de una vista comparten una sola suspensión. Reanudarla o descartarla a través de una copia la consume para todas. El llamador se encarga de la planificación y los reintentos. Aunque llame a `Discard`, debe gestionar por separado la finalización de las solicitudes externas y la devolución de los recursos prestados.

### Gestión del contexto

- `StepWith` ejecuta un `kont.Cont` hasta que devuelve un resultado o solicita la primera operación. `StepExprWith` hace lo mismo para un `kont.Expr`. Para obtener la suspensión sin contexto, se puede usar `Step` o `StepExpr`.
- `ObserveSuspension` asocia un contexto a una suspensión existente. `MapContextSuspension` transforma ese contexto y `WithContextSuspension` lo sustituye. Las tres funciones conservan la operación pendiente.
- `Resume` conserva el contexto. `ResumeWith` primero hace avanzar el cálculo y después transforma el contexto, incluso al terminar. Los permisos necesarios para reanudar el cálculo deben comprobarse **antes** de la llamada.

`Reify` captura una ejecución de un `Cont` hasta el primer resultado u operación. Un resultado final se puede reutilizar. Si hay una operación pendiente, las copias y el cálculo obtenido mediante `Reflect` comparten una sola invocación. Ejecutar ese paso dos veces provoca un panic. Para otra ejecución, se vuelve a llamar a `Reify` sobre el cálculo reutilizable original.

### Comprobación del estado actual

En el [ejemplo con eventos](temporal_example_test.go), la generación 7 debe estar lista y su tarea previa debe haber terminado. Los eventos pueden llegar en cualquier orden. El propietario de la suspensión combina ambas condiciones independientes con `tempo.Both` de [tempo](https://code.hybscloud.com/tempo), filtra los eventos por generación y actualiza el estado con `state = state.Step(event)`. A continuación pasa `state.Observe()` a `CheckSuspension`.

| Evento | Decisión |
|---|---|
| Termina la tarea previa de la generación 6 | Ignorar la confirmación obsoleta. |
| La generación 7 está lista | Seguir esperando la confirmación de esa generación. |
| Termina la tarea previa de la generación 7 | Si la generación sigue lista, reanudar el cálculo y obtener `42`. |

El llamador debe garantizar que la condición se mantenga desde la comprobación hasta que se ejecute la acción autorizada, incluso si hay reentrada desde un callback.

Para operaciones de E/S, [takt](https://code.hybscloud.com/takt) puede despachar directamente una vista que haya pasado la comprobación. Para una sesión, [sess](https://code.hybscloud.com/sess) recibe la suspensión subyacente y el extremo correspondiente. Ante `iox.ErrWouldBlock`, `takt.AdvanceSuspension` y `sess.Advance` devuelven la misma suspensión pendiente. Antes de reintentar, hay que comprobar el estado actualizado. La [guía de reanudación](agents/resume.md) explica quién conserva la suspensión mientras se espera una respuesta.

## Requisitos

Un `Req[C]` es un predicado `func(C) bool` que se evalúa con `Need`. Un `ReqExpr[C]` representa la estructura booleana como datos y conserva cada predicado elemental como función de Go. `NeedExpr` evalúa esa estructura.

| Condición | Predicado | Expresión |
|---|---|---|
| Se cumplen todas | `All` | `ExprAll` |
| Se cumple al menos una | `Any` | `ExprAny` |
| Negación | `Not` | `ExprNot` |
| Siempre o nunca | `True`, `False` | `ExprTrue`, `ExprFalse` |

Ambas formas se evalúan de izquierda a derecha con cortocircuito. Una conjunción vacía es verdadera y una disyunción vacía es falsa. Si hay varios operandos, los constructores conservan el slice recibido. Sus elementos deben permanecer intactos mientras se use el requisito.

Tanto un `Req` nil como el valor cero de `ReqExpr` se cumplen siempre. `ReflectReq` convierte una expresión en predicado. `ReifyReq` envuelve un predicado como un único átomo opaco. `ReifyReq` y `ExprAtom` requieren predicados distintos de nil. Evaluar un átomo nil provoca un panic.

Conviene expresar directamente el hecho que se necesita. `Not(delivered)` también se cumple mientras se desconoce el resultado. Si el reintento exige un rechazo confirmado, hace falta una constancia del rechazo.

## Valores sujetos a condiciones

Para enviar un paquete, el proceso debe tener cupo y permiso. `Pullback` adapta una comprobación sobre enteros al campo del contexto que indica el cupo. `Guard` asocia el paquete con el requisito combinado. `IntoView` lo comprueba en el momento de uso.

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

Para explicar por qué se denegó el permiso, se puede dar nombre a cada condición con `Require` o `RequireExpr`. `CheckRules` y `CheckRulesExpr` se detienen en el primer fallo. En este caso hay cupo, por lo que el informe identifica la segunda regla.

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

`Guard` devuelve un valor `Checked`. `GuardRule` devuelve un valor `Guarded` cuyo método `IntoView` permite comprobar el éxito con `report.OK()`. En ambos casos, si la comprobación falla se obtiene el valor cero de la vista. `GuardExpr` y `GuardRuleExpr` admiten las formas de expresión correspondientes.

`MapChecked` y `MapGuarded` transforman el valor de inmediato y conservan la condición sin evaluarla. `PullbackChecked` y `PullbackGuarded` adaptan el contexto. Estas funciones también tienen variantes `Expr`. Véase la [guía de requisitos](agents/requirements.md).

## Operaciones sobre vistas

`Observe(ctx, value)` crea una vista `View[C, A]`. `Ask` lee el contexto y `Extract` obtiene el valor. `Map` y `Replace` cambian el valor en la vista devuelta. `MapContext` y `WithContext` cambian el contexto. Las copias comparten el almacenamiento al que apuntan sus campos.

## Comandos

Un `Cmd[C, A, B]` lee una vista `View[C, A]` y devuelve un valor de tipo `B`. `LiftCmd` adapta una función que solo necesita el valor. En `Compose(format, increment)`, primero se incrementa el valor y luego se le da formato con el cupo original.

```go
v := cove.Observe(8, 41)
increment := cove.LiftCmd[int](func(n int) int { return n + 1 })
format := func(v cove.View[int, int]) string {
	return fmt.Sprintf("budget=%d value=%d", v.Ask(), v.Extract())
}
fmt.Println(cove.Run(v, cove.Compose(format, increment))) // budget=8 value=42
```

## Modelo de Kripke con índices de pasos

Para describir los cambios permitidos, se puede interpretar cada contexto como un *mundo*. Un `Preorder` define una relación reflexiva y transitiva entre mundos. Por ejemplo, el número de versión puede mantenerse o aumentar.

```go
order := cove.Preorder[int](func(w, next int) bool { return w <= next })
started := cove.Force(order, func(w int) bool { return w > 0 })
edge := cove.Transition[int]{Before: 0, After: 1}
fmt.Println(cove.CheckTransition(order, edge))          // true
fmt.Println(started.MonotoneAt(0, 1))                   // true
fmt.Println(cove.CheckForcingTransition(started, edge)) // false
```

La transición de 0 a 1 está permitida. `MonotoneAt` comprueba una implicación. Como `started` era falso en la versión 0, no había ningún hecho que preservar. `CheckForcingTransition` exige que la transición esté permitida **y** que el hecho se cumpla en ambos extremos. `CheckInvariantTransition` aplica la misma prueba a un preorden y un predicado. `ForceExpr` asocia un preorden a una expresión de requisito.

`ReflexiveAt` y `TransitiveAt` comprueban entradas concretas. Las leyes generales del modelo deben justificarse por separado. `DiscreteWorlds` usa la igualdad de Go, por lo que cada mundo debe ser igual a sí mismo. `TotalWorlds` admite cualquier par de mundos. Un permiso revocable requiere una nueva comprobación.

### Límite de reanudaciones

`StepIndex` mide un crédito lógico independiente del tiempo transcurrido. `StepWithIndex` y `StepExprWithIndex` conservan todo el crédito en la primera observación, incluso si el cálculo termina de inmediato. Cada reanudación consume una unidad. Aquí el proceso descarta la lectura pendiente si se queda sin crédito. `ResumeTo` también comprueba que el mundo siguiente propuesto sea una extensión del actual.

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

La lectura devuelve la versión 2, el mundo avanza a la versión 3 y el crédito se agota. La relación exige un resultado no negativo que esté al menos `n` versiones por detrás de la actual. `CheckCompletedRelation` comprueba el valor recibido en el mundo y el índice finales. Hay que pasarle el resultado real del cálculo.

`CheckRelation` comprueba una vista `IndexedView`. `WeakenIndexedView` y `WeakenIndexedSuspension` permiten mantener o reducir el índice. `Later(r)` se cumple en el índice cero y, en el índice `n+1`, comprueba `r` en `n`. Véanse la [guía de transiciones](agents/worlds.md) y las [pruebas con índices](kripke_test.go).

## Estructura formal

Para un tipo de contexto fijo `C`, `View[C, A]` es la comónada de entorno `W_C(A) = C × A`. La counidad `ε = π₂` extrae el valor. `Duplicate` implementa `δ(c, a) = (c, (c, a))`. `Extend(v, f)` empareja el contexto original con `f(v)`. De ahí se obtiene la composición de coKleisli `Compose(g, f)(v) ≈ g(Extend(v, f))`, cuya identidad es `ExtractCmd`.

Las [leyes de las vistas](view_test.go) presuponen un contexto estable y funciones puras y totales. El símbolo `≈` denota igualdad observacional, incluso para valores que Go no puede comparar directamente, como los slices y las funciones.

| Ley | Ecuación |
|---|---|
| Counidad | `Duplicate(v).Extract() ≈ v` |
| Identidad | `Extend(v, ExtractCmd) ≈ v` |
| Asociatividad | `Extend(Extend(v, f), g) ≈ Extend(v, Compose(g, f))` |

Una proyección `f: C → D` permite trasladar un requisito sobre `D` a uno sobre `C`. Para predicados y proyecciones puros se cumple `Need(c, Pullback(p, f)) == Need(f(c), p)`. `ExprPullback` se distribuye sobre `ExprAll`, `ExprAny` y `ExprNot`. Puede aplicar la proyección una vez por cada átomo visitado.

## Plataformas compatibles

El paquete cove está escrito íntegramente en Go y requiere Go 1.27 o posterior. La [guía de medición](BENCHMARKS.md) describe las cargas de trabajo, los comandos de medición y las asignaciones de memoria que se contabilizan.

## Referencias

- John C. Reynolds. 1972. Definitional Interpreters for Higher-Order Programming Languages. In *Proc. ACM Annual Conference (ACM '72)*. 717–740. <https://doi.org/10.1145/800194.805852>
- Tarmo Uustalu and Varmo Vene. 2008. Comonadic Notions of Computation. *Electronic Notes in Theoretical Computer Science* 203, 5 (June 2008), 263–284. <https://doi.org/10.1016/j.entcs.2008.05.029>
- Tomas Petricek, Dominic Orchard, and Alan Mycroft. 2014. Coeffects: A Calculus of Context-Dependent Computation. In *Proc. 19th ACM SIGPLAN International Conference on Functional Programming (ICFP '14)*. 123–135. <https://tomasp.net/academic/papers/structural/coeffects-icfp.pdf>
- Marco Gaboardi, Shin-ya Katsumata, Dominic Orchard, Flavien Breuvart, and Tarmo Uustalu. 2016. Combining Effects and Coeffects via Grading. In *Proc. 21st ACM SIGPLAN International Conference on Functional Programming (ICFP '16)*. 476–489. <https://doi.org/10.1145/2951913.2951939>
- Jonathan Immanuel Brachthäuser, Philipp Schuster, and Klaus Ostermann. 2020. Effects as Capabilities: Effect Handlers and Lightweight Effect Polymorphism. *Proc. ACM on Programming Languages* 4, OOPSLA (Nov. 2020), Article 126, 30 pages. <https://se.cs.uni-tuebingen.de/publications/brachthaeuser20effekt.pdf>
- Daniel Gratzer, G. A. Kavvos, Andreas Nuyts, and Lars Birkedal. 2021. Multimodal Dependent Type Theory. *Logical Methods in Computer Science* 17, 3 (2021), Paper 11, 67 pages. <https://doi.org/10.46298/lmcs-17(3:11)2021>
- Wenhao Tang, Leo White, Stephen Dolan, Daniel Hillerström, Sam Lindley, and Anton Lorenzen. 2025. Modal Effect Types. *Proc. ACM Program. Lang.* 9, OOPSLA1 (Apr. 2025), Article 120, 1130–1157. <https://arxiv.org/abs/2407.11816>
- Wenhao Tang and Sam Lindley. 2026. Rows and Capabilities as Modal Effects. *Proc. ACM Program. Lang.* 10, POPL (Jan. 2026), 923–950. <https://arxiv.org/abs/2507.10301>

## Licencia

Licencia MIT. Véase [LICENSE](LICENSE).

©2026 [Hayabusa Cloud Co., Ltd.](https://code.hybscloud.com)
