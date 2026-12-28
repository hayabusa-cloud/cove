// ©Hayabusa Cloud Co., Ltd. 2026. All rights reserved.
// Use of this source code is governed by a MIT-style
// license that can be found in the LICENSE file.

package step_test

import (
	"testing"

	"code.hybscloud.com/cove"
	"code.hybscloud.com/cove/step"
	"code.hybscloud.com/kont"
)

type ping struct{ kont.Phantom[int] }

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

func TestRefusalAndResume(t *testing.T) {
	calls := 0
	p := kont.ExprBind(kont.ExprPerform(ping{}), func(n int) kont.Expr[int] {
		calls++
		return kont.ExprMap(kont.ExprPerform(ping{}), func(m int) int { return n + m })
	})
	_, v := step.StartExpr("session", p)
	ready := func(n int) bool { return n > 0 }
	result, retry, ok := step.ResumeIf(0, v, ready, 20)
	if ok || result != 0 || retry != v || calls != 0 {
		t.Fatal("refusal changed the pending step")
	}
	expectPanic(t, func() { retry.ResumeWith(20, nil) })
	expectPanic(t, func() { step.ResumeIf(0, retry, nil, 20) })
	result, next, ok := step.ResumeIf(1, retry, ready, 20)
	if !ok || result != 0 || next.Completed() || next.Ctx != "session" || calls != 1 {
		t.Fatal("missing second operation")
	}
	if retry.Suspension.TryDiscard() {
		t.Fatal("claim remained live")
	}
	result, done, ok := step.ResumeIf(1, next, ready, 22)
	if !ok || result != 42 || !done.Completed() || done.Ctx != "session" {
		t.Fatal("expected completion")
	}
}

func TestResumeIfBareSuspension(t *testing.T) {
	type read struct{ kont.Phantom[any] }
	_, pending := kont.Step(kont.Perform(read{}))
	result, next, resumed := step.ResumeIf("ctx", pending, cove.True[string](), kont.Resumed(nil))
	if !resumed || result != nil || next != nil || pending.TryDiscard() {
		t.Fatal("expected a nil reply and a consumed suspension")
	}
}

func TestResumeIfRefusalAllocations(t *testing.T) {
	_, v := step.Start("session", kont.Perform(ping{}))
	defer v.Discard()
	ready := func(budget int) bool { return budget > 0 }
	// Vary the reply outside the range of small integers cached by Go.
	reply := 1000
	allocs := testing.AllocsPerRun(1000, func() {
		reply++
		_, retry, resumed := step.ResumeIf(0, v, ready, reply)
		if resumed || retry != v {
			t.Fatal("refusal lost the suspension")
		}
	})
	if allocs != 0 {
		t.Fatalf("refused reply allocated %v times per call", allocs)
	}
}

func TestPendingOwnership(t *testing.T) {
	ran := false
	_, s := kont.StepExpr(kont.ExprMap(kont.ExprPerform(ping{}), func(n int) int { ran = true; return n }))
	v := step.Observe(0, s)
	calls := 0
	check := func(n int) bool { calls++; return n > 0 }
	if v.PendingIf(check) || !v.WithContext(1).PendingIf(check) || calls != 2 || v.Ctx != 0 {
		t.Fatal("check changed the view")
	}
	if _, ok := v.Op().(ping); !ok {
		t.Fatal("lost operation")
	}
	mapped := step.MapContext(v, func(n int) bool { return n == 0 })
	if !mapped.Ctx || mapped.Extract() != s || v.Extract() != s {
		t.Fatal("lost pending handle")
	}
	mapped.Discard()
	if ran || s.TryDiscard() {
		t.Fatal("discard did not consume just the pending claim")
	}
}

func TestCompleted(t *testing.T) {
	var zero step.View[int, int]
	calls := 0
	check := func(int) bool { calls++; return true }
	result, v := step.Start(7, kont.Pure(42))
	if !zero.Completed() || result != 42 || !v.Completed() || v.Extract() != nil || v.Ctx != 7 || v.PendingIf(check) || calls != 0 {
		t.Fatal("completed view")
	}
	expectPanic(t, func() { v.PendingIf(nil) })
	expectPanic(t, func() { v.Op() })
	expectPanic(t, func() { v.Resume(1) })
	expectPanic(t, func() { v.Discard() })
}
