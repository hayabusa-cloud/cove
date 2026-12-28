// ©Hayabusa Cloud Co., Ltd. 2026. All rights reserved.
// Use of this source code is governed by a MIT-style
// license that can be found in the LICENSE file.

package cove_test

import (
	"reflect"
	"testing"

	"code.hybscloud.com/cove"
)

// Callers can use the role names in method signatures as well as constraints.
func TestRoleTypeIdentity(t *testing.T) {
	for name, role := range map[string]reflect.Type{
		"Ambient": reflect.TypeFor[cove.Ambient](),
		"Focus":   reflect.TypeFor[cove.Focus](),
		"World":   reflect.TypeFor[cove.World](),
	} {
		if role.Name() != name || role.Kind() != reflect.Interface || role.NumMethod() != 0 {
			t.Errorf("got %v, want cove.%s defined as an empty interface", role, name)
		}
	}
}

func TestViewDuplicateExtractIdentity(t *testing.T) {
	v := cove.Observe(3, 7)
	if got := cove.Duplicate(v).Extract(); got != v {
		t.Fatalf("duplicate/extract identity: got %#v want %#v", got, v)
	}
}

func TestDuplicateViewAsk(t *testing.T) {
	v := cove.Observe(3, 7)
	dv := cove.Duplicate(v)
	if got := dv.Ask(); got != 3 {
		t.Fatalf("duplicate view ask: got %v want 3", got)
	}
}

func TestViewExtendExtractIdentity(t *testing.T) {
	v := cove.Observe(3, 7)
	got := cove.Extend(v, func(w cove.View[int, int]) int {
		return w.Extract()
	})
	if got != v {
		t.Fatalf("extend/extract identity: got %#v want %#v", got, v)
	}
}

func TestViewExtendAssociativity(t *testing.T) {
	v := cove.Observe(3, 7)
	f := func(w cove.View[int, int]) int {
		return w.Extract() + w.Ask()
	}
	g := func(w cove.View[int, int]) int {
		return w.Extract() * w.Ask()
	}

	left := cove.Extend(cove.Extend(v, f), g)
	right := cove.Extend(v, func(w cove.View[int, int]) int {
		return g(cove.Extend(w, f))
	})
	if left != right {
		t.Fatalf("extend associativity: got %#v want %#v", left, right)
	}
}

func TestViewDuplicateExtendCoherence(t *testing.T) {
	v := cove.Observe(3, 7)
	f := func(w cove.View[int, int]) int {
		return w.Extract() + w.Ask()
	}

	left := cove.Duplicate(cove.Extend(v, f))
	right := cove.Extend(v, func(w cove.View[int, int]) cove.View[int, int] {
		return cove.Extend(w, f)
	})
	if left != right {
		t.Fatalf("duplicate/extend coherence: got %#v want %#v", left, right)
	}
}

func TestCmdComposeUsesContextualExtension(t *testing.T) {
	v := cove.Observe(3, 7)
	f := cove.Cmd[int, int, int](func(w cove.View[int, int]) int {
		return w.Extract() + w.Ask()
	})
	g := cove.Cmd[int, int, int](func(w cove.View[int, int]) int {
		return w.Extract() * 2
	})

	if got, want := cove.Run(v, cove.Compose(g, f)), g(cove.Extend(v, f)); got != want {
		t.Fatalf("compose: got %v want %v", got, want)
	}
}

func TestEvaluatorsAsJoins(t *testing.T) {
	type packet = cove.View[int, string]
	type input = cove.View[packet, cove.Cmd[int, string, bool]]
	// A Boolean command is also a requirement on the packet view.
	run := cove.Combine(input.Ask, input.Extract, cove.Run)
	need := cove.Combine(input.Ask, input.Extract, cove.Need)
	calls := 0
	fits := func(v packet) bool {
		calls++
		return len(v.Value) <= v.Ctx
	}
	for _, evaluate := range []cove.Req[input]{run, need} {
		calls = 0
		if evaluate(cove.Observe(cove.Observe(3, "ping"), fits)) || calls != 1 {
			t.Fatal("expected one failed check")
		}
		if !evaluate(cove.Observe(cove.Observe(4, "ping"), fits)) || calls != 2 {
			t.Fatal("expected one successful check")
		}
	}
}

func TestCmdComposeAssociativity(t *testing.T) {
	v := cove.Observe(3, 7)
	f := cove.Cmd[int, int, int](func(w cove.View[int, int]) int {
		return w.Extract() + w.Ask()
	})
	g := cove.Cmd[int, int, int](func(w cove.View[int, int]) int {
		return w.Extract() * w.Ask()
	})
	h := cove.Cmd[int, int, int](func(w cove.View[int, int]) int {
		return w.Extract() - w.Ask()
	})

	left := cove.Compose(h, cove.Compose(g, f))(v)
	right := cove.Compose(cove.Compose(h, g), f)(v)
	if left != right {
		t.Fatalf("compose associativity: got %v want %v", left, right)
	}
}

func TestCmdIdentityAndLift(t *testing.T) {
	v := cove.Observe(5, "ping")
	size := cove.LiftCmd[int](func(s string) int { return len(s) })

	if got := cove.ExtractCmd(v); got != v.Extract() {
		t.Fatalf("identity command: got %v want %v", got, v.Extract())
	}
	if got := size(v); got != 4 {
		t.Fatalf("lifted command: got %v want 4", got)
	}
	// The two positions infer different focus types for ExtractCmd.
	if got := cove.Compose(size, cove.ExtractCmd)(v); got != size(v) {
		t.Fatalf("right identity failed: got %v want %v", got, size(v))
	}
	if got := cove.Compose(cove.ExtractCmd, size)(v); got != size(v) {
		t.Fatalf("left identity failed: got %v want %v", got, size(v))
	}
}

func TestMapReplaceWithContext(t *testing.T) {
	v := cove.Observe(1, 2)
	if got := cove.Map(v, func(x int) int { return x * 4 }); got != (cove.View[int, int]{Ctx: 1, Value: 8}) {
		t.Fatalf("map: got %#v", got)
	}
	if got := cove.MapContext(v, func(ctx int) string { return "ctx" }); got != (cove.View[string, int]{Ctx: "ctx", Value: 2}) {
		t.Fatalf("map context: got %#v", got)
	}
	if got := cove.Replace(v, 9); got != (cove.View[int, int]{Ctx: 1, Value: 9}) {
		t.Fatalf("replace: got %#v", got)
	}
	if got := cove.WithContext(v, 5); got != (cove.View[int, int]{Ctx: 5, Value: 2}) {
		t.Fatalf("with context: got %#v", got)
	}
}

func TestCommandTransport(t *testing.T) {
	type credit struct{ budget int }
	type owner struct{ free credit }
	f := func(v cove.View[int, string]) int { return len(v.Value) + v.Ctx }
	g := func(v cove.View[int, int]) int { return v.Value * v.Ctx }
	project := func(c credit) int { return c.budget }
	inner := func(o owner) credit { return o.free }
	v := cove.Observe(credit{4}, "ab")
	id := func(i int) int { return i }
	if cove.PullbackCmd(f, id)(cove.MapContext(v, project)) != 6 {
		t.Fatal("identity projection")
	}
	a := cove.PullbackCmd(cove.PullbackCmd(f, project), inner)
	b := cove.PullbackCmd(f, func(o owner) int { return project(inner(o)) })
	outer := cove.Observe(owner{v.Ctx}, v.Value)
	if a(outer) != b(outer) {
		t.Fatal("nested projection")
	}
	if cove.Compose(cove.PullbackCmd(g, project), cove.PullbackCmd(f, project))(v) != cove.PullbackCmd(cove.Compose(g, f), project)(v) {
		t.Fatal("transport of composition")
	}
	length := func(s string) int { return len(s) }
	if cove.PullbackCmd(cove.LiftCmd[int](length), project)(v) != cove.LiftCmd[credit](length)(v) {
		t.Fatal("transport of lifted command")
	}
}

func TestCommandSharesFocus(t *testing.T) {
	type amount = cove.View[int, int]
	var positive cove.Req[amount] = func(v amount) bool { return v.Value > 0 }
	var fits cove.Cmd[int, int, bool] = func(v amount) bool { return v.Value <= v.Ctx }
	cmds := []cove.Cmd[int, int, bool]{positive, fits}
	calls := 0
	remaining := func(v cove.View[int, [2]int]) int { calls++; return v.Value[0] - v.Value[1] }
	canSend := cove.Compose(cove.All(cmds...), remaining)
	mapped := 0
	start := func(v cove.View[int, [2]int]) int { mapped++; return v.Value[1] }
	for _, tc := range []struct {
		credit, offset int
		ok             bool
	}{{3, 2, false}, {4, 2, true}, {6, 0, true}, {6, 6, false}} {
		got, ok := cove.ApplyIf(cove.Observe(tc.credit, [2]int{6, tc.offset}), canSend, start)
		if ok != tc.ok || ok && got != tc.offset || !ok && got != 0 {
			t.Fatalf("apply %v gave %d, %t", tc, got, ok)
		}
	}
	if calls != 4 || mapped != 2 {
		t.Fatalf("remaining %d, mapped %d", calls, mapped)
	}
	var order string
	combined := cove.Combine(func(v amount) int { order += "L"; return v.Value }, func(v amount) bool { order += "R"; return fits(v) }, func(x int, ok bool) int {
		order += "J"
		if ok {
			return x
		}
		return -1
	})
	if combined(amount{Ctx: 2, Value: 2}) != 2 || order != "LRJ" {
		t.Fatal(order)
	}
}
