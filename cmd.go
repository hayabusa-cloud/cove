// ©Hayabusa Cloud Co., Ltd. 2026. All rights reserved.
// Use of this source code is governed by a MIT-style
// license that can be found in the LICENSE file.

package cove

// Cmd computes a new value from a focus and its context.
// Cmd[C, A, bool] and Req[View[C, A]] are identical types.
type Cmd[C Ambient, A, B Focus] = func(View[C, A]) B

// Run applies cmd to v once. A nil command panics.
// Use Run as the join in [Combine] when its operands produce a view and a command.
func Run[C Ambient, A, B Focus](v View[C, A], cmd Cmd[C, A, B]) B {
	if cmd == nil {
		panic("cove: nil command")
	}
	return cmd(v)
}

// ExtractCmd returns the focus. It is the identity for [Compose], which
// can infer both type arguments in Compose(g, ExtractCmd) or Compose(ExtractCmd, f).
func ExtractCmd[C Ambient, A Focus](v View[C, A]) A { return v.Extract() }

// LiftCmd applies f to the focus alone.
func LiftCmd[C Ambient, A, B Focus](f func(A) B) Cmd[C, A, B] {
	if f == nil {
		panic("cove: nil function")
	}
	return func(v View[C, A]) B { return f(v.Value) }
}

// Compose runs f once, then runs g on its result with the same context.
// The identity command is [ExtractCmd].
func Compose[C Ambient, A, B, D Focus](g Cmd[C, B, D], f Cmd[C, A, B]) Cmd[C, A, D] {
	if g == nil || f == nil {
		panic("cove: nil command")
	}
	return func(v View[C, A]) D { return g(Extend(v, f)) }
}

// PullbackCmd adapts f to a new context, preserving the focus.
func PullbackCmd[C, D Ambient, A, B Focus](f Cmd[D, A, B], project func(C) D) Cmd[C, A, B] {
	if f == nil || project == nil {
		panic("cove: missing command or projection")
	}
	return func(v View[C, A]) B { return f(MapContext(v, project)) }
}

// Combine runs left then right once each on the same view, then joins the
// results. Use [All] or [Any] for short-circuit evaluation.
func Combine[C Ambient, A, B, D, R Focus](left Cmd[C, A, B], right Cmd[C, A, D], join func(B, D) R) Cmd[C, A, R] {
	if left == nil || right == nil || join == nil {
		panic("cove: missing command or join")
	}
	return func(v View[C, A]) R { return join(left(v), right(v)) }
}

// Choose tests when once and runs only the selected command on the same
// view. All three functions are required, even for a constant condition.
func Choose[C Ambient, A, B Focus](when Req[View[C, A]], yes, no Cmd[C, A, B]) Cmd[C, A, B] {
	checkReq(when)
	if yes == nil || no == nil {
		panic("cove: nil command")
	}
	return func(v View[C, A]) B {
		if when(v) {
			return yes(v)
		}
		return no(v)
	}
}

// ApplyIf tests allow on v and runs f on the same view only on success.
// It returns the zero value of B and false on refusal. Both functions are required.
func ApplyIf[C Ambient, A, B Focus](v View[C, A], allow Req[View[C, A]], f Cmd[C, A, B]) (B, bool) {
	if f == nil {
		panic("cove: nil command")
	}
	if !allow(v) {
		var zero B
		return zero, false
	}
	return f(v), true
}

// ApplyWhen runs f on v only when admit(v) returns [Permit]. Otherwise it
// returns the zero value of B and the decision. Unknown decisions count
// as [Hold]. Both functions are required.
func ApplyWhen[C Ambient, A, B Focus](v View[C, A], admit Cmd[C, A, Decision], f Cmd[C, A, B]) (B, Decision) {
	if f == nil {
		panic("cove: nil command")
	}
	d := admit(v).normalized()
	if d != Permit {
		var zero B
		return zero, d
	}
	return f(v), Permit
}
