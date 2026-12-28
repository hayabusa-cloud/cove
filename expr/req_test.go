// ©Hayabusa Cloud Co., Ltd. 2026. All rights reserved.
// Use of this source code is governed by a MIT-style
// license that can be found in the LICENSE file.

package expr_test

import (
	"fmt"
	"slices"
	"testing"

	"code.hybscloud.com/cove"
	"code.hybscloud.com/cove/expr"
)

func TestPullback(t *testing.T) {
	type state struct{ n int }
	calls := 0
	project := func(s state) int { calls++; return s.n }
	positive := expr.Atom(func(x int) bool { return x > 0 })
	even := expr.Atom(func(x int) bool { return x%2 == 0 })
	e := expr.All(positive, expr.Not(expr.Any(even, expr.False[int]())), expr.True[int]())
	pulled := expr.Pullback(e, project)
	if calls != 0 {
		t.Fatal("projected during construction")
	}
	for _, n := range []int{-1, 0, 2, 3} {
		calls = 0
		if got := pulled.Eval(state{n}); got != e.Eval(n) || got != (n == 3) {
			t.Fatalf("wrong result for %d", n)
		}
		want := 1
		if n > 0 {
			want++
		}
		if calls != want {
			t.Fatalf("%d projections, want %d", calls, want)
		}
	}
	box := func(n int) state { return state{n} }
	nested := expr.Pullback(pulled, box)
	direct := expr.Pullback(e, func(n int) int { return project(box(n)) })
	pred := pulled.Predicate()
	rule := cove.Require("odd", pred)
	for n := -2; n < 5; n++ {
		if nested.Eval(n) != direct.Eval(n) || pred(box(n)) != e.Eval(n) || cove.CheckRule(box(n), rule).OK() != e.Eval(n) {
			t.Fatal(n)
		}
	}
}

func TestPullbackSharedOperands(t *testing.T) {
	positive := expr.Atom(func(n int) bool { return n > 0 })
	shared := expr.All(positive, positive)
	linear := shared
	const depth = 12
	for i := 1; i < depth; i++ {
		shared = expr.All(shared, shared)
		linear = expr.All(linear, expr.True[int]())
	}

	calls := 0
	project := func(n int) int { calls++; return n }
	var pulled expr.Req[int]
	allocs := func(r expr.Req[int]) float64 {
		return testing.AllocsPerRun(20, func() { pulled = expr.Pullback(r, project) })
	}
	// Both inputs have the same number of distinct lists and atoms.
	plain := allocs(linear)
	if got := allocs(shared); got > plain {
		t.Fatalf("shared setup allocated %v times, linear setup allocated %v", got, plain)
	}
	if calls != 0 || !pulled.Eval(1) || calls != 1<<depth {
		t.Fatalf("projection calls = %d, want one per occurrence", calls)
	}
	calls = 0
	if pulled.Eval(0) || calls != 1 {
		t.Fatalf("short circuit after %d projections, want one", calls)
	}

	// The left branch can reuse the right branch's reserved slice
	// before it is filled. Both occurrences must still run.
	calls = 0
	base := allocs(expr.Any(expr.Not(expr.False[int]()), shared))
	wrapped := expr.Any(expr.Not(shared), shared)
	if got := allocs(wrapped); got > base {
		t.Fatalf("reusing a pending operand range added %v allocations", got-base)
	}

	// Each list above the first fork needs only its output slice.
	const levels = 1024
	for range levels / 2 {
		wrapped = expr.Any(expr.All(expr.True[int](), wrapped), expr.False[int]())
	}
	if got := allocs(wrapped); got > base+levels {
		t.Fatalf("%d lists added %v allocations", levels, got-base)
	}
	if calls != 0 || !pulled.Eval(1) || calls != 2<<depth {
		t.Fatalf("wrapped projection calls = %d, want one per occurrence", calls)
	}
}

func TestPullbackOverlappingOperands(t *testing.T) {
	bit := func(mask int) expr.Req[int] {
		return expr.Atom(func(n int) bool { return n&mask != 0 })
	}
	args := []expr.Req[int]{bit(1), bit(2), bit(4)}
	either, both := expr.Any(args[:2]...), expr.All(args[:2]...)
	all := expr.All(args...)
	r := expr.Any(expr.Not(either), expr.All(both, expr.Not(all)))
	pulled := expr.Pullback(r, func(n int) int { return n })
	clear(args) // Retire the source expression.
	for n := range 8 {
		if got, want := pulled.Eval(n), n&3 == 0 || n == 3; got != want {
			t.Fatalf("input %d: got %t, want %t", n, got, want)
		}
	}
}

func TestFold(t *testing.T) {
	var order []string
	var lists [][]int
	leaf := expr.Atom(func(int) bool { t.Fatal("predicate ran during fold"); return true })
	e := expr.Any(expr.All(expr.True[int](), expr.Not(leaf)), expr.All(expr.False[int](), leaf))
	alg := expr.Algebra[int, int]{
		True: 1, False: 0,
		Atom: func(cove.Req[int]) int { order = append(order, "atom"); return 2 },
		Not:  func(n int) int { order = append(order, "not"); return -n },
		All:  func(ns []int) int { order = append(order, "all"); lists = append(lists, ns); return ns[0] + ns[1] },
		Any:  func(ns []int) int { order = append(order, "any"); lists = append(lists, ns); return ns[0] + ns[1] },
	}
	if got := expr.Fold(e, alg); got != 1 || !slices.Equal(order, []string{"atom", "not", "all", "atom", "all", "any"}) {
		t.Fatal(got, order)
	}
	if !slices.Equal(lists[0], []int{1, -2}) || !slices.Equal(lists[1], []int{0, 2}) || !slices.Equal(lists[2], []int{-1, 2}) {
		t.Fatal(lists)
	}
	if expr.Fold(expr.Pullback(e, func(n int) int { return n }), alg) != 1 {
		t.Fatal("shape lost")
	}
	if expr.Fold(expr.Atom(e.Predicate()), alg) != 2 {
		t.Fatal("opaque atom")
	}
	if expr.Fold(expr.All(expr.Any(leaf)), alg) != 2 || expr.Fold(expr.All[int](), alg) != 1 || expr.Fold(expr.Any[int](), alg) != 0 {
		t.Fatal("list normalization")
	}

	// The evaluator can skip the atom, but a structural visitor must see it.
	operands := []expr.Req[int]{expr.True[int](), leaf}
	hidden := expr.Any(operands...)
	order = order[:0]
	if expr.Fold(hidden, alg) != 3 || !slices.Equal(order, []string{"atom", "any"}) {
		t.Fatal("lost unreachable operand", order)
	}
	constant := hidden.Predicate()
	clear(operands) // Retire the tree.
	if !constant(0) {
		t.Fatal("constant predicate depends on operand storage")
	}
}

func TestUnset(t *testing.T) {
	var zero expr.Req[int]
	yes, no := expr.True[int](), expr.False[int]()
	if !zero.IsZero() || yes.IsZero() || no.IsZero() {
		t.Fatal("unset state")
	}
	for name, call := range map[string]func(){
		"atom":      func() { expr.Atom[int](nil) },
		"not":       func() { expr.Not(zero) },
		"all":       func() { expr.All(no, zero) },
		"any":       func() { expr.Any(yes, zero) },
		"eval":      func() { zero.Eval(1) },
		"predicate": func() { zero.Predicate() },
		"compile":   func() { expr.Compile(zero) },
		"fallback":  func() { expr.OrDefault(yes, zero) },
		"project":   func() { expr.Pullback[int](yes, nil) },
		"unset":     func() { expr.Pullback(zero, func(n int) int { return n }) },
		"fold":      func() { expr.Fold(yes, expr.Algebra[int, int]{}) },
	} {
		t.Run(name, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Fatal("expected panic")
				}
			}()
			call()
		})
	}
}

func ExampleFold() {
	positive := expr.Atom(func(n int) bool { return n > 0 })
	small := expr.Atom(func(n int) bool { return n < 10 })
	r := expr.All(positive, small)
	sum := func(ns []int) int {
		total := 0
		for _, n := range ns {
			total += n
		}
		return total
	}
	leaves := expr.Fold(r, expr.Algebra[int, int]{
		Atom: func(cove.Req[int]) int { return 1 },
		Not:  func(n int) int { return n },
		All:  sum, Any: sum,
	})
	fmt.Println(leaves, r.Eval(4))
	// Output: 2 true
}
