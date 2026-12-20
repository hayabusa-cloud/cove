# Resume a pending operation

Give each suspension one owner. In the [lookup example](../example_test.go), the first reply determines the second key. Keeping that pending lookup lets the owner replenish the budget without repeating the first read.

1. Start with `StepWith` for a `kont.Cont` or `StepExprWith` for a `kont.Expr`. A nil `Suspension` marks completion, even for a nil result. Only inspect `Op()` on a pending handle.
2. Pass current facts and the pending handle to `CheckSuspension` or `CheckSuspensionExpr`. Keep the returned view separate until the check passes. On refusal, retain the original for another check or call `Discard` on it.
3. Protect the facts through the action they authorize, including callback reentry. Keep the handle while a reply is outstanding. Resume once with the matching reply and use only the returned successor. `ResumeWith` maps context after advancement, including a terminal return.

In the [event example](../temporal_example_test.go), the owner filters by generation before stepping the state built with `tempo.Both`. Test both arrival orders and revocation before dispatch.

Pass the checked view to `takt.AdvanceSuspension` or its underlying session suspension to `sess.Advance` with the matching endpoint. If either returns `iox.ErrWouldBlock`, recheck the same pending operation against a fresh observation before retrying. Account for any partial I/O progress at the dispatcher.

`Discard` consumes the continuation. Settle any external request and return borrowed storage according to the I/O contract.

```bash
go test -run '^(ExampleCheckSuspension(_temporal)?|TestTemporalRefusalAndRevocation|TestTemporalCorrelationAndEvidence|TestTemporalMapperOrder)$' -v .
```
