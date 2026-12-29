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

type item struct {
	kont.Phantom[string]
	key int
}

type tracked struct {
	step.View[int, string]
	replies int
}

func (s tracked) WithContext(ctx int) tracked {
	s.View = s.View.WithContext(ctx)
	return s
}

type budget int

func (b budget) Step(delta int) budget { return b + budget(delta) }
func (b budget) Observe() int          { return int(b) }

func (s tracked) Resume(reply kont.Resumed) (string, tracked) {
	result, next := s.View.Resume(reply)
	s.View = next
	s.replies++
	return result, s
}

func TestAnswer(t *testing.T) {
	program := kont.ExprBind(kont.ExprPerform(ping{}), func(key int) kont.Expr[string] {
		return kont.ExprPerform(item{key: key})
	})
	_, v := step.StartExpr(10, program)
	s := tracked{View: v}
	label := func(q cove.View[int, item]) string {
		if q.Value.key != 11 || q.Ctx != 15 {
			t.Fatal(q)
		}
		return "found"
	}
	value, retry, ok := step.Answer(s, label)
	if ok || retry != s || value != "" {
		t.Fatal("mismatch consumed an operation")
	}
	expectPanic(t, func() { step.Answer(s, cove.Cmd[int, ping, int](nil)) })
	expectPanic(t, func() { step.Answer(s, func(cove.View[int, ping]) int { panic("before claim") }) })
	value, next, ok := step.Answer(retry, func(q cove.View[int, ping]) int { return q.Ctx + 1 })
	if !ok || next.Completed() || next.replies != 1 || value != "" {
		t.Fatal("lost intermediate wrapper")
	}
	q, ok := step.Match[item](next)
	if !ok || q.Ctx != 10 || q.Value.key != 11 {
		t.Fatal(q)
	}
	left, refreshed := cove.RefreshAfter(budget(next.Ask()), 5, next)
	if left != 15 || refreshed.replies != 1 || refreshed.Suspension != next.Suspension {
		t.Fatal("refresh lost wrapper")
	}
	value, done, ok := step.Answer(refreshed, label)
	if !ok || !done.Completed() || done.replies != 2 || value != "found" {
		t.Fatal("lost final result or metadata")
	}
	if _, same, ok := step.Answer(done, label); ok || same != done {
		t.Fatal("answered a completed view")
	}
	if q, ok := step.Match[item](done); ok || q != (cove.View[int, item]{}) {
		t.Fatal("completed match")
	}
	expectPanic(t, func() { next.Resume("duplicate") })
}

func TestAnswerThrow(t *testing.T) {
	// Both computations expose the same Throw and return int.
	// Their respective throw sites expect an int and a string.
	_, count := step.Start("fallback", kont.ThrowError[string, int]("missing"))
	missing := kont.ExprThrowError[string, string]("missing")
	_, text := step.StartExpr("fallback", kont.ExprMap(missing, func(s string) int { return len(s) }))

	n, done, ok := step.Answer(count, func(cove.View[string, kont.Throw[string]]) kont.Resumed {
		return 42
	})
	if !ok || !done.Completed() || n != 42 {
		t.Fatal("lost integer reply")
	}
	n, done, ok = step.Answer(text, func(q cove.View[string, kont.Throw[string]]) kont.Resumed {
		return q.Ctx
	})
	if !ok || !done.Completed() || n != len("fallback") {
		t.Fatal("lost string reply")
	}
}

func TestAnswerWrongThrowReplyConsumesClaim(t *testing.T) {
	_, pending := step.Start("fallback", kont.ThrowError[string, int]("missing"))
	expectPanic(t, func() {
		step.Answer(pending, func(q cove.View[string, kont.Throw[string]]) kont.Resumed {
			return q.Ctx // The operation matches, but this throw expects an int.
		})
	})
	if pending.Extract().TryDiscard() {
		t.Fatal("wrong reply left the suspension available for retry")
	}
}

func TestResumeWhen(t *testing.T) {
	_, v := step.Start(7, kont.Perform(item{key: 1}))
	s := tracked{View: v}
	calls := 0
	admit := func(v cove.View[cove.Decision, string]) cove.Decision {
		calls++
		if v.Value != "ready" {
			t.Fatal("wrong reply")
		}
		return v.Ctx
	}
	expectPanic(t, func() { step.ResumeWhen(cove.Permit, s, nil, "ready") })
	for _, d := range []cove.Decision{255, cove.Hold} {
		value, retry, got := step.ResumeWhen(d, s, admit, "ready")
		if value != "" || got != cove.Hold || retry != s {
			t.Fatal("hold consumed a claim")
		}
	}
	value, done, got := step.ResumeWhen(cove.Permit, s, admit, "ready")
	if value != "ready" || got != cove.Permit || !done.Completed() || done.Ask() != 7 || done.replies != 1 || calls != 3 {
		t.Fatal("admission or delivery changed the context")
	}
	_, raw := kont.Step(kont.Perform(item{}))
	_, refused, got := step.ResumeWhen(cove.Reject, raw, admit, "ready")
	if got != cove.Reject || refused != raw || !refused.TryDiscard() {
		t.Fatal("rejection lost the owner's claim")
	}
}

func TestResumeWhenRefusalAllocations(t *testing.T) {
	_, pending := step.StartExpr("request", kont.ExprPerform(ping{}))
	defer pending.Discard()
	check := func(v cove.View[int, int]) cove.Decision {
		if v.Ctx < v.Value {
			return cove.Hold
		}
		return cove.Permit
	}
	reply := 1000
	if n := testing.AllocsPerRun(1000, func() {
		reply++
		_, original, d := step.ResumeWhen(0, pending, check, reply)
		if original != pending || d != cove.Hold {
			t.Fatal("lost pending operation")
		}
	}); n != 0 {
		t.Fatalf("refused reply allocated %v times", n)
	}
}
