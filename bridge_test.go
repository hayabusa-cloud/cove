// ©Hayabusa Cloud Co., Ltd. 2026. All rights reserved.
// Use of this source code is governed by a MIT-style
// license that can be found in the LICENSE file.

package cove_test

import (
	"fmt"

	"code.hybscloud.com/cove/expr"
	"code.hybscloud.com/cove/step"
	"code.hybscloud.com/kont"
)

// A predicate can be checked repeatedly. A reified pending computation
// and its copies share one invocation.
func Example_bridge() {
	type read struct{ kont.Phantom[int] }
	m := kont.Reify(kont.Perform(read{}))
	next := kont.ExprMap(m, func(n int) int { return n + 1 })
	_, pending := kont.Step(kont.Reflect(next))

	// Atom treats its predicate as one opaque test.
	exhausted := expr.Atom(func(budget int) bool { return budget <= 0 })
	policy := expr.Not(exhausted)
	check := policy.Predicate()

	// A refused reply leaves the same invocation available for retry.
	_, pending, resumed := step.ResumeIf(0, pending, check, 41)
	fmt.Println("resumed", resumed)
	value, rest, resumed := step.ResumeIf(1, pending, check, 41)
	fmt.Println("resumed", resumed, "result", value, "done", rest == nil)
	// Output:
	// resumed false
	// resumed true result 42 done true
}
