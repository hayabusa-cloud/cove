// ©Hayabusa Cloud Co., Ltd. 2026. All rights reserved.
// Use of this source code is governed by a MIT-style
// license that can be found in the LICENSE file.

package expr

import "code.hybscloud.com/cove"

// Algebra gives a result for each constant and a function for each other
// expression form. All and Any receive a fresh slice in child order.
type Algebra[C cove.Ambient, R any] struct {
	True, False R
	Atom        func(cove.Req[C]) R
	Not         func(R) R
	All, Any    func([]R) R
}

// Fold interprets r in left-to-right postorder. It visits all occurrences
// and passes predicates to Atom without evaluating them. It panics before
// traversal if r is unset or any algebra function is missing.
func Fold[C cove.Ambient, R any](r Req[C], alg Algebra[C, R]) R {
	r.validate()
	if alg.Atom == nil || alg.Not == nil || alg.All == nil || alg.Any == nil {
		panic("expr: incomplete algebra")
	}
	return alg.fold(r)
}

func (a *Algebra[C, R]) fold(r Req[C]) R {
	switch r.kind {
	case always:
		return a.True
	case never:
		return a.False
	case atom:
		return a.Atom(r.test)
	case not:
		// Structural visitors see every negation, including pairs.
		base := &r
		n := 0
		for base.kind == not {
			base = &base.children[0]
			n++
		}
		result := a.fold(*base)
		for range n {
			result = a.Not(result)
		}
		return result
	}
	children := make([]R, len(r.children))
	for i, c := range r.children {
		children[i] = a.fold(c)
	}
	if r.kind == all {
		return a.All(children)
	}
	return a.Any(children)
}
