// ©Hayabusa Cloud Co., Ltd. 2026. All rights reserved.
// Use of this source code is governed by a MIT-style
// license that can be found in the LICENSE file.

package step

import (
	"code.hybscloud.com/cove"
	"code.hybscloud.com/kont"
)

// Observer exposes a carried context and an operation while pending.
// Only call Op when Completed returns false. A [code.hybscloud.com/cove/world.Frontier]
// exposes its whole point to [Match] and requires ResumeTo to advance.
type Observer[C cove.Ambient] interface {
	Ask() C
	Completed() bool
	Op() kont.Operation
}

// Match observes the pending operation as O with its carried context.
// It returns a zero view and false on completion or a failed type assertion.
// Use a concrete operation type. Match leaves the continuation with its owner.
func Match[O kont.Op[O, R], S Observer[C], C cove.Ambient, R kont.Resumed](v S) (cove.View[C, O], bool) {
	if !v.Completed() {
		if op, ok := v.Op().(O); ok {
			return cove.Observe(v.Ask(), op), true
		}
	}
	return cove.View[C, O]{}, false
}

// Answer computes and delivers one immediate reply when [Match] succeeds.
// On completion or an operation type mismatch, Answer returns zero, v
// unchanged and false without calling reply. On success it returns the
// result, successor and true. Check the successor for completion.
//
// O.OpResult declares the reply type R. For [kont.Throw], R is [kont.Resumed].
// Return a value of the type expected at the throw site, which can differ
// from the final result type A. A wrong reply can panic after Resume claims
// the suspension.
//
// Supply a pure, non-nil reply and hold exclusive ownership through resumption.
// The callback runs before the claim. Use [ResumeWhen] for an existing reply.
func Answer[O kont.Op[O, R], S interface {
	Observer[C]
	Resumable[S, A]
}, C cove.Ambient, A cove.Focus, R kont.Resumed](v S, reply cove.Cmd[C, O, R]) (A, S, bool) {
	if reply == nil {
		panic("step: nil reply command")
	}
	op, ok := Match[O](v)
	if !ok {
		var zero A
		return zero, v, false
	}
	result, next := v.Resume(reply(op))
	return result, next, true
}
