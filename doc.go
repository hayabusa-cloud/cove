// ©Hayabusa Cloud Co., Ltd. 2026. All rights reserved.
// Use of this source code is governed by a MIT-style
// license that can be found in the LICENSE file.

// Package cove checks what an explicit observation establishes about a
// value or a proposed action. The caller supplies the facts and acts on
// the result. The root package has no imports.
//
// # Views and requirements
//
// [Observe] pairs a context with a value. In a [View], [Ambient] names
// the context type C and [Focus] names the value type A. [Map] transforms
// the value. [MapContext] transforms the context. [World] names a context
// interpreted under a preorder. All three roles accept any Go type.
//
// [Need] tests a [Req] on a context. [Run] applies a [Cmd] to a view.
// Both evaluators work as the join in [Combine]. You can also call
// req(ctx) or cmd(v) directly. [ExtractCmd] is the identity for [Compose].
// A Boolean command is a requirement on that view. [Rule.Match] tests
// a named rule and [Rule.Req] returns its predicate.
// [Choose] runs one of two commands and [ApplyIf] skips
// work when a check fails. Use [CheckRules] for the first failed rule
// or [AppendFailures] to collect all failures in caller storage.
//
// Supply total, pure functions. A missing predicate is invalid. Choose
// [True], [False] or [OrDefault] explicitly for optional configuration.
// Views are shallow copies. Keep referenced data and captured state
// stable throughout evaluation.
//
// # Admission
//
// Use [Decide] when an action may have to wait. [Permit] establishes
// permission now. [Reject] rules out every opportunity for this invocation,
// including now. [Hold] leaves the question open. Only Permit authorizes
// action. The caller defines which changes remain possible.
//
// [Conjoin] and [Disjoin] combine decisions conservatively. If two checks
// depend on the same time, credit or generation, [Combine] their facts
// before deciding to retain that information. Use [Compose] to compute
// a shared observation once before checking it. [ExplainAll] and
// [ExplainAny] identify the check behind a decision in one pass.
// [ApplyWhen] runs a command only on permission.
//
// Keep the observation valid through the action. The caller owns any
// reservation, retry, cancellation and release of accepted work.
//
// # Related packages
//
// [RefreshAfter] advances a pure event history and refreshes a view.
// Both the history and the view retain their concrete types.
//
// [code.hybscloud.com/cove/expr] stores, folds and compiles Boolean expressions.
// [code.hybscloud.com/cove/step] carries context with a kont suspension.
// [code.hybscloud.com/cove/world] checks persistence and tracks bounded
// resumption under a fixed preorder. Use [code.hybscloud.com/cove/world.Start]
// or [code.hybscloud.com/cove/world.StartExpr] to bind the order before stepping.
package cove
