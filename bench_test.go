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
)

var boolSink bool
var intSink int
var viewSink cove.View[int, int]

var requirementInputs = [...]int{-1, 0, 1, 2, 50, 99, 100, 101}

func BenchmarkObserve(b *testing.B) {
	b.ReportAllocs()
	for i := range b.N {
		viewSink = cove.Observe(i, i+1)
	}
}

func BenchmarkReq(b *testing.B) {
	req := cove.Req[int](func(v int) bool { return v > 0 })
	b.ReportAllocs()
	b.ResetTimer()
	for i := range b.N {
		boolSink = req(requirementInputs[i%len(requirementInputs)])
	}
}

func BenchmarkReqAll2(b *testing.B) {
	req := cove.All(
		func(v int) bool { return v > 0 },
		func(v int) bool { return v%2 == 0 },
	)
	b.ReportAllocs()
	b.ResetTimer()
	for i := range b.N {
		boolSink = req(requirementInputs[i%len(requirementInputs)])
	}
}

func BenchmarkReqAll3(b *testing.B) {
	req := cove.All(
		func(v int) bool { return v > 0 },
		func(v int) bool { return v%2 == 0 },
		func(v int) bool { return v < 100 },
	)
	b.ReportAllocs()
	b.ResetTimer()
	for i := range b.N {
		boolSink = req(requirementInputs[i%len(requirementInputs)])
	}
}

func BenchmarkExprAtom(b *testing.B) {
	req := expr.Atom(func(v int) bool { return v > 0 })
	b.ReportAllocs()
	b.ResetTimer()
	for i := range b.N {
		boolSink = req.Eval(requirementInputs[i%len(requirementInputs)])
	}
}

func BenchmarkExprAll2(b *testing.B) {
	req := expr.All(
		expr.Atom(func(v int) bool { return v > 0 }),
		expr.Atom(func(v int) bool { return v%2 == 0 }),
	)
	b.ReportAllocs()
	b.ResetTimer()
	for i := range b.N {
		boolSink = req.Eval(requirementInputs[i%len(requirementInputs)])
	}
}

func BenchmarkExprAll3(b *testing.B) {
	req := expr.All(
		expr.Atom(func(v int) bool { return v > 0 }),
		expr.Atom(func(v int) bool { return v%2 == 0 }),
		expr.Atom(func(v int) bool { return v < 100 }),
	)
	b.ReportAllocs()
	b.ResetTimer()
	for i := range b.N {
		boolSink = req.Eval(requirementInputs[i%len(requirementInputs)])
	}
}

func BenchmarkPredicateEval(b *testing.B) {
	req := expr.All(
		expr.Atom(func(v int) bool { return v > 0 }),
		expr.Atom(func(v int) bool { return v%2 == 0 }),
	).Predicate()
	b.ReportAllocs()
	b.ResetTimer()
	for i := range b.N {
		boolSink = req(requirementInputs[i%len(requirementInputs)])
	}
}

func BenchmarkWrappedAtomEval(b *testing.B) {
	req := expr.Atom(cove.Req[int](func(v int) bool { return v > 0 && v%2 == 0 }))
	b.ReportAllocs()
	b.ResetTimer()
	for i := range b.N {
		boolSink = req.Eval(requirementInputs[i%len(requirementInputs)])
	}
}

func BenchmarkStartExpr(b *testing.B) {
	type ping struct{ kont.Phantom[int] }
	expr := kont.ExprBind(kont.ExprPerform(ping{}), func(v int) kont.Expr[int] {
		return kont.ExprReturn(v + 1)
	})
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		_, sv := step.StartExpr("ctx", expr)
		result, _ := sv.Resume(41)
		intSink = result
	}
}

func BenchmarkCheckRuleExpr(b *testing.B) {
	rule := cove.Require("positive", expr.Atom(func(v int) bool { return v > 0 }).Predicate())
	b.ReportAllocs()
	b.ResetTimer()
	for i := range b.N {
		boolSink = cove.CheckRule(requirementInputs[i%len(requirementInputs)], rule).OK()
	}
}

func BenchmarkCheckedExprIntoView(b *testing.B) {
	checked := cove.Guard(
		expr.Atom(func(v int) bool { return v > 0 }).Predicate(),
		42,
	)
	b.ReportAllocs()
	b.ResetTimer()
	for i := range b.N {
		viewSink, boolSink = checked.IntoView(requirementInputs[i%len(requirementInputs)])
	}
}

func BenchmarkResumeWith(b *testing.B) {
	type ping struct{ kont.Phantom[int] }
	expr := kont.ExprBind(kont.ExprPerform(ping{}), func(v int) kont.Expr[int] {
		return kont.ExprReturn(v + 1)
	})
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		_, sv := step.StartExpr(42, expr)
		result, done := sv.ResumeWith(41, func(v int) int { return v - 1 })
		viewSink = cove.View[int, int]{Ctx: done.Ctx, Value: result}
	}
}

var decisionSink cove.Decision
var decisionCmdSink cove.Cmd[int, int, cove.Decision]
var reportCmdSink cove.Cmd[int, int, cove.DecisionReport]

type attempt = cove.View[int, offer]

func creditWindow(v attempt) window { return v.Value.credit }
func grantWindow(v attempt) window  { return v.Value.grant }

func directAdmission(v attempt) cove.Decision {
	w := intersection(creditWindow(v), grantWindow(v))
	if w.from <= v.Ctx && v.Ctx < w.until {
		return cove.Permit
	}
	if max(v.Ctx, w.from) < w.until {
		return cove.Hold
	}
	return cove.Reject
}

func structuredAdmission() cove.Cmd[int, offer, cove.Decision] {
	type tick = cove.View[int, window]
	ready := expr.All(
		expr.Atom(func(v tick) bool { return v.Value.from <= v.Ctx }),
		expr.Atom(func(v tick) bool { return v.Ctx < v.Value.until }),
	)
	possible := expr.Atom(func(v tick) bool { return max(v.Ctx, v.Value.from) < v.Value.until })
	return cove.Compose(cove.Decide(ready.Predicate(), possible.Predicate()), cove.Combine(creditWindow, grantWindow, intersection))
}

func BenchmarkAdmission(b *testing.B) {
	inputs := [...]attempt{
		cove.Observe(0, offer{window{1, 2}, window{0, 1}}),
		cove.Observe(0, offer{window{1, 2}, window{0, 2}}),
		cove.Observe(1, offer{window{1, 2}, window{0, 2}}),
		cove.Observe(2, offer{window{1, 2}, window{0, 2}}),
	}
	for _, tc := range []struct {
		name  string
		check cove.Cmd[int, offer, cove.Decision]
	}{{"Direct", directAdmission}, {"Command", admit}, {"Expression", structuredAdmission()}} {
		b.Run(tc.name, func(b *testing.B) {
			for _, v := range inputs {
				if tc.check(v) != directAdmission(v) {
					b.Fatal("different decision")
				}
			}
			b.ReportAllocs()
			b.ResetTimer()
			for i := range b.N {
				decisionSink = tc.check(inputs[i%len(inputs)])
			}
		})
	}
}

func BenchmarkAdmissionSetup(b *testing.B) {
	check := func(v cove.View[int, int]) cove.Decision { return cove.Decision(v.Value) }
	checks := []cove.Cmd[int, int, cove.Decision]{check, check}
	for n, name := range []string{"Empty", "Single", "Pair"} {
		b.Run("Conjoin/"+name, func(b *testing.B) {
			b.ReportAllocs()
			for range b.N {
				decisionCmdSink = cove.Conjoin(checks[:n]...)
			}
		})
		b.Run("ExplainAll/"+name, func(b *testing.B) {
			b.ReportAllocs()
			for range b.N {
				reportCmdSink = cove.ExplainAll(checks[:n]...)
			}
		})
	}
}

func BenchmarkAdmissionConjoin(b *testing.B) {
	type pair = cove.View[cove.Decision, cove.Decision]
	decide := cove.Conjoin(func(v pair) cove.Decision { return v.Ctx }, func(v pair) cove.Decision { return v.Value })
	for _, tc := range []struct {
		name   string
		inputs []pair
	}{
		{"EarlyReject", []pair{{Ctx: cove.Reject, Value: cove.Permit}}},
		{"HoldThenReject", []pair{{Ctx: cove.Hold, Value: cove.Reject}}},
		{"Mixed", []pair{{Ctx: cove.Hold, Value: cove.Permit}, {Ctx: cove.Reject, Value: cove.Permit}, {Ctx: cove.Permit, Value: cove.Permit}}},
		{"AllPermit", []pair{{Ctx: cove.Permit, Value: cove.Permit}}},
	} {
		b.Run(tc.name, func(b *testing.B) {
			b.ReportAllocs()
			for i := range b.N {
				decisionSink = decide(tc.inputs[i%len(tc.inputs)])
			}
		})
	}
}

func TestImmediateCheckAllocations(t *testing.T) {
	if testing.CoverMode() != "" {
		t.Skip("coverage counters change inlining")
	}
	positive := func(n int) bool { return n > 0 }
	check := func(v cove.View[int, cove.Decision]) cove.Decision { return v.Value }
	v := cove.Observe(0, cove.Reject)
	if n := testing.AllocsPerRun(1000, func() {
		boolSink = cove.All(positive, positive)(1)
		boolSink = cove.Any(positive, positive)(1)
		decisionSink = cove.Conjoin(check)(v)
		decisionSink = cove.Conjoin(check, check)(v)
		decisionSink = cove.Disjoin(check)(v)
		decisionSink = cove.Disjoin(check, check)(v)
		reportSink = cove.ExplainAll(check)(v)
		reportSink = cove.ExplainAll(check, check)(v)
		reportSink = cove.ExplainAny(check)(v)
		reportSink = cove.ExplainAny(check, check)(v)
	}); n != 0 {
		t.Fatalf("immediate checks allocated %v times", n)
	}
}

func TestAdmissionAllocations(t *testing.T) {
	v := cove.Observe(0, offer{window{1, 2}, window{0, 2}})
	tree := structuredAdmission()
	both := cove.Conjoin(admit, tree)
	for _, check := range []cove.Cmd[int, offer, cove.Decision]{admit, tree, both} {
		if n := testing.AllocsPerRun(1000, func() { decisionSink = check(v) }); n != 0 || decisionSink != cove.Hold {
			t.Fatalf("decision %d, allocations %v", decisionSink, n)
		}
	}
}

var reportSink cove.DecisionReport
var predicateSink cove.Req[int]

func BenchmarkAdmissionExplain(b *testing.B) {
	type pair = cove.View[cove.Decision, cove.Decision]
	explain := cove.ExplainAll(func(v pair) cove.Decision { return v.Ctx }, func(v pair) cove.Decision { return v.Value })
	inputs := [...]pair{
		cove.Observe(cove.Hold, cove.Permit),
		cove.Observe(cove.Hold, cove.Reject),
		cove.Observe(cove.Reject, cove.Permit),
		cove.Observe(cove.Permit, cove.Permit),
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := range b.N {
		reportSink = explain(inputs[i%len(inputs)])
	}
}

func BenchmarkExprCompile(b *testing.B) {
	tree := expr.All(
		expr.Atom(func(n int) bool { return n > 0 }),
		expr.Any(
			expr.Atom(func(n int) bool { return n%2 == 0 }),
			expr.Atom(func(n int) bool { return n < 100 }),
		),
	)
	check := expr.Atom(func(n int) bool { return n > 0 })
	yes, no := expr.True[int](), expr.False[int]()
	suffix, constant := check, yes
	for range 14 {
		suffix = expr.All(suffix, suffix)
		constant = expr.All(constant, constant)
	}
	stop := expr.All(check, no, check)
	nested, wrapped := check, tree
	for range 1024 {
		nested = expr.All(yes, nested)
		wrapped = expr.All(yes, wrapped)
	}
	repeat := func(body expr.Req[int]) expr.Req[int] {
		uses := make([]expr.Req[int], 512)
		for i := range uses {
			uses[i] = body
		}
		return expr.All(uses...)
	}
	// Repeat a list just below and at the expression counter's limit.
	repeated := func(width int) expr.Req[int] {
		args := make([]expr.Req[int], width)
		for i := range args {
			args[i] = check
		}
		return repeat(expr.All(args...))
	}
	for _, tc := range []struct {
		name string
		tree expr.Req[int]
	}{
		{"Setup", tree},
		{"Optional", expr.All(check, expr.OrDefault(expr.Req[int]{}, yes))},
		{"Nested", expr.All(nested, check)},
		{"Wrapped", wrapped},
		{"Negated", expr.Not(expr.Any(no, check))},
		{"UnreachableSuffix", expr.All(check, no, suffix)},
		{"SharedConstant", expr.All(constant, check)},
		{"SharedChecks", suffix},
		{"RepeatedSetup", repeat(tree)},
		{"RepeatedWrapped", repeat(wrapped)},
		{"Repeated254", repeated(254)},
		{"Repeated255", repeated(255)},
		{"RepeatedStops", expr.Any(stop, stop, stop, stop, check)},
	} {
		b.Run(tc.name, func(b *testing.B) {
			b.ReportAllocs()
			for range b.N {
				predicateSink = expr.Compile(tc.tree)
			}
		})
	}
	for _, tc := range []struct {
		name  string
		check cove.Req[int]
	}{
		{"Tree", tree.Predicate()},
		{"WrappedEval", wrapped.Predicate()},
		{"Compiled", expr.Compile(tree)},
		{"SharedEval", expr.Compile(suffix)},
	} {
		b.Run(tc.name, func(b *testing.B) {
			b.ReportAllocs()
			for i := range b.N {
				boolSink = tc.check(requirementInputs[i%len(requirementInputs)])
			}
		})
	}
}
