// ©Hayabusa Cloud Co., Ltd. 2026. All rights reserved.
// Use of this source code is governed by a MIT-style
// license that can be found in the LICENSE file.

package cove_test

import (
	"slices"
	"testing"

	"code.hybscloud.com/cove"
	"code.hybscloud.com/cove/expr"
	"code.hybscloud.com/cove/step"
	"code.hybscloud.com/cove/world"
	"code.hybscloud.com/kont"
	"code.hybscloud.com/tempo"
)

func TestTemporalRefusalAndRevocation(t *testing.T) {
	ready := func(obs progress) bool { return obs.Left == cove.Permit }
	completed := func(obs progress) bool { return obs.Right.done }
	for _, req := range []cove.Req[progress]{
		cove.All(ready, completed),
		expr.All(expr.Atom(ready), expr.Atom(completed)).Predicate(),
	} {
		admit := cove.Decide(
			func(v cove.View[progress, temporalValue]) bool { return req(v.Ctx) },
			func(v cove.View[progress, temporalValue]) bool { return v.Ctx.Left != cove.Reject },
		)
		for _, events := range []struct{ first, second, last temporalEvent }{
			{temporalReady, temporalComplete, temporalOther},
			{temporalComplete, temporalReady, temporalOther},
			{temporalReady, temporalComplete, temporalExpire},
			{temporalComplete, temporalReady, temporalCancel},
		} {
			calls := 0
			computation := kont.Bind(kont.Perform(temporalValue{input: 41}), func(v int) kont.Eff[int] {
				calls++
				return kont.Pure(v)
			})
			state := tempo.Both(temporalArmed, temporalEvidence{})
			_, owner := step.Start(state.Observe(), computation)
			check := func(want cove.Decision) {
				t.Helper()
				owner = owner.WithContext(state.Observe())
				op := owner.Op().(temporalValue)
				if got := admit(cove.Observe(owner.Ctx, op)); got != want || owner.PendingIf(req) != (want == cove.Permit) || calls != 0 || op.input != 41 {
					t.Fatalf("events=%v: decision=%v, want %v, calls=%d, input=%d", events, got, want, calls, op.input)
				}
			}
			check(cove.Hold)
			state = state.Step(events.first)
			check(cove.Hold)
			state = state.Step(events.second)
			check(cove.Permit)
			state = state.Step(events.last)
			if events.last != temporalOther {
				check(cove.Reject)
				owner.Discard()
				if calls != 0 {
					t.Fatal("discard ran the continuation")
				}
				continue
			}
			check(cove.Permit)
			op := owner.Op().(temporalValue)
			value, next := owner.Resume(op.input + 1)
			if value != 42 || next.Suspension != nil || calls != 1 {
				t.Fatal("admitted continuation did not complete once")
			}
		}
	}
}

func TestTemporalCorrelationAndEvidence(t *testing.T) {
	state := tempo.Both(temporalArmed, temporalEvidence{})
	const generation = 7
	accept := func(id uint64, e temporalEvent) {
		if id != generation {
			return
		}
		state = state.Step(e)
	}
	accept(6, temporalReady)
	if state.Observe().Left != cove.Hold {
		t.Fatal("stale fact changed this incarnation")
	}
	accept(7, temporalReady)
	accept(7, temporalReturned)
	if obs := state.Observe(); obs.Left != cove.Permit || obs.Right.done || !obs.Right.returned {
		t.Fatal("non-data evidence was conflated with eligibility or completion")
	}
	accept(7, temporalCancel)
	accept(7, temporalComplete)
	if obs := state.Observe(); obs.Left != cove.Reject || !obs.Right.done || !obs.Right.returned {
		t.Fatal("eligibility loss erased completion evidence")
	}
	if temporalIdle.Observe() != temporalArmed.Observe() ||
		temporalIdle.Step(temporalReady).Observe() == temporalArmed.Step(temporalReady).Observe() {
		t.Fatal("current observations lost the residual distinction")
	}
}

func TestTemporalMapperOrder(t *testing.T) {
	var order []string
	program := kont.Bind(kont.Perform(temporalValue{input: 1}), func(v int) kont.Eff[int] {
		order = append(order, "first")
		return kont.Bind(kont.Perform(temporalValue{input: v}), func(w int) kont.Eff[int] {
			order = append(order, "second")
			return kont.Pure(w)
		})
	})
	_, owner := step.Start(0, program)
	mapper := func(c int) int { order = append(order, "map"); return c + 1 }
	_, next := owner.ResumeWith(2, mapper)
	if next.Suspension == nil || next.Ctx != 1 {
		t.Fatal("successor missing")
	}
	result, done := next.ResumeWith(3, mapper)
	if result != 3 || done.Suspension != nil || done.Ctx != 2 ||
		!slices.Equal(order, []string{"first", "map", "second", "map"}) {
		t.Fatalf("post-resume order: %v", order)
	}
}

func TestTemporalCompletedValues(t *testing.T) {
	for _, value := range []*int{nil, new(42)} {
		result, done := step.Start(7, kont.Pure(value))
		if done.Suspension != nil || result != value || done.Ctx != 7 {
			t.Fatal("completed pointer result was changed")
		}
	}
	result, done := step.Start(7, kont.Pure(0))
	if done.Suspension != nil || result != 0 {
		t.Fatal("zero result must still complete")
	}
}

func TestTemporalNilInterfaceResults(t *testing.T) {
	for _, value := range []any{nil, (*int)(nil)} {
		for _, expression := range []bool{false, true} {
			for _, suspended := range []bool{false, true} {
				program := kont.Pure(value)
				if suspended {
					program = kont.Bind(kont.Perform(temporalValue{}), func(int) kont.Eff[any] {
						return kont.Pure(value)
					})
				}
				var result any
				var view step.View[int, any]
				if expression {
					result, view = step.StartExpr(7, kont.Reify(program))
				} else {
					result, view = step.Start(7, program)
				}
				if suspended {
					if view.Suspension == nil {
						t.Fatal("missing suspension before nil completion")
					}
					result, view = view.Resume(0)
				}
				if view.Suspension != nil || view.Ctx != 7 || result != value {
					t.Fatalf("expression=%v suspended=%v: got %#v, want %#v", expression, suspended, result, value)
				}
			}
		}
	}
}

func TestTemporalForcingBoundary(t *testing.T) {
	eligibility := world.Force(world.Total[temporalLife](), func(s temporalLife) bool { return s.Observe() == cove.Permit })
	if eligibility.MonotoneAt(temporalLive, temporalLive.Step(temporalExpire)) {
		t.Fatal("revocable eligibility treated as persistent forcing")
	}
	leq := world.Preorder[temporalEvidence](func(a, b temporalEvidence) bool {
		return (!a.done || b.done) && (!a.returned || b.returned)
	})
	settled := world.Force(leq, func(s temporalEvidence) bool { return s.done })
	for _, s := range []temporalEvidence{{}, {done: true}, {returned: true}, {true, true}} {
		for e := temporalArm; e <= temporalOther; e++ {
			if !settled.MonotoneAt(s, s.Step(e)) {
				t.Fatal("accumulated fixed-incarnation evidence lost persistence")
			}
		}
	}
}

func TestRefreshAfter(t *testing.T) {
	state := tempo.Both(temporalArmed, temporalEvidence{})
	view := cove.Observe(state.Observe(), "send")
	ready, v := cove.RefreshAfter(state, temporalReady, view)
	if state.Observe() != view.Ask() || v.Ask().Left != cove.Permit || v.Ask() != ready.Observe() || v.Value != "send" {
		t.Fatal("wrong observation or changed source")
	}
	_, pending := step.StartExpr(v.Ask(), kont.ExprPerform(temporalValue{input: 41}))
	next, updated := cove.RefreshAfter(ready, temporalComplete, pending)
	life, receipt := next.Parts()
	if life != temporalLive || !receipt.done || updated.Ask() != next.Observe() || pending.Ask().Right.done || updated.Suspension != pending.Suspension {
		t.Fatal("lost product state or claim")
	}
	result, done, handled := step.Answer(updated, func(q cove.View[progress, temporalValue]) int {
		if !q.Ctx.Right.done {
			t.Fatal("stale observation")
		}
		return q.Value.input + 1
	})
	if !handled || result != 42 || !done.Completed() {
		t.Fatal("lost typed reply")
	}
}
