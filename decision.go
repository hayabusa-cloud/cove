// ©Hayabusa Cloud Co., Ltd. 2026. All rights reserved.
// Use of this source code is governed by a MIT-style
// license that can be found in the LICENSE file.

package cove

// Decision describes the evidence for one action on one invocation.
// Only [Permit] authorizes proceeding. The numbers have no ordering meaning.
// Decision combinators treat the zero value and unknown values as [Hold].
type Decision uint8

const (
	// Hold means that neither permission nor final refusal is established.
	Hold Decision = iota
	// Permit means every current situation consistent with the observation allows the action.
	Permit
	// Reject means no admissible opportunity remains, including now.
	Reject
)

func (d Decision) normalized() Decision {
	if d == Permit || d == Reject {
		return d
	}
	return Hold
}

// A stopping answer decides the fold. Only a list of identities returns
// the identity. Every remaining case gives Hold.
type decisionRule struct{ identity, stop Decision }

func conjunction() decisionRule { return decisionRule{Permit, Reject} }
func disjunction() decisionRule { return decisionRule{Reject, Permit} }

func (r decisionRule) combine(a, b Decision) Decision {
	if a == r.stop || b == r.stop {
		return r.stop
	}
	if a == r.identity && b == r.identity {
		return r.identity
	}
	return Hold
}

// And combines requirements for the same action, observation and horizon.
// Separate answers may miss a conflict. For an exact decision, [Combine]
// related facts before classifying them. Unknown operands count as [Hold].
func (d Decision) And(other Decision) Decision {
	return conjunction().combine(d, other)
}

// Or combines alternative reasons to permit the same action.
// Alternatives can cover all current possibilities jointly even when each
// returns [Hold] on its own. Unknown operands count as [Hold].
func (d Decision) Or(other Decision) Decision {
	return disjunction().combine(d, other)
}

// Decide returns [Permit] when ready holds. Otherwise it returns [Reject]
// if possible is false and [Hold] if possible is true. A false possible
// must rule out every opportunity for this invocation, including now.
func Decide[C Ambient, A Focus](ready, possible Cmd[C, A, bool]) Cmd[C, A, Decision] {
	checkReq(ready)
	checkReq(possible)
	return func(v View[C, A]) Decision {
		if ready(v) {
			return Permit
		}
		if !possible(v) {
			return Reject
		}
		return Hold
	}
}

// Conjoin evaluates checks in order through the first [Reject], even after
// [Hold]. An empty conjunction permits.
// For two or more checks, keep the input slice unchanged.
func Conjoin[C Ambient, A Focus](checks ...Cmd[C, A, Decision]) Cmd[C, A, Decision] {
	return foldDecisions(conjunction(), checks)
}

// Disjoin evaluates checks in order through the first [Permit], even after
// [Hold]. An empty disjunction rejects.
// For two or more checks, keep the input slice unchanged.
func Disjoin[C Ambient, A Focus](checks ...Cmd[C, A, Decision]) Cmd[C, A, Decision] {
	return foldDecisions(disjunction(), checks)
}

// validateChecks returns the last check, or nil for an empty list.
// For fewer than two checks this is enough to evaluate the whole list.
func validateChecks[C Ambient, A Focus](checks []Cmd[C, A, Decision]) (last Cmd[C, A, Decision]) {
	for _, last = range checks {
		if last == nil {
			panic("cove: nil decision command")
		}
	}
	return last
}

func foldDecisions[C Ambient, A Focus](rule decisionRule, checks []Cmd[C, A, Decision]) Cmd[C, A, Decision] {
	check := validateChecks(checks)
	if len(checks) < 2 {
		return func(v View[C, A]) Decision {
			if check == nil {
				return rule.identity
			}
			return check(v).normalized()
		}
	}
	return func(v View[C, A]) Decision {
		result := rule.identity
		for _, check := range checks {
			switch check(v) {
			case rule.stop:
				return rule.stop
			case rule.identity:
				continue
			default:
				result = Hold
			}
		}
		return result
	}
}

// DecisionReport explains one ordered decision without rechecking its inputs.
// Index identifies the first check that stopped evaluation, or the first
// [Hold] if no check stopped it. It is -1 when all checks returned the
// identity, including an empty list.
type DecisionReport struct {
	Decision Decision
	Index    int // zero-based position in the supplied checks, or -1
	Checked  int // number examined, including the stopping check
}

// ExplainAll evaluates checks like [Conjoin] and identifies the first
// [Reject] even after a [Hold].
// For two or more checks, keep the input slice unchanged.
func ExplainAll[C Ambient, A Focus](checks ...Cmd[C, A, Decision]) Cmd[C, A, DecisionReport] {
	return explain(conjunction(), checks)
}

// ExplainAny evaluates checks like [Disjoin] and identifies the first
// [Permit] even after a [Hold].
// For two or more checks, keep the input slice unchanged.
func ExplainAny[C Ambient, A Focus](checks ...Cmd[C, A, Decision]) Cmd[C, A, DecisionReport] {
	return explain(disjunction(), checks)
}

func explain[C Ambient, A Focus](rule decisionRule, checks []Cmd[C, A, Decision]) Cmd[C, A, DecisionReport] {
	check := validateChecks(checks)
	if len(checks) < 2 {
		return func(v View[C, A]) DecisionReport {
			if check == nil {
				return DecisionReport{Decision: rule.identity, Index: -1}
			}
			d := check(v).normalized()
			index := 0
			if d == rule.identity {
				index = -1
			}
			return DecisionReport{Decision: d, Index: index, Checked: 1}
		}
	}
	return func(v View[C, A]) DecisionReport {
		report := DecisionReport{Decision: rule.identity, Index: -1, Checked: len(checks)}
		for i, check := range checks {
			switch check(v) {
			case rule.stop:
				return DecisionReport{Decision: rule.stop, Index: i, Checked: i + 1}
			case rule.identity:
				continue
			default:
				if report.Index < 0 {
					report.Decision, report.Index = Hold, i
				}
			}
		}
		return report
	}
}
