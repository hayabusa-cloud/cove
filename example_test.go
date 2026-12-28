// ©Hayabusa Cloud Co., Ltd. 2026. All rights reserved.
// Use of this source code is governed by a MIT-style
// license that can be found in the LICENSE file.

package cove_test

import (
	"fmt"

	"code.hybscloud.com/cove"
	"code.hybscloud.com/kont"
)

func ExampleMapContext() {
	type window struct{ limit, used int }
	packet := cove.Observe(window{limit: 8, used: 5}, "ping")
	free := cove.MapContext(packet, func(w window) int { return w.limit - w.used })
	fmt.Println(free.Ask(), free.Extract())

	size := cove.Map(free, func(payload string) int { return len(payload) })
	fits := func(v cove.View[int, int]) bool { return v.Value <= v.Ctx }
	fmt.Println(size.Extract(), fits(size))
	fmt.Println(fits(size.WithContext(4)))
	// Output:
	// 3 ping
	// 4 false
	// true
}

func ExampleApplyIf() {
	fits := func(v cove.View[int, string]) bool { return len(v.Value) <= v.Ctx }
	left := func(v cove.View[int, string]) int { return v.Ctx - len(v.Value) }
	fmt.Println(cove.ApplyIf(cove.Observe(3, "ping"), fits, left))
	fmt.Println(cove.ApplyIf(cove.Observe(5, "ping"), fits, left))
	// Output:
	// 0 false
	// 1 true
}

func ExampleCheckRules() {
	open := cove.Require("open", func(credit int) bool { return credit >= 0 })
	funded := cove.Require("credit", func(credit int) bool { return credit > 0 })
	report := cove.CheckRules(0, open, funded)
	fmt.Println(report.FailedRule(), report.Checked)
	// Output:
	// credit 2
}

func ExampleCombine() {
	// A send needs credit and permission at the same tick.
	type interval struct{ from, until int }
	type send struct{ credit, grant interval }
	common := cove.Combine(
		func(v cove.View[int, send]) interval { return v.Value.credit },
		func(v cove.View[int, send]) interval { return v.Value.grant },
		func(a, b interval) interval { return interval{max(a.from, b.from), min(a.until, b.until)} },
	)
	decide := cove.Decide(
		func(v cove.View[int, interval]) bool { return v.Value.from <= v.Ctx && v.Ctx < v.Value.until },
		func(v cove.View[int, interval]) bool { return max(v.Ctx, v.Value.from) < v.Value.until },
	)
	check := cove.Compose(decide, common)
	for _, end := range []int{1, 2} {
		s := send{credit: interval{1, 2}, grant: interval{0, end}}
		switch check(cove.Observe(0, s)) {
		case cove.Reject:
			fmt.Println("no overlap")
		case cove.Hold:
			fmt.Println("wait", check(cove.Observe(1, s)) == cove.Permit)
		}
	}
	// Output:
	// no overlap
	// wait true
}

// The dispatcher preserves partial progress while the same write is pending.
func ExampleDecide_retry() {
	type write struct {
		kont.Phantom[int]
		data string
	}
	type link struct {
		credit int
		closed bool
	}
	type attempt = cove.View[link, string]
	admit := cove.Decide(
		func(v attempt) bool { return !v.Ctx.closed && v.Ctx.credit > 0 && len(v.Value) > 0 },
		func(v attempt) bool { return !v.Ctx.closed && len(v.Value) > 0 },
	)
	_, pending := kont.StepExpr(kont.ExprPerform(write{data: "ping"}))
	offset := 0
	for _, now := range []link{{credit: 2}, {}, {credit: 4}} {
		data := pending.Op().(write).data
		suffix := data[offset:]
		switch admit(cove.Observe(now, suffix)) {
		case cove.Reject:
			pending.Discard()
			return
		case cove.Hold:
			fmt.Println("waiting at", offset)
		case cove.Permit:
			n := min(now.credit, len(suffix))
			fmt.Println("write", suffix[:n])
			offset += n
			if offset == len(data) {
				total, next := pending.Resume(offset)
				fmt.Println("total", total, "done", next == nil)
				return
			}
		}
	}
	pending.Discard()
	// Output:
	// write pi
	// waiting at 2
	// write ng
	// total 4 done true
}

func ExampleExplainAll() {
	type grant struct {
		credit  int
		expired bool
	}
	type send = cove.View[grant, int]
	credit := cove.Decide(func(v send) bool { return v.Value <= v.Ctx.credit }, cove.True[send]())
	live := func(v send) bool { return !v.Ctx.expired }
	check := cove.ExplainAll(credit, cove.Decide(live, live))
	labels := []string{"credit", "grant"}
	for _, g := range []grant{{credit: 1}, {credit: 1, expired: true}, {credit: 4}} {
		report := check(cove.Observe(g, 4))
		switch report.Decision {
		case cove.Hold:
			fmt.Println("wait for", labels[report.Index])
		case cove.Reject:
			fmt.Println("stop at", labels[report.Index])
		case cove.Permit:
			fmt.Println("send")
		}
	}
	// Output:
	// wait for credit
	// stop at grant
	// send
}
