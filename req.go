// ©Hayabusa Cloud Co., Ltd. 2026. All rights reserved.
// Use of this source code is governed by a MIT-style
// license that can be found in the LICENSE file.

package cove

// Req tests a context. A Boolean [Cmd] is a Req over a [View].
// Use [OrDefault] to handle an optional predicate before combining it.
type Req[C Ambient] = func(C) bool

// Need reports whether ctx satisfies req, calling req once.
// A nil requirement panics. Use [OrDefault] for an optional requirement.
func Need[C Ambient](ctx C, req Req[C]) bool {
	checkReq(req)
	return req(ctx)
}

func checkReq[C Ambient](r Req[C]) {
	if r == nil {
		panic("cove: nil requirement")
	}
}

// OrDefault returns r when present and fallback otherwise.
// A nil fallback always panics.
func OrDefault[C Ambient](r, fallback Req[C]) Req[C] {
	checkReq(fallback)
	if r == nil {
		return fallback
	}
	return r
}

// True returns a requirement that always holds.
func True[C Ambient]() Req[C] { return func(C) bool { return true } }

// False returns a requirement that never holds.
func False[C Ambient]() Req[C] { return func(C) bool { return false } }

// Pullback tests r on the context produced by project.
func Pullback[C, D Ambient](r Req[D], project func(C) D) Req[C] {
	checkReq(r)
	if project == nil {
		panic("cove: nil projection")
	}
	return func(c C) bool { return r(project(c)) }
}

// Not negates r. Absence of a receipt can also mean the outcome is unknown.
func Not[C Ambient](r Req[C]) Req[C] {
	checkReq(r)
	return func(c C) bool { return !r(c) }
}

// All tests requirements in order up to the first false. No requirements
// means true. Keep the elements of a multi-operand slice unchanged.
func All[C Ambient](rs ...Req[C]) Req[C] { return foldReq(true, rs) }

// Any tests requirements in order up to the first true. No requirements
// means false. Keep the elements of a multi-operand slice unchanged.
func Any[C Ambient](rs ...Req[C]) Req[C] { return foldReq(false, rs) }

func foldReq[C Ambient](identity bool, rs []Req[C]) Req[C] {
	if len(rs) == 0 {
		return func(C) bool { return identity }
	}
	for _, r := range rs {
		checkReq(r)
	}
	if len(rs) == 1 {
		return rs[0]
	}
	return func(c C) bool {
		for _, r := range rs {
			if r(c) != identity {
				return !identity
			}
		}
		return identity
	}
}
