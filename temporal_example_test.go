// ©Hayabusa Cloud Co., Ltd. 2026. All rights reserved.
// Use of this source code is governed by a MIT-style
// license that can be found in the LICENSE file.

package cove_test

import (
	"fmt"

	"code.hybscloud.com/cove"
	"code.hybscloud.com/cove/step"
	"code.hybscloud.com/kont"
	"code.hybscloud.com/tempo"
)

type temporalEvent uint8

const (
	temporalArm temporalEvent = iota
	temporalReady
	temporalExpire
	temporalCancel
	temporalComplete
	temporalReturned
	temporalOther
)

type temporalLife uint8

const (
	temporalIdle temporalLife = iota
	temporalArmed
	temporalLive
	temporalStopped
)

func (s temporalLife) Observe() cove.Decision {
	switch s {
	case temporalLive:
		return cove.Permit
	case temporalStopped:
		return cove.Reject
	default:
		return cove.Hold
	}
}

func (s temporalLife) Step(e temporalEvent) temporalLife {
	if s == temporalStopped {
		return s
	}
	switch e {
	case temporalExpire, temporalCancel:
		return temporalStopped
	case temporalArm:
		if s == temporalIdle {
			return temporalArmed
		}
	case temporalReady:
		if s == temporalArmed {
			return temporalLive
		}
	}
	return s
}

type temporalEvidence struct{ done, returned bool }

func (s temporalEvidence) Observe() temporalEvidence { return s }
func (s temporalEvidence) Step(e temporalEvent) temporalEvidence {
	switch e {
	case temporalComplete:
		s.done = true
	case temporalReturned:
		s.returned = true
	}
	return s
}

// temporalValue is a pure synthetic operation with no external resource.
type temporalValue struct {
	kont.Phantom[int]
	input int
}

type progress = tempo.Pair[cove.Decision, temporalEvidence]

func ExampleDecide_temporal() {
	const generation = 7
	state := tempo.Both(temporalIdle, temporalEvidence{}).Step(temporalArm)
	// Until expiry or cancellation, both facts can still become true.
	admit := cove.Decide(
		func(v cove.View[progress, temporalValue]) bool {
			return v.Ctx.Left == cove.Permit && v.Ctx.Right.done
		},
		func(v cove.View[progress, temporalValue]) bool { return v.Ctx.Left != cove.Reject },
	)
	_, pending := step.Start(state.Observe(), kont.Perform(temporalValue{input: 41}))
	events := []struct {
		generation uint64
		kind       temporalEvent
	}{
		{6, temporalComplete},
		{generation, temporalReady},
		{generation, temporalComplete},
	}
	// The owner checks and acts serially on this generation.
	for _, event := range events {
		if event.generation != generation {
			fmt.Println("ignored event for generation", event.generation)
			continue
		}
		state, pending = cove.RefreshAfter(state, event.kind, pending)
		op, ok := step.Match[temporalValue](pending)
		if !ok {
			panic("expected temporalValue")
		}
		switch admit(op) {
		case cove.Hold:
			fmt.Println("waiting for prerequisite")
		case cove.Reject:
			pending.Discard()
			return
		case cove.Permit:
			result, next := pending.Resume(op.Value.input + 1)
			fmt.Println("result:", result, "completed:", next.Completed())
			return
		}
	}
	pending.Discard()
	// Output:
	// ignored event for generation 6
	// waiting for prerequisite
	// result: 42 completed: true
}
