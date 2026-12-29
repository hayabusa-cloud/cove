// ©Hayabusa Cloud Co., Ltd. 2026. All rights reserved.
// Use of this source code is governed by a MIT-style
// license that can be found in the LICENSE file.

// Package step pairs a pending kont operation with caller-supplied context.
// Use [Match] to inspect an operation and [Answer] for a local handler.
// For a reply already available, use [ResumeIf] or [ResumeWhen]. Protect
// each check through the action it authorizes.
package step

import (
	"code.hybscloud.com/cove"
	"code.hybscloud.com/kont"
)

// Resumable requires Resume to return a successor of the same type S.
// A is the computation's result type. Supply the reply expected at the
// suspension site. See [Answer] for operations with an erased reply type.
type Resumable[S Resumable[S, A], A cove.Focus] interface {
	Resume(kont.Resumed) (A, S)
}

// View pairs a context C with a suspended computation that returns A.
// Op and Resume satisfy [code.hybscloud.com/takt.SuspensionLike].
// All copies share one right to resume or discard. After resumption
// keep only the returned successor.
type View[C cove.Ambient, A cove.Focus] struct {
	Ctx        C
	Suspension *kont.Suspension[A]
}

// Observe pairs ctx with s. A nil s denotes completion.
func Observe[C cove.Ambient, A cove.Focus](ctx C, s *kont.Suspension[A]) View[C, A] {
	return View[C, A]{Ctx: ctx, Suspension: s}
}

// Start steps m to its first operation or return. Keep the result if complete.
func Start[C cove.Ambient, A cove.Focus](ctx C, m kont.Cont[kont.Resumed, A]) (A, View[C, A]) {
	a, s := kont.Step(m)
	return a, Observe(ctx, s)
}

// StartExpr is [Start] for a kont expression.
func StartExpr[C cove.Ambient, A cove.Focus](ctx C, m kont.Expr[A]) (A, View[C, A]) {
	a, s := kont.StepExpr(m)
	return a, Observe(ctx, s)
}

// MapContext projects the context, sharing the suspension.
func MapContext[C, D cove.Ambient, A cove.Focus](v View[C, A], project func(C) D) View[D, A] {
	return Observe(project(v.Ctx), v.Suspension)
}

// WithContext returns a copy carrying ctx and the same suspension.
func (v View[C, A]) WithContext(ctx C) View[C, A] {
	v.Ctx = ctx
	return v
}

// Ask returns the context carried by the view.
func (v View[C, A]) Ask() C { return v.Ctx }

// Extract returns the shared suspension, or nil on completion.
// Resuming or discarding it consumes the view's single claim.
func (v View[C, A]) Extract() *kont.Suspension[A] { return v.Suspension }

// Completed reports whether the suspension is nil, including on a zero view.
// A completed result may be zero or nil. A consumed alias can still have
// a non-nil pointer.
func (v View[C, A]) Completed() bool { return v.Suspension == nil }

// PendingIf applies r once to the current context when an operation is
// pending. It returns false on completion. A nil r always panics.
func (v View[C, A]) PendingIf(r cove.Req[C]) bool {
	if r == nil {
		panic("step: nil requirement")
	}
	return !v.Completed() && r(v.Ctx)
}

func (v View[C, A]) pending() *kont.Suspension[A] {
	if v.Completed() {
		panic("step: completed view")
	}
	return v.Suspension
}

// Op returns the pending operation without consuming it.
func (v View[C, A]) Op() kont.Operation { return v.pending().Op() }

// Resume consumes the pending operation and preserves its context.
func (v View[C, A]) Resume(reply kont.Resumed) (A, View[C, A]) {
	result, next := v.pending().Resume(reply)
	v.Suspension = next
	return result, v
}

// ResumeWith resumes, then maps the successor's context once, including
// on completion. Supply a total function. A nil mapper panics before resume.
func (v View[C, A]) ResumeWith(reply kont.Resumed, evolve func(C) C) (A, View[C, A]) {
	if evolve == nil {
		panic("step: nil context mapper")
	}
	result, next := v.Resume(reply)
	next.Ctx = evolve(next.Ctx)
	return result, next
}

// Discard consumes a pending continuation without resuming it. External
// requests and borrowed storage still follow their own release contracts.
func (v View[C, A]) Discard() { v.pending().Discard() }

// ResumeIf delivers an available reply to a pending s if req(ctx) holds.
// On refusal it returns zero, s unchanged and false. Keep s and the reply.
// On success it returns the result, the successor and true. Check the
// successor for completion. Both *kont.Suspension and [View] support
// this operation. The check uses ctx without replacing a view's context.
//
// Supply a reply matching the pending operation. Go evaluates reply before
// the check. Conversion to [kont.Resumed] occurs only on delivery.
// Use kont.Resumed(nil) for a nil interface reply.
func ResumeIf[C cove.Ambient, A cove.Focus, S Resumable[S, A], R kont.Resumed](
	ctx C, s S, req cove.Req[C], reply R,
) (A, S, bool) {
	if !req(ctx) {
		var zero A
		return zero, s, false
	}
	result, next := s.Resume(reply)
	return result, next, true
}

// ResumeWhen calls admit on the fresh context ctx and the available reply.
// Only [cove.Permit] delivers the reply. [cove.Hold] and [cove.Reject]
// return zero and the original s without consuming it. Unknown decisions
// count as Hold. The owner retains responsibility for the reply and the
// pending claim, including on Reject.
//
// As with [ResumeIf], reply must match the operation and is converted to
// [kont.Resumed] only on delivery. The check leaves carried context intact.
func ResumeWhen[C cove.Ambient, A cove.Focus, S Resumable[S, A], R kont.Resumed](
	ctx C, s S, admit cove.Cmd[C, R, cove.Decision], reply R,
) (A, S, cove.Decision) {
	d := admit(cove.Observe(ctx, reply)).And(cove.Permit)
	if d != cove.Permit {
		var zero A
		return zero, s, d
	}
	result, next := s.Resume(reply)
	return result, next, cove.Permit
}
