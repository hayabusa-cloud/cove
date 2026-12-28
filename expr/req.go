// ©Hayabusa Cloud Co., Ltd. 2026. All rights reserved.
// Use of this source code is governed by a MIT-style
// license that can be found in the LICENSE file.

// Package expr stores Boolean requirements as trees with opaque predicate
// leaves. Use [Fold] for structural queries, [Req.Predicate] to pass a tree
// to cove and [Compile] for repeated evaluation without retaining the tree.
package expr

import "code.hybscloud.com/cove"

type kind uint8

const (
	unset kind = iota
	always
	never
	atom
	not
	all
	anyOf
)

// Negation swaps the two signs and leaves either unchanged.
type truth int8

const (
	falseOnly truth = -1
	either    truth = 0
	trueOnly  truth = 1
)

// A fixed answer can still need tests, as in All(p, False).
// Keep small counts exact so the compiler can emit in one pass.
const manyTests = ^uint8(0)

// Req is a Boolean expression on a context. Its zero value is unset.
// Use [True] for an explicit unconditional requirement.
type Req[C cove.Ambient] struct {
	kind     kind
	result   truth
	tests    uint8 // Structurally reachable atom occurrences, saturated at manyTests.
	unary    bool  // Exactly one reachable child can call a predicate.
	test     cove.Req[C]
	children []Req[C]
}

// IsZero reports whether r is unset.
func (r Req[C]) IsZero() bool { return r.kind == unset }

func (r Req[C]) validate() {
	if r.IsZero() {
		panic("expr: unset requirement")
	}
}

// OrDefault returns r if set and fallback otherwise. An unset fallback
// always panics. Resolve optional requirements before composing them.
func OrDefault[C cove.Ambient](r, fallback Req[C]) Req[C] {
	fallback.validate()
	if r.IsZero() {
		return fallback
	}
	return r
}

// True returns the constant true expression.
func True[C cove.Ambient]() Req[C] { return Req[C]{kind: always, result: trueOnly} }

// False returns the constant false expression.
func False[C cove.Ambient]() Req[C] { return Req[C]{kind: never, result: falseOnly} }

// Atom stores a non-nil predicate as one opaque leaf.
func Atom[C cove.Ambient](r cove.Req[C]) Req[C] {
	if r == nil {
		panic("expr: nil atom")
	}
	return Req[C]{kind: atom, result: either, tests: 1, test: r}
}

// Not negates a set expression.
func Not[C cove.Ambient](r Req[C]) Req[C] {
	r.validate()
	return Req[C]{kind: not, result: -r.result, tests: r.tests, unary: r.tests != 0, children: []Req[C]{r}}
}

// All evaluates left to right through the first false. The empty expression
// is [True]. For two or more children keep the input slice unchanged.
func All[C cove.Ambient](rs ...Req[C]) Req[C] { return list(all, rs) }

// Any evaluates left to right through the first true. The empty expression
// is [False]. For two or more children keep the input slice unchanged.
func Any[C cove.Ambient](rs ...Req[C]) Req[C] { return list(anyOf, rs) }

func list[C cove.Ambient](k kind, rs []Req[C]) Req[C] {
	if len(rs) == 0 {
		if k == all {
			return True[C]()
		}
		return False[C]()
	}
	if len(rs) == 1 {
		rs[0].validate()
		return rs[0]
	}
	identity := trueOnly
	if k == anyOf {
		identity = falseOnly
	}
	r := Req[C]{kind: k, result: identity, children: rs}
	active := 0
	for i := range rs {
		child := &rs[i]
		child.validate() // Even unreachable children must be set.
		if r.result == -identity {
			continue
		}
		if child.tests != 0 {
			active++
			r.tests += min(child.tests, manyTests-r.tests)
		}
		if child.result != identity {
			r.result = child.result
		}
	}
	r.unary = active == 1
	return r
}

// active returns the only child of a unary expression that can call a predicate.
func (r *Req[C]) active() *Req[C] {
	i := 0
	for r.children[i].tests == 0 {
		i++
	}
	return &r.children[i]
}

// reduce follows a unary expression to an atom or a branching list.
// The caller must evaluate that descendant even when its true and
// false exits give the same answer.
func (r *Req[C]) reduce() (base *Req[C], yes, no bool) {
	// A fixed result determines both exits. Otherwise only Not swaps them.
	yes, no = r.result != falseOnly, r.result == trueOnly
	for {
		if r.kind == not {
			yes, no = no, yes
		}
		child := r.active()
		if !child.unary {
			return child, yes, no
		}
		r = child
	}
}

// Eval tests r at ctx. An unset expression panics.
func (r Req[C]) Eval(ctx C) bool {
	return r.eval(ctx)
}

func (r *Req[C]) eval(ctx C) bool {
	if r.kind == atom {
		return r.test(ctx)
	}
	if r.tests == 0 {
		r.validate()
		return r.result == trueOnly
	}
	if r.unary {
		base, yes, no := r.reduce()
		if base.eval(ctx) {
			return yes
		}
		return no
	}
	identity := r.kind == all
	for i := range r.children {
		if r.children[i].eval(ctx) != identity {
			return !identity
		}
	}
	return identity
}

// Predicate returns the original predicate for an atom and a constant
// when evaluation calls no predicates. Otherwise it returns r.Eval.
// In that case, keep borrowed operands unchanged for the lifetime of
// the result or use [Compile]. An unset expression panics.
// Wrapping the result with [Atom] hides the original structure.
func (r Req[C]) Predicate() cove.Req[C] {
	if r.tests == 0 {
		r.validate()
		if r.result == trueOnly {
			return cove.True[C]()
		}
		return cove.False[C]()
	}
	if r.kind == atom {
		return r.test
	}
	return r.Eval
}

// Pullback adapts each atom to a new context, preserving the Boolean tree.
// It translates each shared operand range once. After retiring the source
// tree you can reuse its operand slices. The result still shares the original
// predicates and their captured data.
//
// Evaluation calls project once per reached atom, including repeated uses
// of the same subtree. Supply a pure projection.
func Pullback[C, D cove.Ambient](r Req[D], project func(C) D) Req[C] {
	if project == nil {
		panic("expr: nil projection")
	}
	r.validate()
	var out Req[C]
	projectNode(&out, &r, project)
	if len(r.children) != 0 {
		out.children = make([]Req[C], len(r.children))
		seen := make(projectedOperands[C, D])
		seen.fill(&out, &r, project)
	}
	return out
}

// Two lists can share a prefix. The operator belongs to the parent, so
// All and Any over the same range can reuse the translated children.
type operandSpan[D cove.Ambient] struct {
	first *Req[D]
	count int
}

func (r *Req[C]) span() operandSpan[C] {
	return operandSpan[C]{&r.children[0], len(r.children)}
}

func projectNode[C, D cove.Ambient](out *Req[C], r *Req[D], project func(C) D) {
	// Projection preserves the tree's structure and its test count.
	*out = Req[C]{kind: r.kind, result: r.result, tests: r.tests, unary: r.unary}
	if r.kind == atom {
		out.test = cove.Pullback(r.test, project)
	}
}

type projectedOperands[C, D cove.Ambient] map[operandSpan[D]][]Req[C]

// reserve assigns a slice to child i and reports whether it needs filling.
// Until two distinct ranges occur, the pending child holds the only slice
// another path can reuse. At the first fork record both before descending.
func (seen projectedOperands[C, D]) reserve(out *Req[C], r *Req[D], i, pending int) bool {
	dst := &out.children[i]
	key := r.children[i].span()
	if len(seen) != 0 {
		if children := seen[key]; children != nil {
			dst.children = children
			return false
		}
	} else if pending >= 0 {
		first := r.children[pending].span()
		if first == key {
			dst.children = out.children[pending].children
			return false
		}
		seen[first] = out.children[pending].children
	}
	dst.children = make([]Req[C], key.count)
	if len(seen) != 0 {
		seen[key] = dst.children
	}
	return true
}

// Leave the last new range for the loop. Only a fork requires recursion.
func (seen projectedOperands[C, D]) fill(out *Req[C], r *Req[D], project func(C) D) {
	for {
		pending := -1
		for i := range r.children {
			projectNode(&out.children[i], &r.children[i], project)
			if len(r.children[i].children) == 0 || !seen.reserve(out, r, i, pending) {
				continue
			}
			if pending >= 0 {
				seen.fill(&out.children[pending], &r.children[pending], project)
			}
			pending = i
		}
		if pending < 0 {
			return
		}
		out, r = &out.children[pending], &r.children[pending]
	}
}
