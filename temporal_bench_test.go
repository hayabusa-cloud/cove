// ©Hayabusa Cloud Co., Ltd. 2026. All rights reserved.
// Use of this source code is governed by a MIT-style
// license that can be found in the LICENSE file.

package cove_test

import (
	"testing"

	"code.hybscloud.com/cove"
	"code.hybscloud.com/cove/expr"
	"code.hybscloud.com/cove/step"
	"code.hybscloud.com/kont"
	"code.hybscloud.com/tempo"
)

type temporalContext struct {
	eligible   bool
	generation uint64
}

func temporalAllowed(c temporalContext) bool { return c.eligible }

var temporalBoolSink bool
var temporalIntSink int
var temporalReqSink cove.Req[temporalContext]
var temporalExprSink expr.Req[temporalContext]

func temporalDirect(c temporalContext) bool { return c.eligible && c.generation == 7 }

func BenchmarkTemporalObservation(b *testing.B) {
	b.Run("Direct", func(b *testing.B) {
		b.ReportAllocs()
		for i := range b.N {
			c := temporalContext{i&1 != 0, uint64(i & 7)}
			temporalBoolSink = temporalDirect(c)
		}
	})
	b.Run("Cove", func(b *testing.B) {
		b.ReportAllocs()
		for i := range b.N {
			c := temporalContext{i&1 != 0, uint64(i & 7)}
			temporalBoolSink = temporalDirect(cove.Observe(c, 0).Ctx)
		}
	})
	generation := expr.Atom(func(g uint64) bool { return g == 7 })
	for _, tc := range []struct {
		name  string
		guard expr.Req[temporalContext]
	}{
		{"ReqExpr", expr.Atom(func(c temporalContext) bool { return c.generation == 7 })},
		{"ExprPullback", expr.Pullback(generation, func(c temporalContext) uint64 { return c.generation })},
	} {
		b.Run(tc.name, func(b *testing.B) {
			req := expr.All(expr.Atom(temporalAllowed), tc.guard)
			b.ReportAllocs()
			b.ResetTimer()
			for i := range b.N {
				temporalBoolSink = req.Eval(temporalContext{i&1 != 0, uint64(i & 7)})
			}
		})
	}
}

func BenchmarkTemporalPullbackSetup(b *testing.B) {
	project := func(c temporalContext) bool { return c.eligible }
	predicate := func(v bool) bool { return v }
	b.Run("Req", func(b *testing.B) {
		b.ReportAllocs()
		for range b.N {
			temporalReqSink = cove.Pullback(predicate, project)
		}
	})
	atom := expr.Atom(predicate)
	shared := atom
	for range 14 {
		shared = expr.All(shared, shared)
	}
	wrapped := shared
	for range 1024 {
		wrapped = expr.All(expr.True[bool](), wrapped)
	}
	for _, tc := range []struct {
		name string
		req  expr.Req[bool]
	}{
		{"ReqExpr", expr.All(atom, expr.Not(expr.False[bool]()))},
		{"Shared", shared},
		{"WrappedShared", wrapped},
	} {
		b.Run(tc.name, func(b *testing.B) {
			b.ReportAllocs()
			for range b.N {
				temporalExprSink = expr.Pullback(tc.req, project)
			}
		})
	}
}

func BenchmarkTemporalProductGuard(b *testing.B) {
	traces := [...][2]temporalEvent{
		{temporalReady, temporalComplete},
		{temporalReady, temporalReturned},
		{temporalCancel, temporalComplete},
		{temporalCancel, temporalReturned},
	}
	initial := tempo.Both(temporalArmed, temporalEvidence{})
	canRun := func(obs progress) bool { return obs.Left == cove.Permit && obs.Right.done }
	b.Run("Direct", func(b *testing.B) {
		b.ReportAllocs()
		for i := range b.N {
			trace := traces[i%len(traces)]
			life := temporalArmed.Step(trace[0]).Step(trace[1])
			evidence := (temporalEvidence{}).Step(trace[0]).Step(trace[1])
			temporalBoolSink = life.Observe() == cove.Permit && evidence.Observe().done
		}
	})
	b.Run("TempoCove", func(b *testing.B) {
		b.ReportAllocs()
		for i := range b.N {
			trace := traces[i%len(traces)]
			state := initial.Step(trace[0]).Step(trace[1])
			temporalBoolSink = canRun(state.Observe())
		}
	})
	b.Run("ConcreteParts", func(b *testing.B) {
		b.ReportAllocs()
		for i := range b.N {
			trace := traces[i%len(traces)]
			life, evidence := initial.Parts()
			life = life.Step(trace[0]).Step(trace[1])
			evidence = evidence.Step(trace[0]).Step(trace[1])
			obs := progress{Left: life.Observe(), Right: evidence.Observe()}
			temporalBoolSink = canRun(obs)
		}
	})
}

// These measure complete activations, including fresh kont authority. They do
// not attribute continuation provisioning to the context wrapper alone.
func BenchmarkTemporalResume(b *testing.B) {
	b.Run("Direct", func(b *testing.B) {
		b.ReportAllocs()
		for range b.N {
			_, owner := kont.Step(kont.Perform(temporalValue{input: 1}))
			if temporalDirect(temporalContext{true, 7}) {
				result, _ := owner.Resume(2)
				temporalIntSink = result
			} else {
				owner.Discard()
			}
		}
	})
	b.Run("Cove", func(b *testing.B) {
		b.ReportAllocs()
		for range b.N {
			_, owner := step.Start(temporalContext{true, 7}, kont.Perform(temporalValue{input: 1}))
			if owner.PendingIf(temporalDirect) {
				result, _ := owner.Resume(2)
				temporalIntSink = result
			} else {
				owner.Discard()
			}
		}
	})
	b.Run("ResumeIf", func(b *testing.B) {
		b.ReportAllocs()
		for range b.N {
			_, owner := step.Start(temporalContext{true, 7}, kont.Perform(temporalValue{input: 1}))
			result, next, resumed := step.ResumeIf(owner.Ctx, owner, temporalDirect, 2)
			if resumed {
				temporalIntSink = result
			} else {
				next.Discard()
			}
		}
	})
}

func BenchmarkTemporalSuccessor(b *testing.B) {
	program := kont.Bind(kont.Perform(temporalValue{input: 1}), func(v int) kont.Eff[int] {
		return kont.Perform(temporalValue{input: v})
	})
	b.Run("Direct", func(b *testing.B) {
		b.ReportAllocs()
		for range b.N {
			_, owner := kont.Step(program)
			_, next := owner.Resume(2)
			result, _ := next.Resume(3)
			temporalIntSink = result
		}
	})
	b.Run("Cove", func(b *testing.B) {
		b.ReportAllocs()
		for range b.N {
			_, owner := step.Start(7, program)
			_, next := owner.Resume(2)
			result, _ := next.Resume(3)
			temporalIntSink = result
		}
	})
}

var temporalViewSink cove.View[progress, int]

func BenchmarkTemporalRefresh(b *testing.B) {
	state := tempo.Both(temporalArmed, temporalEvidence{})
	events := [...]temporalEvent{temporalReady, temporalComplete, temporalCancel, temporalOther}
	b.ReportAllocs()
	b.ResetTimer()
	for i := range b.N {
		v := cove.Observe(state.Observe(), i)
		_, temporalViewSink = cove.RefreshAfter(state, events[i%len(events)], v)
	}
}

func BenchmarkTemporalAnswer(b *testing.B) {
	program := kont.ExprPerform(temporalValue{input: 1})
	answer := func(q cove.View[int, temporalValue]) int { return q.Value.input + q.Ctx }
	b.Run("Direct", func(b *testing.B) {
		b.ReportAllocs()
		for i := range b.N {
			_, v := step.StartExpr(i&7, program)
			q := cove.Observe(v.Ctx, v.Op().(temporalValue))
			temporalIntSink, _ = v.Resume(answer(q))
		}
	})
	b.Run("Typed", func(b *testing.B) {
		b.ReportAllocs()
		for i := range b.N {
			_, v := step.StartExpr(i&7, program)
			temporalIntSink, _, _ = step.Answer(v, answer)
		}
	})
}
