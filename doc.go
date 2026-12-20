// ©Hayabusa Cloud Co., Ltd. 2026. All rights reserved.
// Use of this source code is governed by a MIT-style
// license that can be found in the LICENSE file.

// Package cove pairs values and [kont] suspensions with explicit context
// and checks requirements against that context.
//
// For example, a worker may have enough budget for only one of two lookups.
// [StepExprWith] pairs the first lookup with the budget. After its reply,
// [SuspensionView.ResumeWith] advances to the second lookup and updates the
// budget. If [CheckSuspension] refuses that lookup, the worker can keep it
// pending and check again when the budget is replenished.
//
// # Context and ownership
//
// A [View] pairs a value with context. A [SuspensionView] carries a pointer
// to a suspension. Copies share referenced storage. Resuming or discarding
// a suspension through any copy consumes it for all copies. Callers provide
// synchronization and protect the checked condition through the action.
//
// The caller decides when to dispatch, retry or abandon an operation.
// [code.hybscloud.com/tempo] can supply observations of event history.
// [code.hybscloud.com/takt] dispatches operations and routes completions.
// [code.hybscloud.com/iox] classifies I/O outcomes. [code.hybscloud.com/sess]
// describes the exchanges allowed at each protocol endpoint.
//
// # Values and requirements
//
// A [Req] is a predicate on the context. A [ReqExpr] represents its Boolean
// structure as data. Use [Rule] or [RuleExpr] to name a condition so that
// [Report] can identify the first failure.
//
// [Guard] and [GuardExpr] pair a value with a requirement. Call
// [Checked.IntoView] or [CheckedExpr.IntoView] to check it at the point of use.
// For a named rule, [Guarded.IntoView] and [GuardedExpr.IntoView] return
// a report alongside the view.
//
// A nil [Req] or a zero [ReqExpr] accepts any context. [ExprAtom] and
// [ReifyReq] require non-nil predicates. [All], [Any], [ExprAll] and [ExprAny]
// short-circuit from left to right and retain slices of multiple operands.
// Leave those elements unchanged while the requirement is in use and
// keep the context stable during each evaluation.
//
// # Commands
//
// [Run] applies a [Cmd] to a view. Use [LiftCmd] to adapt a function
// that only needs the value. [Compose] combines commands through [Extend],
// preserving the original context. [ExtractCmd] is the identity command.
//
// # Stepping a computation
//
// [StepWith] and [StepExprWith] evaluate a computation to its first return
// or operation. Use [ObserveSuspension] to attach context to an existing
// suspension. [MapContextSuspension] and [WithContextSuspension] change the
// context without advancing the computation.
//
// A nil [SuspensionView.Suspension] in the returned view marks completion.
// Both pending and completed steps can return the zero value of A. A nil
// completed payload yields the zero value of A, and an interface holding
// a typed nil retains its dynamic type. [SuspensionView.Ask] still returns
// the carried context on completion.
//
// [CheckSuspension] and [CheckSuspensionExpr] test the context even if the
// suspension is nil. Refusal returns a zero view and leaves the original
// suspension with its owner. To retry, refresh the context and check again.
// For independent conditions, step [code.hybscloud.com/tempo.Both] on each
// matching event and pass its current observation to the check.
//
// Inspect [SuspensionView.Op] while pending. Check revocable permissions
// before acting. [SuspensionView.Resume] takes the reply and preserves
// the context. [SuspensionView.ResumeWith] maps context after advancement,
// including completion. Keep the returned successor.
//
// [SuspensionView.Discard] consumes the suspension. The caller still handles
// completion of external requests and release of borrowed resources.
//
// # Step-indexed Kripke evidence
//
// A [World] represents a context. A caller-supplied [Preorder] describes
// how it may change. [CheckTransition] checks a supplied edge. [Force]
// and [ForceExpr] pair requirements with the order. [Forcing.MonotoneAt]
// tests preservation of an existing fact along an allowed edge.
// [CheckForcingTransition] and [CheckInvariantTransition] require an
// allowed edge and the fact at both endpoints. These are local checks.
//
// [IndexedView] and [IndexedSuspensionView] carry finite logical credit.
// [StepWithIndex] and [StepExprWithIndex] preserve the initial credit.
// Each indexed resume spends one unit. [IndexedSuspensionView.ResumeTo]
// checks the supplied world extension before resuming. Callers obtain
// fresh observations and enforce deadlines separately.
//
// A [Relation] pairs a preorder with an [Indexed] predicate on a world,
// a [StepIndex] and a value. [Later] holds at zero and checks the original
// relation at n for index n+1. Use [CheckRelation] on an indexed view
// or [CheckCompletedRelation] with the actual result after completion.
//
// # Bridge helpers
//
// [Step] and [StepExpr] return a bare suspension, nil on completion.
// [Reify] captures one invocation. [Reflect] shares it while pending.
// [ReifyReq] wraps a non-nil predicate as a single atom. [ReflectReq]
// builds a predicate that evaluates an expression.
//
// # Laws
//
// The laws below assume pure, total callbacks and stable context. The symbol
// ≈ denotes observational equality, including for slices and functions.
// ExprPullback may apply its context projection to each visited atom. Bind
// composite requirements before the evaluation path when their construction
// cost should be excluded from that path.
//
//   - [Duplicate](v).Extract() ≈ v
//   - [Extend](v, [ExtractCmd]) ≈ v
//   - [Extend]([Extend](v, f), g) ≈ [Extend](v, [Compose](g, f))
//   - [Compose](g, f)(v) ≈ g([Extend](v, f))
//   - [Compose]([ExtractCmd], f) ≈ f and [Compose](g, [ExtractCmd]) ≈ g
//   - NeedExpr(ctx, [ReifyReq](req)) == [Need](ctx, req), when req != nil
//   - [Need](ctx, [ReflectReq](expr)) == [NeedExpr](ctx, expr)
//   - [ExprPullback] distributes over [ExprNot], [ExprAll], and [ExprAny]
package cove
