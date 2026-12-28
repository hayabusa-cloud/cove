// ©Hayabusa Cloud Co., Ltd. 2026. All rights reserved.
// Use of this source code is governed by a MIT-style
// license that can be found in the LICENSE file.

package world

import (
	"code.hybscloud.com/cove"
	"code.hybscloud.com/kont"
)

// Frontier carries a computation at a point under one fixed preorder.
// A constructed frontier with a nil suspension denotes completion. The
// zero frontier is invalid. All copies share a single continuation claim.
type Frontier[C cove.World, A cove.Focus] struct {
	order      Preorder[C]
	at         Point[C]
	suspension *kont.Suspension[A]
}

// Observe binds order to an existing suspension. Keep the corresponding
// result if s is nil. Use [Start] or [StartExpr] to step a new computation.
func Observe[C cove.World, A cove.Focus](order Preorder[C], at Point[C], s *kont.Suspension[A]) Frontier[C, A] {
	return Frontier[C, A]{order.checked(), at, s}
}

// Start steps m to its first operation or return without spending credit.
// It panics before stepping if order is nil. Keep the result on immediate
// completion, even at index zero.
func Start[C cove.World, A cove.Focus](order Preorder[C], at Point[C], m kont.Cont[kont.Resumed, A]) (A, Frontier[C, A]) {
	f := Observe[C, A](order, at, nil)
	result, s := kont.Step(m)
	f.suspension = s
	return result, f
}

// StartExpr is [Start] for a kont expression.
func StartExpr[C cove.World, A cove.Focus](order Preorder[C], at Point[C], m kont.Expr[A]) (A, Frontier[C, A]) {
	f := Observe[C, A](order, at, nil)
	result, s := kont.StepExpr(m)
	f.suspension = s
	return result, f
}

// Point returns the current world and remaining credit.
func (f Frontier[C, A]) Point() Point[C] {
	f.order.checked()
	return f.at
}

// Ask returns [Frontier.Point] for use with [code.hybscloud.com/cove/step.Match].
// Observing an operation neither checks nor spends credit.
func (f Frontier[C, A]) Ask() Point[C] { return f.Point() }

// Completed reports whether the trace has returned, independently of the
// result value. It cannot detect a claim consumed through another copy.
func (f Frontier[C, A]) Completed() bool {
	f.order.checked()
	return f.suspension == nil
}

func (f Frontier[C, A]) pending() *kont.Suspension[A] {
	if f.Completed() {
		panic("world: completed frontier")
	}
	return f.suspension
}

// Op observes the pending operation. Check credit before dispatching it.
func (f Frontier[C, A]) Op() kont.Operation { return f.pending().Op() }

// Weaken returns a copy at equal or smaller credit. Continue with that
// copy alone. An increase returns the zero frontier and false, leaving
// the original frontier with the caller.
func (f Frontier[C, A]) Weaken(to kont.StepIndex) (Frontier[C, A], bool) {
	f.order.checked()
	if !f.at.Index.Allows(to) {
		return Frontier[C, A]{}, false
	}
	f.at.Index = to
	return f, true
}

// CanResumeTo reports whether the frontier is pending, has credit and
// admits after under its bound order. It spends no credit and cannot detect
// a consumed alias. [Frontier.ResumeTo] checks the transition again.
func (f Frontier[C, A]) CanResumeTo(after C) bool {
	return !f.Completed() && !f.at.Index.IsZero() && f.order.Extends(f.at.World, after)
}

// ResumeTo checks that the frontier is pending, has credit and admits
// after under the bound order. A failed check panics before the claim.
// Success spends one credit even on completion. Keep only the successor.
func (f Frontier[C, A]) ResumeTo(reply kont.Resumed, after C) (A, Frontier[C, A]) {
	s := f.pending()
	index := f.at.Index.MustPrev()
	if !f.order.Extends(f.at.World, after) {
		panic("world: invalid successor")
	}
	result, next := s.Resume(reply)
	f.at = Point[C]{after, index}
	f.suspension = next
	return result, f
}

// Discard consumes a pending continuation without spending credit.
// The caller still owns any outstanding external work.
func (f Frontier[C, A]) Discard() { f.pending().Discard() }
