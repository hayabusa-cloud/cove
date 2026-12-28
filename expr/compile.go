// ©Hayabusa Cloud Co., Ltd. 2026. All rights reserved.
// Use of this source code is governed by a MIT-style
// license that can be found in the LICENSE file.

package expr

import "code.hybscloud.com/cove"

// Compile prepares r for repeated evaluation. It preserves the order,
// multiplicity and short-circuit behavior of [Req.Eval]. The result shares
// the predicates and their captured data, but needs no operand slices.
//
// Compile never calls a predicate. It omits operands when the expression
// structure alone guarantees a short circuit. It treats each occurrence
// of an atom independently, so All(p, Not(p), q) can retain q even when
// a pure p makes it impossible to reach q.
//
// The evaluator loops over tests. Large repeated subexpressions can share
// compiled code. Each use runs that code again. Calls that pass the result
// through unchanged need no extra stack frame. Other shared calls use stack
// space in proportion to nesting. An unset expression panics.
func Compile[C cove.Ambient](r Req[C]) cove.Req[C] {
	if r.tests == 0 || r.kind == atom {
		return r.Predicate()
	}
	if r.tests == 1 {
		leaf, yes, no := r.reduce()
		check := leaf.test
		if yes == no {
			return func(ctx C) bool {
				check(ctx)
				return yes
			}
		}
		if !yes {
			return cove.Not(check)
		}
		return check
	}
	return build(&r)
}

func build[C cove.Ambient](r *Req[C]) cove.Req[C] {
	var plan layout[C]
	if r.tests < manyTests {
		plan.tests = int(r.tests)
	} else {
		plan.blocks = make(map[listKey[C]]block)
		plan.count(r, false)
	}
	p := program[C]{
		tests: make([]branch[C], 0, plan.tests),
		calls: make([]call, 0, plan.calls),
	}
	entry := p.emit(r, exits{accept, refuse}, &plan)
	return p.predicate(entry)
}

// liveChildren includes the stopping child, which may itself call predicates.
func (r *Req[C]) liveChildren() []Req[C] {
	if r.kind == all && r.result == falseOnly || r.kind == anyOf && r.result == trueOnly {
		for i := range r.children {
			if r.children[i].result == r.result {
				return r.children[:i+1]
			}
		}
	}
	return r.children
}

// Lists can share operands without sharing a connective.
type listKey[C cove.Ambient] struct {
	operandSpan[C]
	kind kind
}

func (r *Req[C]) key() listKey[C] {
	return listKey[C]{r.span(), r.kind}
}

type block struct {
	shared bool
	entry  int // Zero until emission. A shared body starts with a test or call.
}

type layout[C cove.Ambient] struct {
	blocks       map[listKey[C]]block
	tests, calls int
	paths        [8]reduction[C]
	next         int
}

// A reduction describes a path independently of its caller's exits.
// Keep only a few recent paths so unrelated wrappers cost no heap space.
type reduction[C cove.Ambient] struct {
	key     listKey[C]
	base    *Req[C]
	yes, no bool
}

func (l *layout[C]) lookup(r *Req[C]) *reduction[C] {
	key := r.key()
	for i := range l.paths {
		if l.paths[i].key == key {
			return &l.paths[i]
		}
	}
	v := &l.paths[l.next]
	l.next = (l.next + 1) % len(l.paths)
	v.key = key
	v.base, v.yes, v.no = r.reduce()
	return v
}

// Walk a short prefix directly. This also lets distinct outer wrappers
// reach a common suffix. A wide list can be expensive on its own.
func (l *layout[C]) reduce(r *Req[C], out exits) (*Req[C], exits) {
	if r.result != either {
		target := out.next(r.result == trueOnly)
		out = exits{target, target}
	}
	budget := 16
	for r.unary {
		budget -= len(r.children)
		if budget < 0 {
			v := l.lookup(r)
			return v.base, exits{out.next(v.yes), out.next(v.no)}
		}
		if r.kind == not {
			out.yes, out.no = out.no, out.yes
		}
		r = r.active()
	}
	return r, out
}

// In large programs, inline short lists to limit planning and call costs.
// The counter saturates at manyTests, but even an exactly counted list
// can dominate storage when it occurs many times.
const minSharedTests = 64

// count reserves each body once and one call per use of a shared body.
// The first use needs a reservation only when a second use appears.
// Emission can omit calls that return directly to the caller.
func (l *layout[C]) count(r *Req[C], track bool) {
	if r.unary {
		r, _ = l.reduce(r, exits{})
	}
	if track {
		key := r.key()
		if b, ok := l.blocks[key]; ok {
			l.calls++
			if !b.shared {
				l.blocks[key] = block{shared: true}
				l.calls++
			}
			return
		}
		l.blocks[key] = block{}
	}

	// Paths to a shareable list diverge at two shareable children.
	// Delay counting the first until we know whether a second exists.
	var first *Req[C]
	children := r.liveChildren()
	for i := range children {
		child := &children[i]
		switch {
		case child.tests < minSharedTests:
			l.tests += int(child.tests)
		case first == nil:
			first = child
		default:
			track = true
			l.count(child, true)
		}
	}
	if first != nil {
		l.count(first, track)
	}
}

// Each address denotes an exit, a test (firstTest + i), or a call (^i).
// The separate call table keeps the ordinary test loop unchanged.
const (
	refuse = iota
	accept
	firstTest
)

type exits struct{ yes, no int }

func (e exits) next(ok bool) int {
	if ok {
		return e.yes
	}
	return e.no
}

// A shared body can return directly when every answer it can produce
// passes through unchanged. The other exit may lead anywhere.
func (e exits) returns(result truth) bool {
	return (result == falseOnly || e.yes == accept) &&
		(result == trueOnly || e.no == refuse)
}

type branch[C cove.Ambient] struct {
	check cove.Req[C]
	exits
}

type call struct {
	entry int
	exits
}

type program[C cove.Ambient] struct {
	tests []branch[C]
	calls []call
}

func (p program[C]) predicate(entry int) cove.Req[C] {
	if len(p.calls) != 0 {
		return func(ctx C) bool { return p.eval(entry, ctx) }
	}
	// Keep the flat loop independent of the call table. Spell out
	// the branch here so the closure calls only the predicate.
	tests := p.tests
	return func(ctx C) bool {
		pc := entry
		for pc >= firstTest {
			t := tests[pc-firstTest]
			if t.check(ctx) {
				pc = t.yes
			} else {
				pc = t.no
			}
		}
		return pc == accept
	}
}

func (p program[C]) eval(pc int, ctx C) bool {
	for {
		for pc >= firstTest {
			t := p.tests[pc-firstTest]
			pc = t.next(t.check(ctx))
		}
		if pc >= 0 {
			return pc == accept
		}
		c := p.calls[^pc]
		pc = c.next(p.eval(c.entry, ctx))
	}
}

// emit builds the suffix first. Each target is an exit or a previously
// emitted instruction. Negation exchanges the exits.
func (p *program[C]) emit(r *Req[C], out exits, plan *layout[C]) int {
	if r.tests == 0 {
		return out.next(r.result == trueOnly)
	}
	if r.unary {
		r, out = plan.reduce(r, out)
	}
	if r.kind == atom {
		pc := firstTest + len(p.tests)
		p.tests = append(p.tests, branch[C]{r.test, out})
		return pc
	}
	if r.tests >= minSharedTests && len(plan.blocks) != 0 {
		key := r.key()
		if b := plan.blocks[key]; b.shared {
			if b.entry == 0 {
				b.entry = p.emitList(r, exits{accept, refuse}, plan)
				plan.blocks[key] = b
			}
			if out.returns(r.result) {
				return b.entry
			}
			pc := ^len(p.calls)
			p.calls = append(p.calls, call{b.entry, out})
			return pc
		}
	}
	return p.emitList(r, out, plan)
}

func (p *program[C]) emitList(r *Req[C], out exits, plan *layout[C]) int {
	// Prepend each operand to the path that continues the list.
	next := &out.yes
	if r.kind == anyOf {
		next = &out.no
	}
	children := r.liveChildren()
	for i := len(children) - 1; i >= 0; i-- {
		*next = p.emit(&children[i], out, plan)
	}
	return *next
}
