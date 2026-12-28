// ©Hayabusa Cloud Co., Ltd. 2026. All rights reserved.
// Use of this source code is governed by a MIT-style
// license that can be found in the LICENSE file.

package cove

// Rule names a requirement for diagnostics. Use [Require] to check both
// fields at construction. If a literal omits Name, a failed check reports
// "cove: unnamed rule".
type Rule[C Ambient] struct {
	Name  string
	Check Req[C]
}

// Match reports whether ctx satisfies the rule. A missing check panics.
func (r Rule[C]) Match(ctx C) bool { return r.Check(ctx) }

// Req returns the stored requirement without evaluating it. A missing check panics.
func (r Rule[C]) Req() Req[C] {
	checkReq(r.Check)
	return r.Check
}

// RuleError names a failed rule.
type RuleError string

// Error returns the failed rule label.
func (e RuleError) Error() string { return string(e) }

const unnamedRuleFailure RuleError = "cove: unnamed rule"

// Report records the result of checking one or more named rules.
type Report struct {
	Failed  RuleError // zero value means success
	Checked int       // number examined, including the first failure
}

// OK reports whether every checked rule passed.
func (r Report) OK() bool { return r.Failed == "" }

// FailedRule reports the first failed rule label, or "" on success.
func (r Report) FailedRule() string { return string(r.Failed) }

// Err returns the first failed rule as an error, or nil on success.
func (r Report) Err() error {
	if r.OK() {
		return nil
	}
	return r.Failed
}

// ruleFailure converts a rule name to a failure label while keeping [Report.OK]
// sound for direct [Rule] literals that bypass [Require].
func ruleFailure(name string) RuleError {
	if name == "" {
		return unnamedRuleFailure
	}
	return RuleError(name)
}

// Require constructs a named rule. It panics if name is empty or check is nil.
func Require[C Ambient](name string, check Req[C]) Rule[C] {
	if name == "" {
		panic("cove: empty rule name")
	}
	checkReq(check)
	return Rule[C]{Name: name, Check: check}
}

// PullbackRule adapts the check to a new context and keeps the rule name.
func PullbackRule[C, D Ambient](rule Rule[D], project func(C) D) Rule[C] {
	return Rule[C]{Name: rule.Name, Check: Pullback(rule.Check, project)}
}

// CheckRule checks a single rule. A missing check panics.
func CheckRule[C Ambient](ctx C, rule Rule[C]) Report {
	if rule.Match(ctx) {
		return Report{Checked: 1}
	}
	return Report{Failed: ruleFailure(rule.Name), Checked: 1}
}

// CheckRules checks rules from left to right and stops at the first failure.
// A missing check panics only when reached.
func CheckRules[C Ambient](ctx C, rules ...Rule[C]) Report {
	for i, rule := range rules {
		if !rule.Match(ctx) {
			return Report{Failed: ruleFailure(rule.Name), Checked: i + 1}
		}
	}
	return Report{Checked: len(rules)}
}

// AppendFailures appends every failed label to dst in rule order, including
// duplicates. It checks each rule once. A missing check panics. Use
// [CheckRules] to stop at the first failure instead.
func AppendFailures[C Ambient](dst []RuleError, ctx C, rules ...Rule[C]) []RuleError {
	for _, rule := range rules {
		if !rule.Match(ctx) {
			dst = append(dst, ruleFailure(rule.Name))
		}
	}
	return dst
}
