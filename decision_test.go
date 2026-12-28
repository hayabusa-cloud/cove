// ©Hayabusa Cloud Co., Ltd. 2026. All rights reserved.
// Use of this source code is governed by a MIT-style
// license that can be found in the LICENSE file.

package cove_test

import (
	"slices"
	"testing"

	"code.hybscloud.com/cove"
)

type window struct{ from, until int }
type offer struct{ credit, grant window }

func intersection(a, b window) window { return window{max(a.from, b.from), min(a.until, b.until)} }

var classify = cove.Decide(
	func(v cove.View[int, window]) bool { return v.Value.from <= v.Ctx && v.Ctx < v.Value.until },
	func(v cove.View[int, window]) bool { return max(v.Ctx, v.Value.from) < v.Value.until },
)

var admit = cove.Compose(classify, cove.Combine(
	func(v cove.View[int, offer]) window { return v.Value.credit },
	func(v cove.View[int, offer]) window { return v.Value.grant },
	intersection,
))

func TestJointAdmission(t *testing.T) {
	// The same two separate answers hide whether the windows ever overlap.
	credit := window{1, 2}
	for _, tc := range []struct {
		end  int
		want cove.Decision
	}{{1, cove.Reject}, {2, cove.Hold}} {
		grant := window{0, tc.end}
		if classify(cove.Observe(0, credit)) != cove.Hold || classify(cove.Observe(0, grant)) != cove.Permit {
			t.Fatal("different marginal decisions")
		}
		if got := admit(cove.Observe(0, offer{credit, grant})); got != tc.want {
			t.Fatalf("grant until %d: got %v, want %v", tc.end, got, tc.want)
		}
	}
	// Independently enumerate all opportunities on a small discrete clock.
	var windows []window
	for start := range 5 {
		for end := start; end <= 4; end++ {
			windows = append(windows, window{start, end})
		}
	}
	for now := range 5 {
		for _, a := range windows {
			for _, b := range windows {
				want := cove.Reject
				for tick := now; tick < 4; tick++ {
					if a.from <= tick && tick < a.until && b.from <= tick && tick < b.until {
						want = cove.Hold
						if tick == now {
							want = cove.Permit
						}
						break
					}
				}
				v := cove.Observe(now, offer{a, b})
				if got := admit(v); got != want {
					t.Fatalf("admit(%v) = %d, want %d", v, got, want)
				}
				separate := classify(cove.Observe(now, a)).And(classify(cove.Observe(now, b)))
				if separate != cove.Hold && separate != want {
					t.Fatalf("unsound conjunction %v for %v", separate, v)
				}
			}
		}
	}
}

func TestDecisionLaws(t *testing.T) {
	var zero cove.Decision
	if zero != cove.Hold {
		t.Fatal("zero decision must hold")
	}
	ordered := [...]cove.Decision{cove.Reject, cove.Hold, cove.Permit}
	for i, a := range ordered {
		for j, b := range ordered {
			if a.And(b) != ordered[min(i, j)] || a.Or(b) != ordered[max(i, j)] {
				t.Fatalf("pair %v, %v", a, b)
			}
			for _, c := range ordered {
				if a.And(b).And(c) != a.And(b.And(c)) || a.Or(b).Or(c) != a.Or(b.Or(c)) {
					t.Fatalf("associativity: %v %v %v", a, b, c)
				}
			}
			bad := cove.Decision(255)
			if a.And(bad) != a.And(zero) || bad.And(a) != zero.And(a) || a.Or(bad) != a.Or(zero) || bad.Or(a) != zero.Or(a) {
				t.Fatal("unknown decision was conclusive")
			}
		}
	}
}

func TestDecisionOrder(t *testing.T) {
	type input = cove.View[int, int]
	var calls []int
	decide := cove.Decide(
		func(v input) bool {
			calls = append(calls, 1)
			return v.Ctx == v.Value
		},
		func(v input) bool {
			calls = append(calls, 2)
			return v.Ctx < v.Value
		},
	)
	for i, want := range []cove.Decision{cove.Hold, cove.Permit, cove.Reject} {
		calls = nil
		got := decide(cove.Observe(i, 1))
		if got != want || len(calls) == 0 || calls[0] != 1 || len(calls) != []int{2, 1, 2}[i] {
			t.Fatalf("decide(%d) = %v calls %v", i, got, calls)
		}
	}
}

func TestDisjunctionOnSharedObservation(t *testing.T) {
	// One bit is unknown. Neither alternative alone covers every possibility.
	type possibilities = cove.View[[]bool, int]
	classifyBit := func(p func(bool) bool) cove.Cmd[[]bool, int, cove.Decision] {
		return cove.Decide(
			func(v possibilities) bool {
				for _, b := range v.Ctx {
					if !p(b) {
						return false
					}
				}
				return true
			},
			func(v possibilities) bool {
				for _, b := range v.Ctx {
					if p(b) {
						return true
					}
				}
				return false
			},
		)
	}
	yes := func(b bool) bool { return b }
	no := cove.Not(yes)
	v := cove.Observe([]bool{true, false}, 0)
	if cove.Disjoin(classifyBit(yes), classifyBit(no))(v) != cove.Hold || classifyBit(cove.Any(yes, no))(v) != cove.Permit {
		t.Fatal("disjunction lost the shared observation")
	}
}

// Find the witness in the complete list, independently of evaluation order.
func expectedReport(ds []cove.Decision, identity, stop cove.Decision) cove.DecisionReport {
	if i := slices.Index(ds, stop); i >= 0 {
		return cove.DecisionReport{Decision: stop, Index: i, Checked: i + 1}
	}
	if i := slices.IndexFunc(ds, func(d cove.Decision) bool { return d != identity }); i >= 0 {
		return cove.DecisionReport{Decision: cove.Hold, Index: i, Checked: len(ds)}
	}
	return cove.DecisionReport{Decision: identity, Index: -1, Checked: len(ds)}
}

func TestDecisionReports(t *testing.T) {
	// Reuse each command across every input of its length. Each check
	// reads its own position from the same observation.
	type input = [4]cove.Decision
	type view = cove.View[int, input]
	type check = cove.Cmd[int, input, cove.Decision]
	answers := [...]cove.Decision{cove.Permit, cove.Reject, cove.Hold, 255}
	for _, tc := range []struct {
		fold       func(...check) check
		explain    func(...check) cove.Cmd[int, input, cove.DecisionReport]
		unit, stop cove.Decision
	}{
		{cove.Conjoin[int, input], cove.ExplainAll[int, input], cove.Permit, cove.Reject},
		{cove.Disjoin[int, input], cove.ExplainAny[int, input], cove.Reject, cove.Permit},
	} {
		stop := func(view) cove.Decision { return tc.stop }
		expectPanic(t, func() { tc.fold(nil) })
		expectPanic(t, func() { tc.explain(nil) })
		expectPanic(t, func() { tc.fold(stop, nil) })
		expectPanic(t, func() { tc.explain(stop, nil) })
		combinations := 1
		for n := 0; n <= len(input{}); n++ {
			v := cove.Observe(n, input{})
			calls := 0
			checks := make([]check, n)
			for i := range checks {
				checks[i] = func(got view) cove.Decision {
					if got != v || calls != i {
						t.Fatal("wrong input or order", got, calls, i)
					}
					calls++
					return got.Value[i]
				}
			}
			fold, explain := tc.fold(checks...), tc.explain(checks...)
			if n == 1 {
				clear(checks) // A singleton keeps only its callback.
			}
			for code := range combinations {
				ds := v.Value[:n]
				for i := range ds {
					ds[i] = answers[code%len(answers)]
					code /= len(answers)
				}
				want := expectedReport(ds, tc.unit, tc.stop)
				calls = 0
				if got := explain(v); got != want || calls != want.Checked {
					t.Fatalf("identity %d, inputs %v: report %+v in %d calls, want %+v", tc.unit, ds, got, calls, want)
				}
				calls = 0
				if got := fold(v); got != want.Decision || calls != want.Checked {
					t.Fatalf("identity %d, inputs %v: decision %d in %d calls, want %+v", tc.unit, ds, got, calls, want)
				}
			}
			combinations *= len(answers)
		}
	}
}

func TestDecisionCommands(t *testing.T) {
	type input = cove.View[int, int]
	conditions, branches := 0, 0
	fits := func(v input) bool { conditions++; return v.Value <= v.Ctx }
	left := func(v input) int { branches++; return v.Ctx - v.Value }
	deferAll := func(v input) int { branches++; return v.Ctx }
	charge := cove.Choose(fits, left, deferAll)
	expectPanic(t, func() { cove.Choose(nil, left, deferAll) })
	expectPanic(t, func() { cove.Choose(fits, left, nil) })
	expectPanic(t, func() { cove.Choose(fits, nil, deferAll) })
	v := cove.Observe(5, 3)
	if charge(v) != 2 || charge(cove.Replace(v, 8)) != 5 || conditions != 2 || branches != 2 {
		t.Fatal("expected one condition and one branch per call")
	}
	calls := 0
	var decision cove.Decision
	check := func(input) cove.Decision { calls++; return decision }
	for _, d := range []cove.Decision{cove.Hold, cove.Reject, 255} {
		decision = d
		value, got := cove.ApplyWhen(v, check, charge)
		if value != 0 || got != d.And(cove.Permit) || conditions != 2 || branches != 2 {
			t.Fatal("unexpected evaluation on refusal", d, got)
		}
	}
	decision = cove.Permit
	if value, got := cove.ApplyWhen(v, check, charge); value != 2 || got != cove.Permit || calls != 4 || branches != 3 {
		t.Fatal(value, got, calls, branches)
	}
	expectPanic(t, func() { cove.ApplyWhen[int, int, int](v, check, nil) })
	expectPanic(t, func() { cove.ApplyWhen(v, nil, charge) })
}
