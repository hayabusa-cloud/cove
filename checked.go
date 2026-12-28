// ©Hayabusa Cloud Co., Ltd. 2026. All rights reserved.
// Use of this source code is governed by a MIT-style
// license that can be found in the LICENSE file.

package cove

// Checked pairs a value with a requirement.
type Checked[C Ambient, A Focus] struct {
	Req   Req[C]
	Value A
}

// Guarded pairs a value with a named rule.
type Guarded[C Ambient, A Focus] struct {
	Rule  Rule[C]
	Value A
}

// Guard constructs a checked value. The requirement must be non-nil.
func Guard[C Ambient, A Focus](req Req[C], value A) Checked[C, A] {
	checkReq(req)
	return Checked[C, A]{Req: req, Value: value}
}

// Check reports whether ctx satisfies c's requirement.
func (c Checked[C, A]) Check(ctx C) bool { return c.Req(ctx) }

// PullbackChecked adapts the requirement to a new context and keeps the value.
func PullbackChecked[C, D Ambient, A Focus](checked Checked[D, A], project func(C) D) Checked[C, A] {
	return Checked[C, A]{Req: Pullback(checked.Req, project), Value: checked.Value}
}

// IntoView tests the requirement at ctx. On failure it returns a zero view and false.
func (c Checked[C, A]) IntoView(ctx C) (View[C, A], bool) {
	if !c.Check(ctx) {
		return View[C, A]{}, false
	}
	return Observe(ctx, c.Value), true
}

// MustView returns a view and panics if c's requirement does not hold.
func (c Checked[C, A]) MustView(ctx C) View[C, A] {
	if v, ok := c.IntoView(ctx); ok {
		return v
	}
	panic("cove: requirement does not hold")
}

// MapChecked eagerly maps the value and preserves the requirement.
func MapChecked[C Ambient, A, B Focus](c Checked[C, A], f func(A) B) Checked[C, B] {
	checkReq(c.Req)
	return Checked[C, B]{Req: c.Req, Value: f(c.Value)}
}

// GuardRule constructs a guarded value. The rule must have a check.
func GuardRule[C Ambient, A Focus](rule Rule[C], value A) Guarded[C, A] {
	checkReq(rule.Check)
	return Guarded[C, A]{Rule: rule, Value: value}
}

// Check reports whether ctx satisfies the named rule.
func (g Guarded[C, A]) Check(ctx C) Report { return CheckRule(ctx, g.Rule) }

// PullbackGuarded adapts the rule to a new context and keeps its name and the value.
func PullbackGuarded[C, D Ambient, A Focus](guarded Guarded[D, A], project func(C) D) Guarded[C, A] {
	return Guarded[C, A]{Rule: PullbackRule(guarded.Rule, project), Value: guarded.Value}
}

// IntoView tests the rule at ctx. On failure it returns a zero view and the failure report.
func (g Guarded[C, A]) IntoView(ctx C) (View[C, A], Report) {
	report := g.Check(ctx)
	if !report.OK() {
		return View[C, A]{}, report
	}
	return Observe(ctx, g.Value), report
}

// MapGuarded eagerly maps the value and preserves the rule.
func MapGuarded[C Ambient, A, B Focus](g Guarded[C, A], f func(A) B) Guarded[C, B] {
	checkReq(g.Rule.Check)
	return Guarded[C, B]{Rule: g.Rule, Value: f(g.Value)}
}
