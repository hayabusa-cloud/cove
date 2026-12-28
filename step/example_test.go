// ©Hayabusa Cloud Co., Ltd. 2026. All rights reserved.
// Use of this source code is governed by a MIT-style
// license that can be found in the LICENSE file.

package step_test

import (
	"fmt"

	"code.hybscloud.com/cove"
	"code.hybscloud.com/cove/step"
	"code.hybscloud.com/kont"
)

func ExampleView_PendingIf() {
	type lookup struct {
		kont.Phantom[string]
		key string
	}
	get := func(key string) kont.Expr[string] { return kont.ExprPerform(lookup{key: key}) }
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
	// Output:
	// lookup primary
	// pending node-7 budget 0
	// lookup node-7
	// 192.0.2.7 budget 0 done true
}

func ExampleResumeIf() {
	type lookup struct{ kont.Phantom[string] }
	_, pending := step.StartExpr("primary", kont.ExprPerform(lookup{}))
	reply := "node-7"
	canDeliver := func(budget int) bool { return budget > 0 }

	// Keep the reply and the same lookup until the next turn has budget.
	_, retry, resumed := step.ResumeIf(0, pending, canDeliver, reply)
	fmt.Println(retry.Ctx, resumed)
	node, done, resumed := step.ResumeIf(1, retry, canDeliver, reply)
	fmt.Println(node, resumed, done.Completed())
	// Output:
	// primary false
	// node-7 true true
}

func ExampleAnswer() {
	type lookup struct {
		kont.Phantom[string]
		key string
	}
	records := map[string]string{"primary": "node-7"}
	_, pending := step.StartExpr(records, kont.ExprPerform(lookup{key: "primary"}))
	node, next, handled := step.Answer(pending, func(q cove.View[map[string]string, lookup]) string {
		return q.Ctx[q.Value.key]
	})
	fmt.Println(node, handled, next.Completed())
	// Output: node-7 true true
}

func ExampleResumeWhen() {
	type read struct{ kont.Phantom[string] }
	// The operation expects a string. The computation returns its byte count.
	count := kont.ExprMap(kont.ExprPerform(read{}), func(s string) int { return len(s) })
	_, pending := step.StartExpr("request-7", count)
	fits := cove.Decide(
		func(v cove.View[int, string]) bool { return len(v.Value) <= v.Ctx },
		cove.True[cove.View[int, string]](),
	)
	reply := "pong"
	_, retry, d := step.ResumeWhen(2, pending, fits, reply)
	fmt.Println(d == cove.Hold, retry.Ask())
	n, done, d := step.ResumeWhen(4, retry, fits, reply)
	fmt.Println(d == cove.Permit, n, done.Completed())
	// Output:
	// true request-7
	// true 4 true
}
