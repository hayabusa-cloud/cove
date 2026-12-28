// ©Hayabusa Cloud Co., Ltd. 2026. All rights reserved.
// Use of this source code is governed by a MIT-style
// license that can be found in the LICENSE file.

package cove_test

import (
	"slices"
	"testing"

	"code.hybscloud.com/cove"
)

func TestRequirements(t *testing.T) {
	positive := func(n int) bool { return n > 0 }
	even := func(n int) bool { return n%2 == 0 }
	one := []cove.Req[int]{positive}
	allOne, anyOne := cove.All(one...), cove.Any(one...)
	clear(one)
	if !cove.All[int]()(1) || cove.Any[int]()(1) || !allOne(1) || anyOne(-1) {
		t.Fatal("list identities")
	}
	if !cove.Need(0, cove.OrDefault(nil, cove.True[int]())) || cove.Need(0, cove.OrDefault(positive, cove.True[int]())) {
		t.Fatal("optional predicate default")
	}
	calls := 0
	count := func(n int) bool { calls++; return even(n) }
	all, anyOf := cove.All(positive, count), cove.Any(positive, count)
	if all(-2) || !anyOf(1) || calls != 0 {
		t.Fatal("no short circuit")
	}
	if !all(2) || all(3) || !anyOf(-2) || anyOf(-3) || calls != 4 {
		t.Fatal("predicate order")
	}
	length := func(s string) int { return len(s) }
	if cove.Pullback(cove.Not(even), length)("ab") || !cove.Pullback(cove.Not(even), length)("a") {
		t.Fatal("projection")
	}
}

func TestMissingPolicy(t *testing.T) {
	type v = cove.View[int, int]
	yes, no := cove.True[int](), cove.False[int]()
	allow := cove.True[v]()
	skip := cove.False[v]()
	f := v.Extract
	for name, build := range map[string]func(){
		"need":             func() { cove.Need(0, nil) },
		"run":              func() { cove.Run[int, int, int](v{}, nil) },
		"all":              func() { cove.All(no, nil) },
		"any":              func() { cove.Any(yes, nil) },
		"not":              func() { cove.Not[int](nil) },
		"fallback":         func() { cove.OrDefault(yes, nil) },
		"require":          func() { cove.Require[int]("check", nil) },
		"literal":          func() { cove.CheckRule(0, cove.Rule[int]{}) },
		"rule predicate":   func() { cove.Rule[int]{}.Req() },
		"guard":            func() { cove.Guard[int](nil, 0) },
		"rule guard":       func() { cove.GuardRule(cove.Rule[int]{}, 0) },
		"projection":       func() { cove.Pullback[int](yes, nil) },
		"lift":             func() { cove.LiftCmd[int, int, int](nil) },
		"compose":          func() { cove.Compose[int, int](f, nil) },
		"pullback command": func() { cove.PullbackCmd[int](f, nil) },
		"join":             func() { cove.Combine[int, int, int, int, int](f, f, nil) },
		"apply":            func() { cove.ApplyIf[int, int, int](v{}, skip, nil) },
		"possible":         func() { cove.Decide(allow, nil) },
		"ready":            func() { cove.Decide(nil, allow) },
	} {
		t.Run(name, func(t *testing.T) { expectPanic(t, build) })
	}
	if rep := cove.CheckRules(0, cove.Require("first", no), cove.Rule[int]{}); rep.Checked != 1 || rep.FailedRule() != "first" {
		t.Fatal(rep)
	}
}

func TestRulePredicate(t *testing.T) {
	calls := 0
	rule := cove.Require("positive", func(n int) bool { calls++; return n > 0 })
	req := rule.Req()
	if calls != 0 || rule.Match(0) || !req(1) || calls != 2 {
		t.Fatalf("expected one check per call, got %d", calls)
	}
}

func TestCheckRules(t *testing.T) {
	r1 := cove.Require("positive", func(v int) bool { return v > 0 })
	r2 := cove.Require("even", func(v int) bool { return v%2 == 0 })

	if report := cove.CheckRule(2, r1); !report.OK() || report.Checked != 1 {
		t.Fatalf("single rule success: %#v", report)
	}
	if report := cove.CheckRules(3, r1, r2); report.OK() || report.Failed != "even" || report.Checked != 2 {
		t.Fatalf("rule failure: %#v", report)
	}
	type runtime struct{ Budget int }
	pulled := cove.PullbackRule(r1, func(rt runtime) int { return rt.Budget })
	if report := cove.CheckRule(runtime{Budget: 4}, pulled); !report.OK() {
		t.Fatalf("pulled rule should pass: %#v", report)
	}
}

func TestRequireRejectsEmptyName(t *testing.T) {
	defer func() {
		r := recover()
		if r == nil {
			t.Fatal("expected panic for empty rule name")
		}
		if s, ok := r.(string); !ok || s != "cove: empty rule name" {
			t.Fatalf("unexpected panic value: %v", r)
		}
	}()
	cove.Require("", func(v int) bool { return v > 0 })
}

func TestCheckRuleUnnamedFailureStillFails(t *testing.T) {
	rule := cove.Rule[int]{Check: func(v int) bool { return v > 0 }}
	report := cove.CheckRule(0, rule)
	if report.OK() {
		t.Fatalf("unnamed failing rule must not pass: %#v", report)
	}
	if report.Failed == "" || report.Checked != 1 {
		t.Fatalf("unexpected unnamed failure report: %#v", report)
	}
}

func TestCheckRulesAllPass(t *testing.T) {
	r1 := cove.Require("positive", func(v int) bool { return v > 0 })
	r2 := cove.Require("even", func(v int) bool { return v%2 == 0 })
	report := cove.CheckRules(2, r1, r2)
	if !report.OK() || report.Checked != 2 {
		t.Fatalf("all rules should pass: %#v", report)
	}
}

func TestCheckRulesEmpty(t *testing.T) {
	report := cove.CheckRules[int](0)
	if !report.OK() || report.Checked != 0 {
		t.Fatalf("empty rules should pass: %#v", report)
	}
}

func TestRuleErrorError(t *testing.T) {
	var empty cove.RuleError
	if empty.Error() != "" {
		t.Fatalf("empty RuleError should render as empty string, got %q", empty.Error())
	}
	named := cove.RuleError("positive")
	if named.Error() != "positive" {
		t.Fatalf("named RuleError should render as its name, got %q", named.Error())
	}
}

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

func TestAppendFailures(t *testing.T) {
	calls := 0
	check := func(n int) bool { calls++; return n > 0 }
	positive := cove.Require("positive", check)
	rules := []cove.Rule[int]{positive, cove.Require("present", cove.True[int]()), {Check: check}, positive}
	dst := make([]cove.RuleError, 1, 4)
	dst[0] = "previous"
	got := cove.AppendFailures(dst, 0, rules...)
	if !slices.Equal(got, []cove.RuleError{"previous", "positive", "cove: unnamed rule", "positive"}) || &got[0] != &dst[0] || calls != 3 {
		t.Fatal(got, calls)
	}
	if first := cove.CheckRules(0, rules...); first.Failed != got[1] || first.Checked != 1 {
		t.Fatal(first)
	}
	if cove.AppendFailures(nil, 1, rules...) != nil || cove.AppendFailures(nil, 0) != nil {
		t.Fatal("no failures")
	}
	expectPanic(t, func() { cove.AppendFailures(nil, 0, positive, cove.Rule[int]{}) })
}
