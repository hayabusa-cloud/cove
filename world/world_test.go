// ©Hayabusa Cloud Co., Ltd. 2026. All rights reserved.
// Use of this source code is governed by a MIT-style
// license that can be found in the LICENSE file.

package world_test

import (
	"slices"
	"testing"

	"code.hybscloud.com/cove"
	"code.hybscloud.com/cove/step"
	"code.hybscloud.com/cove/world"
	"code.hybscloud.com/kont"
)

type point = world.Point[int]
type observation = world.IndexedView[int, int]

func ordered(a, b int) bool { return a <= b }

func expectPanic(t *testing.T, f func()) (got any) {
	t.Helper()
	defer func() {
		got = recover()
		if got == nil {
			t.Fatal("expected panic")
		}
	}()
	f()
	return nil
}

func TestPreorderAndForcing(t *testing.T) {
	if p := world.Discrete[int](); !p.ReflexiveAt(1) || p(1, 2) || !p.TransitiveAt(1, 2, 3) {
		t.Fatal("discrete")
	}
	if !world.Total[int]()(2, 1) {
		t.Fatal("total")
	}
	near := world.Preorder[int](func(a, b int) bool { return b == a || b == a+1 })
	if near.TransitiveAt(1, 2, 3) || !near.TransitiveAt(1, 2, 2) {
		t.Fatal("local transitivity")
	}
	var calls []int
	f := world.Force(func(a, b int) bool { calls = append(calls, 0); return ordered(a, b) }, func(n int) bool { calls = append(calls, n); return n >= 2 && n < 4 })
	for _, tc := range []struct {
		a, b        int
		admit, mono bool
		order       []int
	}{
		{3, 2, false, true, []int{0}},
		{1, 3, false, true, []int{0, 1}},
		{2, 4, false, false, []int{0, 2, 4}},
		{2, 3, true, true, []int{0, 2, 3}},
	} {
		calls = nil
		if f.HoldsAcross(tc.a, tc.b) != tc.admit || !slices.Equal(calls, tc.order) {
			t.Fatal(tc, calls)
		}
		calls = nil
		if f.MonotoneAt(tc.a, tc.b) != tc.mono || !slices.Equal(calls, tc.order) {
			t.Fatal(tc, calls)
		}
	}
}

func TestRequirementProjection(t *testing.T) {
	p := world.Preorder[int](ordered)
	edge := world.Transition[int]{Before: 1, After: 2}
	if !p.Extends(edge.Before, edge.After) || p.Extends(edge.After, edge.Before) {
		t.Fatal("reversed edge")
	}
	rule := cove.Require("started", func(n int) bool { return n > 0 })
	forcing := world.Force(p, rule.Req())
	for _, source := range []interface{ Req() cove.Req[int] }{rule, forcing} {
		req := source.Req()
		if req(0) || !req(1) {
			t.Fatal("lost requirement")
		}
	}
	var stored cove.Req[int]
	allocs := testing.AllocsPerRun(1000, func() { stored = forcing.Req() })
	if allocs != 0 || !stored(1) {
		t.Fatalf("storing the predicate took %v allocations", allocs)
	}
}

func TestIndexedViewWeakening(t *testing.T) {
	value := 41
	v := world.ObserveIndexed("open", 2, &value)
	f := world.Observe[string, *int](world.Discrete[string](), v.Ctx, nil)
	previous := v
	for _, to := range []kont.StepIndex{2, 1, 0} {
		p, ok := v.Ctx.Weaken(to)
		if !ok || p.World != "open" || p.Index != to {
			t.Fatalf("point at %d: got %+v, %t", to, p, ok)
		}
		w, ok := world.WeakenView(v, to)
		if !ok || w.Ask() != p || w.Extract() != &value {
			t.Fatalf("weaken to %d: got %+v, %t", to, w, ok)
		}
		if via, ok := world.WeakenView(previous, to); !ok || via != w {
			t.Fatalf("weakening via %d changed the result at %d", previous.Ctx.Index, to)
		}
		previous = w
		if next, ok := f.Weaken(to); !ok || !next.Completed() || next.Point() != p {
			t.Fatalf("completed frontier disagrees with point at %d", to)
		}
	}
	if w, ok := world.WeakenView(v, 3); ok || w != (world.IndexedView[string, *int]{}) {
		t.Fatalf("credit increase: got %+v, %t", w, ok)
	}
	if v.Ctx.Index != 2 || v.Ctx.World != "open" || v.Value != &value {
		t.Fatalf("source view changed: %+v", v)
	}
}

func TestWeakensAtChecksPremisesInOrder(t *testing.T) {
	var visits []kont.StepIndex
	r := world.Relate(world.Discrete[int](), func(v observation) bool {
		visits = append(visits, v.Ctx.Index)
		return v.Ctx.Index == 2
	})
	for _, tc := range []struct {
		from, to kont.StepIndex
		want     bool
		visits   []kont.StepIndex
	}{
		{2, 3, true, nil},                     // outside the bound
		{1, 0, true, []kont.StepIndex{1}},     // false premise
		{2, 1, false, []kont.StepIndex{2, 1}}, // false conclusion
		{2, 2, true, []kont.StepIndex{2, 2}},  // equal credit
	} {
		visits = nil
		v := world.ObserveIndexed(3, tc.from, 4)
		if got := r.WeakensAt(v, tc.to); got != tc.want || !slices.Equal(visits, tc.visits) {
			t.Errorf("%d to %d: got %t, visits %v, want %t, %v", tc.from, tc.to, got, visits, tc.want, tc.visits)
		}
	}
}

func TestRelations(t *testing.T) {
	v := world.ObserveIndexed(3, 2, 4)
	r := world.Relate(ordered, func(v observation) bool { return v.Ctx.World+int(v.Ctx.Index) == v.Value+1 })
	if !r.Holds(v) || r.MonotoneAt(v, 4) || !r.MonotoneAt(v, 2) || r.WeakensAt(v, 1) || !r.WeakensAt(v, 3) {
		t.Fatal("local relation implications")
	}
	if !r.MonotoneAt(v, 3) || !r.WeakensAt(v, 2) {
		t.Fatal("reflexive instances")
	}
	if world.Later(r).Holds(v) {
		t.Fatal("later kept the original credit")
	}
	twice := world.Later(world.Later(r))
	if twice.Holds(v) {
		t.Fatal("expected index zero at the underlying relation")
	}
	v.Ctx.Index = 1
	if !twice.Holds(v) || !r.MonotoneAt(v, 4) {
		t.Fatal("guarded delay or false premise")
	}
	v.Ctx.Index = 0
	if !world.Later(r).Holds(v) {
		t.Fatal("delay at zero")
	}
}

func TestStartValidatesOrderBeforeStepping(t *testing.T) {
	type read struct{ kont.Phantom[int] }
	at := point{World: 2, Index: 1}
	// A premature step would consume this reification's only invocation.
	m := kont.Reify(kont.Perform(read{}))
	expectPanic(t, func() { world.StartExpr(nil, at, m) })
	expectPanic(t, func() { world.Start(nil, at, kont.Reflect(m)) })
	_, f := world.Start(ordered, at, kont.Reflect(m))
	op, ok := step.Match[read](f)
	if !ok || op.Ask() != at || f.Point() != at {
		t.Fatal("start or observation changed the point")
	}
	value, done := f.ResumeTo(42, 3)
	if _, ok := step.Match[read](done); ok || !done.Completed() || value != 42 || done.Ask() != (point{World: 3}) {
		t.Fatal("wrong result or final point")
	}
}

func TestStartAtZeroCredit(t *testing.T) {
	at := point{World: 2}
	value, done := world.Start(ordered, at, kont.Pure(17))
	if value != 17 || !done.Completed() || done.Ask() != at {
		t.Fatal("lost immediate return")
	}
	value, done = world.StartExpr(ordered, at, kont.ExprReturn(23))
	if value != 23 || !done.Completed() || done.Ask() != at {
		t.Fatal("lost immediate expression return")
	}
	type read struct{ kont.Phantom[int] }
	_, pending := world.StartExpr(ordered, at, kont.ExprPerform(read{}))
	if op, ok := step.Match[read](pending); !ok || op.Ask() != at || pending.CanResumeTo(2) {
		t.Fatal("observation at zero credit")
	}
	pending.Discard()
}

func TestFrontierTrace(t *testing.T) {
	type read struct{ kont.Phantom[int] }
	program := kont.ExprBind(kont.ExprPerform(read{}), func(n int) kont.Expr[int] {
		return kont.ExprMap(kont.ExprPerform(read{}), func(m int) int { return n + m })
	})
	_, s := kont.StepExpr(program)
	var edges [][2]int
	order := func(a, b int) bool { edges = append(edges, [2]int{a, b}); return a <= b }
	f := world.Observe(order, point{World: 1, Index: 3}, s)
	if _, ok := f.Op().(read); !ok {
		t.Fatal("missing read")
	}
	if _, ok := f.Weaken(4); ok {
		t.Fatal("gained credit")
	}
	if p, ok := f.Point().Weaken(4); ok || p != (point{}) {
		t.Fatal(p)
	}
	weak, ok := f.Weaken(2)
	if !ok || weak.Point().Index != 2 || f.Point().Index != 3 {
		t.Fatal("invalid weakening")
	}
	relation := world.Relate(order, func(v observation) bool { return v.Ctx == (point{World: 3}) && v.Value == 42 })
	if relation.CheckCompleted(weak, 42) {
		t.Fatal("pending result")
	}
	if weak.CanResumeTo(0) || !weak.CanResumeTo(2) || weak.Point() != (point{World: 1, Index: 2}) {
		t.Fatal("invalid transition preview")
	}
	expectPanic(t, func() { weak.ResumeTo(20, 0) })
	result, next := weak.ResumeTo(20, 2)
	if next.Completed() || result != 0 || next.Point() != (point{World: 2, Index: 1}) || s.TryDiscard() {
		t.Fatal("first claim or credit")
	}
	expectPanic(t, func() { next.ResumeTo(22, 1) })
	result, done := next.ResumeTo(22, 3)
	if !done.Completed() || !relation.CheckCompleted(done, result) || relation.CheckCompleted(done, 0) {
		t.Fatal("wrong final result or point")
	}
	if !slices.Equal(edges, [][2]int{{1, 0}, {1, 2}, {1, 0}, {1, 2}, {2, 1}, {2, 3}}) {
		t.Fatal(edges)
	}
	expectPanic(t, func() { done.ResumeTo(1, 4) })
	expectPanic(t, func() { done.Discard() })
}

func TestNoCredit(t *testing.T) {
	type read struct{ kont.Phantom[int] }
	order := func(int, int) bool { t.Fatal("order checked before credit"); return false }
	_, s := kont.Step(kont.Perform(read{}))
	f := world.Observe(order, point{}, s)
	if f.CanResumeTo(1) {
		t.Fatal("admitted without credit")
	}
	expectPanic(t, func() { f.ResumeTo(0, 1) })
	f.Discard()
	if s.TryDiscard() {
		t.Fatal("still pending")
	}
	value, ptr := kont.Step(kont.Pure(0))
	complete := world.Observe(order, point{Index: 1}, ptr)
	if complete.CanResumeTo(1) {
		t.Fatal("admitted a completed trace")
	}
	if !world.Relate(order, func(v observation) bool { return v.Value == 0 }).CheckCompleted(complete, value) {
		t.Fatal("lost immediate zero return")
	}
}

func TestInvalidEvidence(t *testing.T) {
	var r world.Relation[int, int]
	var f world.Frontier[int, int]
	var q world.Forcing[int]
	expectPanic(t, func() { world.Force[int](nil, cove.True[int]()) })
	expectPanic(t, func() { world.Force(ordered, nil) })
	expectPanic(t, func() { world.Relate[int, int](ordered, nil) })
	expectPanic(t, func() { world.Observe[int, int](nil, point{}, nil) })
	expectPanic(t, func() { q.MonotoneAt(1, 0) })
	expectPanic(t, func() { q.Req() })
	expectPanic(t, func() { world.Later(r) })
	expectPanic(t, func() { r.WeakensAt(observation{}, 1) })
	expectPanic(t, func() { r.CheckCompleted(world.Observe[int, int](ordered, point{}, nil), 0) })
	expectPanic(t, func() { f.Completed() })
	expectPanic(t, func() { f.Weaken(1) })
	expectPanic(t, func() { f.CanResumeTo(1) })
	expectPanic(t, func() { f.Point() })
	expectPanic(t, func() { f.Ask() })
}
