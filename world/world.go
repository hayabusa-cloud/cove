// ©Hayabusa Cloud Co., Ltd. 2026. All rights reserved.
// Use of this source code is governed by a MIT-style
// license that can be found in the LICENSE file.

// Package world checks how requirements and values persist as context
// changes. Its local checks do not establish global laws. [Frontier] binds
// one preorder to a sequence of resumptions with finite logical credit.
package world

import (
	"code.hybscloud.com/cove"
	"code.hybscloud.com/kont"
)

// Preorder reports whether after extends before.
// Callers supply a stable, reflexive and transitive relation.
type Preorder[C cove.World] func(before, after C) bool

// Transition pairs two worlds in order. Use [Preorder.Extends] to check
// the proposed edge or [Forcing.HoldsAcross] to check both endpoints too.
type Transition[C cove.World] struct {
	Before C
	After  C
}

func (p Preorder[C]) checked() Preorder[C] {
	if p == nil {
		panic("world: nil preorder")
	}
	return p
}

// Discrete relates equal worlds. Equality must be defined and reflexive
// on the domain in use. For example, exclude floating-point NaNs.
func Discrete[C comparable]() Preorder[C] { return func(a, b C) bool { return a == b } }

// Total relates every pair of worlds.
func Total[C cove.World]() Preorder[C] { return func(C, C) bool { return true } }

// Extends reports whether after extends before under p.
func (p Preorder[C]) Extends(before, after C) bool { return p(before, after) }

// ReflexiveAt tests whether w extends itself.
func (p Preorder[C]) ReflexiveAt(w C) bool { return p(w, w) }

// TransitiveAt tests whether a ≤ b and b ≤ c imply a ≤ c.
func (p Preorder[C]) TransitiveAt(a, b, c C) bool { return !p(a, b) || !p(b, c) || p(a, c) }

// Forcing pairs a requirement with the order under which it should persist.
// Construct it with [Force]. Its zero value is invalid.
type Forcing[C cove.World] struct {
	order Preorder[C]
	check cove.Req[C]
}

// Force binds a non-nil order and requirement.
func Force[C cove.World](p Preorder[C], r cove.Req[C]) Forcing[C] {
	if r == nil {
		panic("world: nil requirement")
	}
	return Forcing[C]{p.checked(), r}
}

// Preorder returns the order bound by [Force].
func (f Forcing[C]) Preorder() Preorder[C] { return f.order.checked() }

// Req returns the stored requirement without evaluating it or its order.
// The zero forcing is invalid.
func (f Forcing[C]) Req() cove.Req[C] {
	f.order.checked()
	return f.check
}

// Holds evaluates the requirement at w.
func (f Forcing[C]) Holds(w C) bool { return f.check(w) }

// MonotoneAt tests whether the requirement persists along this edge.
// A missing edge or a false premise makes the implication true.
func (f Forcing[C]) MonotoneAt(before, after C) bool {
	return !f.Preorder().Extends(before, after) || !f.Holds(before) || f.Holds(after)
}

// HoldsAcross requires an admitted edge and a true requirement at both ends.
// It checks the edge, before and after in order, stopping at the first failure.
func (f Forcing[C]) HoldsAcross(before, after C) bool {
	return f.Preorder().Extends(before, after) && f.Holds(before) && f.Holds(after)
}

// Point pairs a world with logical credit. Credit counts resumptions.
type Point[C cove.World] struct {
	World C
	Index kont.StepIndex
}

// IndexedView is a view whose context is a [Point]. Ask returns both
// the world and the remaining credit.
type IndexedView[C cove.World, A cove.Focus] = cove.View[Point[C], A]

// ObserveIndexed pairs value with world w at the given logical credit.
func ObserveIndexed[C cove.World, A cove.Focus](w C, index kont.StepIndex, value A) IndexedView[C, A] {
	return cove.Observe(Point[C]{World: w, Index: index}, value)
}

// Weaken returns a copy at equal or smaller credit, or zero and false.
func (p Point[C]) Weaken(to kont.StepIndex) (Point[C], bool) {
	if !p.Index.Allows(to) {
		return Point[C]{}, false
	}
	p.Index = to
	return p, true
}

// WeakenView returns a copy with equal or smaller credit, preserving the
// world and focus. An increase returns the zero view and false.
func WeakenView[C cove.World, A cove.Focus](v IndexedView[C, A], to kont.StepIndex) (IndexedView[C, A], bool) {
	if !v.Ctx.Index.Allows(to) {
		return IndexedView[C, A]{}, false
	}
	v.Ctx.Index = to
	return v, true
}

// Relation tests a focused value at a point. Construct it with [Relate].
// Its zero value is invalid.
type Relation[C cove.World, A cove.Focus] struct {
	order Preorder[C]
	check cove.Req[IndexedView[C, A]]
}

// Relate binds a non-nil preorder and a non-nil predicate on views.
func Relate[C cove.World, A cove.Focus](p Preorder[C], r cove.Req[IndexedView[C, A]]) Relation[C, A] {
	if r == nil {
		panic("world: nil relation")
	}
	return Relation[C, A]{p.checked(), r}
}

// Later holds at credit zero and otherwise checks r one index lower.
func Later[C cove.World, A cove.Focus](r Relation[C, A]) Relation[C, A] {
	return Relate(r.Preorder(), func(v IndexedView[C, A]) bool {
		if v.Ctx.Index.IsZero() {
			return true
		}
		v.Ctx.Index--
		return r.Holds(v)
	})
}

// Preorder returns the order bound by [Relate].
func (r Relation[C, A]) Preorder() Preorder[C] { return r.order.checked() }

// Holds checks the value at the given world and index.
func (r Relation[C, A]) Holds(v IndexedView[C, A]) bool { return r.check(v) }

// MonotoneAt tests persistence under world extension at fixed credit and focus.
func (r Relation[C, A]) MonotoneAt(v IndexedView[C, A], after C) bool {
	if !r.Preorder().Extends(v.Ctx.World, after) || !r.Holds(v) {
		return true
	}
	v.Ctx.World = after
	return r.Holds(v)
}

// WeakensAt tests whether a relation that holds at v still holds at to.
// An increase returns true without testing the relation. Otherwise it
// tests v first and checks the target only if the premise holds.
// Use [WeakenView] to check the bound and obtain the new view.
func (r Relation[C, A]) WeakensAt(v IndexedView[C, A], to kont.StepIndex) bool {
	r.order.checked()
	if !v.Ctx.Index.Allows(to) || !r.check(v) {
		return true
	}
	v.Ctx.Index = to
	return r.check(v)
}

// CheckCompleted returns false for a pending frontier. Otherwise it tests
// result at the final point. Supply the actual result from the same trace
// and use the same preorder throughout.
func (r Relation[C, A]) CheckCompleted(f Frontier[C, A], result A) bool {
	r.order.checked()
	return f.Completed() && r.Holds(cove.Observe(f.at, result))
}
