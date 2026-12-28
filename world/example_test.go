// ©Hayabusa Cloud Co., Ltd. 2026. All rights reserved.
// Use of this source code is governed by a MIT-style
// license that can be found in the LICENSE file.

package world_test

import (
	"fmt"

	"code.hybscloud.com/cove/step"
	"code.hybscloud.com/cove/world"
	"code.hybscloud.com/kont"
)

func ExampleWeakenView() {
	v := world.ObserveIndexed("open", 2, "packet")
	next, ok := world.WeakenView(v, 1)
	if !ok {
		return
	}
	fmt.Println(next.Ask().World, next.Ask().Index, next.Extract())
	_, ok = world.WeakenView(next, 2)
	fmt.Println("increase allowed", ok)
	// Output:
	// open 1 packet
	// increase allowed false
}

func ExampleRelation_WeakensAt() {
	v := world.ObserveIndexed("open", 1, "packet")
	positive := world.Relate(world.Discrete[string](), func(v world.IndexedView[string, string]) bool {
		return !v.Ctx.Index.IsZero()
	})
	for _, to := range []kont.StepIndex{0, 1, 2} {
		_, allowed := world.WeakenView(v, to)
		fmt.Println("credit", to, "allowed", allowed, "implication", positive.WeakensAt(v, to))
	}
	// Output:
	// credit 0 allowed true implication false
	// credit 1 allowed true implication true
	// credit 2 allowed false implication true
}

func ExampleStartExpr() {
	type read struct{ kont.Phantom[int] }
	run := func(credit kont.StepIndex, expr kont.Expr[int]) {
		at := world.Point[int]{World: 42, Index: credit}
		value, f := world.StartExpr(world.Discrete[int](), at, expr)
		for !f.Completed() {
			op, ok := step.Match[read](f)
			if !ok {
				f.Discard()
				fmt.Println("unknown operation")
				return
			}
			p := op.Ask()
			if p.Index.IsZero() {
				f.Discard()
				fmt.Println("out of credit")
				return
			}
			fmt.Println("read")
			value, f = f.ResumeTo(p.World, p.World)
		}
		fmt.Println("result", value)
	}

	readOnce := kont.ExprPerform(read{})
	run(0, kont.ExprReturn(17))
	run(1, readOnce)
	run(1, kont.ExprThen(readOnce, readOnce))
	// Output:
	// result 17
	// read
	// result 42
	// read
	// out of credit
}
