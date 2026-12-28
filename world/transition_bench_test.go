// ©Hayabusa Cloud Co., Ltd. 2026. All rights reserved.
// Use of this source code is governed by a MIT-style
// license that can be found in the LICENSE file.

package world_test

import (
	"runtime"
	"testing"

	"code.hybscloud.com/cove"
	"code.hybscloud.com/cove/world"
	"code.hybscloud.com/kont"
)

func transitionOrdered(before, after int) bool { return before <= after }
func transitionEligible(world int) bool        { return world >= 2 }

var transitionSink bool

func BenchmarkForcingTransition(b *testing.B) {
	b.Run("Direct", func(b *testing.B) {
		b.ReportAllocs()
		for i := range b.N {
			before, after := i&3, (i>>2)&3
			transitionSink = transitionOrdered(before, after) && transitionEligible(before) && transitionEligible(after)
		}
	})
	b.Run("Cove", func(b *testing.B) {
		forcing := world.Force[int](transitionOrdered, transitionEligible)
		b.ReportAllocs()
		b.ResetTimer()
		for i := range b.N {
			transitionSink = forcing.HoldsAcross(i&3, (i>>2)&3)
		}
	})
}

// BenchmarkForcingTransitionPaths separates successful and refused checks.
func BenchmarkForcingTransitionPaths(b *testing.B) {
	for _, tc := range []struct {
		name                string
		beforeMask          int
		beforeAdd, afterAdd int
		req                 cove.Req[int]
	}{
		{"EdgeRejected", 7, 16, 0, transitionEligible},
		{"BeforeRejected", 1, 0, 8, transitionEligible},
		{"AfterRejected", 3, 2, 8, func(w int) bool { return w >= 2 && w < 8 }},
		{"Accepted", 7, 2, 16, transitionEligible},
		{"ExplicitTrue", 7, 0, 8, cove.True[int]()},
	} {
		b.Run(tc.name, func(b *testing.B) {
			forcing := world.Force[int](transitionOrdered, tc.req)
			b.ReportAllocs()
			b.ResetTimer()
			for i := range b.N {
				before := (i & tc.beforeMask) + tc.beforeAdd
				after := ((i >> 3) & 7) + tc.afterAdd
				transitionSink = forcing.HoldsAcross(before, after)
			}
		})
	}
}

var frontierSink world.Frontier[int, int]

func BenchmarkFrontier(b *testing.B) {
	b.ReportAllocs()
	for i := range b.N {
		f := world.Observe[int, int](transitionOrdered, world.Point[int]{World: i, Index: kont.StepIndex(8)}, nil)
		frontierSink, transitionSink = f.Weaken(7)
	}
}

func BenchmarkWeakening(b *testing.B) {
	b.Run("Scalar", func(b *testing.B) { benchmarkWeakening(b, 1) })
	b.Run("Snapshot", func(b *testing.B) { benchmarkWeakening(b, [16]uint64{1}) })
}

func benchmarkWeakening[C cove.World](b *testing.B, w C) {
	// From two credits, cycle through lower, equal and excessive targets.
	v := world.ObserveIndexed(w, 2, 0)
	var view world.IndexedView[C, int]
	var frontier world.Frontier[C, int]
	b.Run("View", func(b *testing.B) {
		b.ReportAllocs()
		for i := range b.N {
			v.Value = i
			view, transitionSink = world.WeakenView(v, kont.StepIndex(i&3))
		}
	})
	// A decrease can cross the threshold even when the premise holds.
	r := world.Relate(world.Total[C](), func(v world.IndexedView[C, int]) bool {
		return v.Ctx.Index > kont.StepIndex(v.Value&3)
	})
	b.Run("Relation", func(b *testing.B) {
		b.ReportAllocs()
		for i := range b.N {
			v.Value = i >> 2
			transitionSink = r.WeakensAt(v, kont.StepIndex(i&3))
		}
	})
	f := world.Observe[C, int](world.Total[C](), v.Ctx, nil)
	b.Run("Frontier", func(b *testing.B) {
		b.ReportAllocs()
		for i := range b.N {
			frontier, transitionSink = f.Weaken(kont.StepIndex(i & 3))
		}
	})
	runtime.KeepAlive(view)
	runtime.KeepAlive(frontier)
}
