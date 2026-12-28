// ©Hayabusa Cloud Co., Ltd. 2026. All rights reserved.
// Use of this source code is governed by a MIT-style
// license that can be found in the LICENSE file.

package expr_test

import (
	"fmt"
	"runtime"
	"slices"
	"testing"

	"code.hybscloud.com/cove"
	"code.hybscloud.com/cove/expr"
)

func TestCompileTrace(t *testing.T) {
	var trace []int
	bit := func(mask int) expr.Req[int] {
		return expr.Atom(func(n int) bool {
			trace = append(trace, mask)
			return n&mask != 0
		})
	}
	a, b, c := bit(1), bit(2), bit(4)
	yes, no := expr.True[int](), expr.False[int]()
	stop := expr.All(a, no, b)
	wrapped := a
	for range 64 {
		wrapped = expr.Any(no, expr.All(yes, wrapped))
	}
	part := a
	for range 7 {
		part = expr.All(part, part)
	}
	shared := expr.All(part, part, part, part)
	// Each wrapper has one active child, even when that child has
	// enough tests to saturate the count.
	group := expr.All(yes, expr.Any(no, expr.Not(expr.All(a, b))))
	large := expr.Any(no, expr.All(yes, shared))
	// The same operand range can have different operators. A shared
	// start can also have different lengths.
	args := []expr.Req[int]{shared, b, c}
	either, both := expr.Any(args[:2]...), expr.All(args[:2]...)
	all := expr.All(args...)
	// Interpret the full syntax independently of the tree evaluator and compiler.
	alg := expr.Algebra[int, cove.Req[int]]{
		True: cove.True[int](), False: cove.False[int](),
		Atom: func(p cove.Req[int]) cove.Req[int] { return p },
		Not:  cove.Not[int],
		All:  func(ps []cove.Req[int]) cove.Req[int] { return cove.All(ps...) },
		Any:  func(ps []cove.Req[int]) cove.Req[int] { return cove.Any(ps...) },
	}
	for _, tree := range []expr.Req[int]{
		yes, no, a, expr.Not(a),
		expr.Not(expr.Any(no, expr.Not(expr.All(yes, a, yes)))),
		expr.Not(expr.All(yes, expr.Any(no, a))),
		stop, expr.Not(stop), expr.Any(a, yes, b), expr.Not(expr.Any(a, yes, b)),
		expr.Any(no, expr.All(yes, a, no, b), no),
		expr.Any(expr.All(a, b), expr.All(a, expr.Not(c)), no),
		expr.Not(expr.All(expr.Any(no, b), yes, expr.Not(expr.Any(c, a)))),
		expr.All(b, expr.Not(expr.Any(c, yes, a)), a),
		expr.Any(b, expr.Not(stop), c),
		expr.Any(stop, expr.All(b, c), stop, a),
		expr.Any(stop, stop, stop, c),
		// The single call to a selects the next test. Even a fixed
		// answer must call a before continuing with b or c.
		expr.Any(expr.All(wrapped, b), c),
		expr.Any(expr.All(expr.Not(wrapped), b), c),
		expr.Any(expr.All(expr.Any(wrapped, yes), b), c),
		expr.Any(expr.All(expr.All(wrapped, no), b), c),
		expr.All(expr.Any(wrapped, b), expr.Any(wrapped, c), expr.Not(wrapped)),
		expr.Any(group, c),
		expr.Any(expr.All(group, no, b), c),
		expr.All(expr.Any(group, yes, b), c),
		expr.Any(expr.Not(large), large),
		expr.All(expr.Any(large, yes), expr.Not(large)),
		// Each use of part has an exact count. Only the whole tree saturates.
		expr.Any(expr.All(part, b), expr.All(expr.Not(part), c), part),
		expr.Any(expr.Not(either), expr.All(both, expr.Not(all))),
		// The last use returns directly. A negated last use swaps both exits.
		expr.Any(expr.All(both, c), both),
		expr.Any(expr.All(both, c), expr.Not(both)),
		expr.Not(expr.Not(both)),
		expr.Any(expr.Not(expr.Not(shared)), expr.Not(shared)),
		expr.Any(expr.All(shared, b), expr.All(expr.Not(shared), c), shared),
		expr.All(expr.Any(b, shared), expr.Any(shared, c), expr.Not(shared)),
		expr.All(expr.Any(shared, yes, c), b, no, shared),
	} {
		trace = trace[:0]
		project := func(n int) int { trace = append(trace, 0); return n }
		tree = expr.Pullback(tree, project)
		reference := expr.Fold(tree, alg)
		checks := []cove.Req[int]{tree.Eval, tree.Predicate(), expr.Compile(tree)}
		if len(trace) != 0 {
			t.Fatal("setup evaluated an atom")
		}
		for n := range 8 {
			trace = trace[:0]
			want := reference(n)
			calls := slices.Clone(trace)
			for i, check := range checks {
				trace = trace[:0]
				if got := check(n); got != want || !slices.Equal(calls, trace) {
					t.Fatalf("check %d, input %d: got %t %v, want %t %v", i, n, got, trace, want, calls)
				}
			}
		}
	}
}

func TestCompileRetiresTree(t *testing.T) {
	positive := expr.Atom(func(n int) bool { return n > 0 })
	operands := []expr.Req[int]{positive, expr.Not(expr.False[int]())}
	check := expr.Compile(expr.All(operands...))
	clear(operands)
	if !check(1) || check(0) {
		t.Fatal("compiled check depends on operand storage")
	}
}

func TestCompileRepeatedWrappers(t *testing.T) {
	for _, width := range []int{1, 128} {
		calls := 0
		p := expr.Atom(func(n int) bool {
			calls++
			return n > 0
		})
		body := make([]expr.Req[int], width)
		for i := range body {
			body[i] = p
		}
		// Three unary lists share their first operand. Both the operator
		// and the length matter to the answer after the body runs.
		const n = 32
		args := make([]expr.Req[int], n+1)
		args[0] = expr.All(body...)
		for i := 1; i < n; i++ {
			args[i] = expr.True[int]()
		}
		args[n] = expr.False[int]()
		pass := expr.All(args[:n]...)
		yes := expr.Any(args[:n]...)
		no := expr.All(args...)
		all := expr.Compile(expr.All(yes, pass, yes))
		anyOf := expr.Compile(expr.Any(no, pass, no))
		clear(args)
		clear(body)
		if calls != 0 {
			t.Fatal("setup evaluated an atom")
		}
		verify := func(check cove.Req[int], input, wantCalls int) {
			t.Helper()
			calls = 0
			want := input > 0
			if got := check(input); got != want || calls != wantCalls {
				t.Fatalf("width %d: got %t and %d calls, want %t and %d", width, got, calls, want, wantCalls)
			}
		}
		verify(all, 0, 2)
		verify(all, 1, 3*width)
		verify(anyOf, 0, 3)
		verify(anyOf, 1, 2*width)
	}
}

var stored cove.Req[int]

func TestNegationRun(t *testing.T) {
	atom := expr.Atom(func(n int) bool { return n > 0 })
	const depth = 4096
	even := atom
	for range depth {
		even = expr.Not(even)
	}
	// A structural visitor can distinguish every Not, including pairs.
	count := expr.Algebra[int, int]{
		Atom: func(cove.Req[int]) int { return 0 },
		Not:  func(n int) int { return n + 1 },
		All:  func([]int) int { panic("unexpected All") },
		Any:  func([]int) int { panic("unexpected Any") },
	}
	for i, tree := range []expr.Req[int]{even, expr.Not(even)} {
		pulled := expr.Pullback(tree, func(n int) int { return -n })
		if got := expr.Fold(pulled, count); got != depth+i {
			t.Fatalf("fold counted %d negations, want %d", got, depth+i)
		}
		check := expr.Compile(tree)
		for _, n := range []int{-1, 1} {
			want := (n > 0) != (i == 1)
			if tree.Eval(n) != want || check(n) != want || pulled.Eval(-n) != want {
				t.Fatalf("%d negations, input %d, want %t", depth+i, n, want)
			}
		}
	}
	if n := testing.AllocsPerRun(100, func() { stored = expr.Compile(even) }); n != 0 {
		t.Fatalf("compiling an unchanged atom allocated %v times", n)
	}
}

func TestCompileSharedOperands(t *testing.T) {
	positive := expr.Atom(func(n int) bool { return n > 0 })
	args := []expr.Req[int]{positive, positive}
	tree := expr.All(args...)
	for range 8 {
		tree = expr.All(tree, tree)
	}

	// Adding shared bodies within the same small planning table should
	// grow the program without allocating a closure for each body.
	setup := func() float64 {
		return testing.AllocsPerRun(20, func() { stored = expr.Compile(tree) })
	}
	want := setup()
	for range 3 {
		tree = expr.All(tree, tree)
	}
	if got := setup(); got > want {
		t.Fatalf("setup allocations grew from %v to %v", want, got)
	}
	check := stored
	clear(args)

	n := 0
	if allocs := testing.AllocsPerRun(100, func() {
		n++
		if check(n%2) != (n%2 == 1) {
			t.Fatal("lost a call or retained the source operands")
		}
	}); allocs != 0 {
		t.Fatalf("shared evaluation allocated %v times", allocs)
	}
}

func TestCompileDistinctWrappers(t *testing.T) {
	p := expr.Atom(func(n int) bool { return n > 0 })
	flat, wrapped := make([]expr.Req[int], 32), make([]expr.Req[int], 32)
	for i := range flat {
		flat[i], wrapped[i] = p, p
		for range 64 {
			wrapped[i] = expr.Not(wrapped[i])
		}
	}
	allocs := func(tree expr.Req[int]) float64 {
		return testing.AllocsPerRun(20, func() { stored = expr.Compile(tree) })
	}
	want := allocs(expr.All(flat...))
	if got := allocs(expr.All(wrapped...)); got > want {
		t.Fatalf("distinct wrappers allocated %v times, flat setup allocated %v", got, want)
	}
	if !stored(1) || stored(0) {
		t.Fatal("lost negation parity")
	}
}

func TestCompileSharedTail(t *testing.T) {
	const depth = 256
	for _, fixed := range []bool{false, true} {
		outer, inner, stop := expr.Any[int], expr.All[int], expr.False[int]()
		if fixed {
			outer, inner, stop = expr.All[int], expr.Any[int], expr.True[int]()
		}

		var pcs [depth]uintptr
		calls := 0
		leaf := expr.Atom(func(int) bool {
			calls++
			// One frame per level would fill the buffer.
			if runtime.Callers(0, pcs[:]) == len(pcs) {
				t.Fatalf("shared tail grew the stack for fixed answer %t", fixed)
			}
			return !fixed
		})
		skip := expr.Atom(func(int) bool { return fixed })
		tree := inner(leaf, stop)
		for range depth {
			// Both uses share the body. The first short-circuits before
			// reaching it. The second passes its only answer through.
			tree = outer(inner(skip, tree), inner(expr.Not(stop), tree))
		}
		if got := expr.Compile(tree)(0); got != fixed || calls != 1 {
			t.Fatalf("answer %t, calls %d, want %t and one call", got, calls, fixed)
		}

		// A caller with work left on the reachable exit must still run it.
		calls = 0
		if got := expr.Compile(outer(tree, leaf))(0); got == fixed || calls != 2 {
			t.Fatalf("answer %t, calls %d, want %t and two calls", got, calls, !fixed)
		}
	}
}

func TestCompileUnreachableOperands(t *testing.T) {
	yes, no := expr.True[int](), expr.False[int]()
	neverCalled := expr.Atom(func(int) bool {
		t.Fatal("unreachable atom")
		return false
	})
	allocs := func(tree expr.Req[int]) float64 {
		return testing.AllocsPerRun(100, func() { stored = expr.Compile(tree) })
	}
	// A constant prefix leaves no test program to allocate.
	want := allocs(yes)
	for _, tree := range []expr.Req[int]{
		expr.All(no, neverCalled),
		expr.Any(expr.Not(expr.All(yes, no)), neverCalled),
	} {
		if got := allocs(tree); got > want {
			t.Fatalf("setup allocated %v times, constant allocated %v", got, want)
		}
		if stored(0) != tree.Eval(0) {
			t.Fatal("wrong constant")
		}
	}

	// An absent option leaves the predicate unchanged. A negation
	// or a fixed answer needs at most one wrapper around that call.
	p := expr.Atom(func(n int) bool { return n > 0 })
	stop := expr.All(p, no, neverCalled)
	optional := expr.OrDefault(expr.Req[int]{}, yes)
	if got := allocs(expr.All(p, optional)); got != 0 {
		t.Fatalf("compiling an unchanged predicate allocated %v times", got)
	}
	for _, tree := range []expr.Req[int]{expr.Not(expr.Any(no, p)), stop} {
		if got := allocs(tree); got > 1 {
			t.Fatalf("compiling one call allocated %v times", got)
		}
	}

	// Both programs have four reachable tests. Early stops should not
	// require extra storage for list boundaries.
	want = allocs(expr.Any(p, p, p, p))
	if got := allocs(expr.Any(stop, stop, stop, p)); got > want {
		t.Fatalf("setup with stops allocated %v times, flat setup allocated %v", got, want)
	}
	if !stored(1) || stored(0) {
		t.Fatal("lost the final operand")
	}
}

func TestPreparedAllocations(t *testing.T) {
	atom := expr.Atom(func(n int) bool { return n > 0 })
	if n := testing.AllocsPerRun(1000, func() { stored = atom.Predicate() }); n != 0 || !stored(1) {
		t.Fatalf("storing atom predicate allocated %v times", n)
	}
	check := expr.Compile(expr.All(atom, expr.Not(expr.Atom(func(n int) bool { return n%2 == 0 }))))
	n := 0
	if allocs := testing.AllocsPerRun(1000, func() {
		n++
		if check(n) != (n%2 == 1) {
			t.Fatal(n)
		}
	}); allocs != 0 {
		t.Fatalf("compiled check allocated %v times", allocs)
	}
}

func ExampleCompile() {
	type request struct{ size, credit int }
	prepare := func(optional expr.Req[request]) cove.Req[request] {
		fits := expr.Atom(func(r request) bool { return r.size <= r.credit })
		return expr.Compile(expr.All(fits, expr.OrDefault(optional, expr.True[request]())))
	}
	standard := prepare(expr.Req[request]{})
	paused := prepare(expr.False[request]())
	fmt.Println(standard(request{5, 3}), standard(request{5, 8}), paused(request{5, 8}))
	// Output: false true false
}
