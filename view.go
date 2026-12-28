// ©Hayabusa Cloud Co., Ltd. 2026. All rights reserved.
// Use of this source code is governed by a MIT-style
// license that can be found in the LICENSE file.

package cove

// View pairs an ambient context C with a focused value A.
// Copies share any storage referenced by either field.
type View[C Ambient, A Focus] struct {
	Ctx   C
	Value A
}

// Observe returns a view for ctx and value.
func Observe[C Ambient, A Focus](ctx C, value A) View[C, A] {
	return View[C, A]{Ctx: ctx, Value: value}
}

// Extract returns the focused value.
func (v View[C, A]) Extract() A { return v.Value }

// Ask returns the ambient context.
func (v View[C, A]) Ask() C { return v.Ctx }

// MapContext transforms the context from C to D and keeps the value.
func MapContext[C, D Ambient, A Focus](v View[C, A], f func(C) D) View[D, A] {
	return Observe(f(v.Ctx), v.Value)
}

// Duplicate returns the whole view as the new focused value.
func Duplicate[C Ambient, A Focus](v View[C, A]) View[C, View[C, A]] {
	return Observe(v.Ctx, v)
}

// Extend applies f to the whole view and preserves the ambient context.
// Together with [View.Extract] and [Duplicate], it defines the core view operations.
func Extend[C Ambient, A, B Focus](v View[C, A], f Cmd[C, A, B]) View[C, B] {
	return Observe(v.Ctx, f(v))
}

// Map transforms the value from A to B and keeps the context.
func Map[C Ambient, A, B Focus](v View[C, A], f func(A) B) View[C, B] {
	return Observe(v.Ctx, f(v.Value))
}

// Replace substitutes the focused value and preserves the ambient context.
func Replace[C Ambient, A, B Focus](v View[C, A], value B) View[C, B] {
	return Observe(v.Ctx, value)
}

// WithContext substitutes the ambient context and preserves the focused value.
func WithContext[C Ambient, A Focus](v View[C, A], ctx C) View[C, A] {
	return v.WithContext(ctx)
}

// WithContext returns a copy with ctx as its context.
func (v View[C, A]) WithContext(ctx C) View[C, A] {
	v.Ctx = ctx
	return v
}

// RefreshAfter steps a pure state once and refreshes v with the successor's
// observation. It preserves both concrete types. Use a copyable state such
// as a tempo residual and a view whose WithContext replaces only the context.
// For a pending view the returned copy shares the original claim. Keep only
// the returned pair. The caller correlates the event before applying it.
func RefreshAfter[S interface {
	Step(E) S
	Observe() C
}, V interface{ WithContext(C) V }, E any, C Ambient](state S, event E, v V) (S, V) {
	next := state.Step(event)
	return next, v.WithContext(next.Observe())
}
