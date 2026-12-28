# Measuring cove

Run the benchmarks with Go 1.27+ on the machine and dependency versions used by your application. Record `go version`, `go env GOOS GOARCH GOEXPERIMENT`, `go list -m all`, CPU details, and `GOMAXPROCS` with each measurement.

Benchmarks run on pull requests targeting `main` and on pushes to `main`. Manual runs can override the benchmark filter, duration and repetition count. Each run records its environment and measurements in the job log. [Benchmarks workflow](.github/workflows/benchmarks.yml)

```bash
go test -timeout=120s ./...
GOMAXPROCS=1 go test -mod=readonly -run '^$' -bench '^Benchmark(Admission|Temporal|ForcingTransition|Frontier|Weakening|ExprCompile)' -benchmem -benchtime=200ms -count=10 -timeout=120s ./... > benchmarks.txt
```

Use `-bench` to select a workload and adjust `-benchtime`, `-count`, and `GOMAXPROCS` for your environment. Keep these settings and dependency versions identical when comparing implementations. Repeat measurements under comparable load. Use `benchstat` if available to summarize variation.

| Workload | Measurement boundary |
|----------|----------------------|
| `BenchmarkObserve` | A retained value/context pair with changing fields |
| `BenchmarkReq*`, `BenchmarkExpr*`, `BenchmarkPredicateEval`, `BenchmarkWrappedAtomEval`, `BenchmarkCheckRuleExpr`, `BenchmarkCheckedExprIntoView` | Preconstructed requirements and rules across negative, zero, odd, even and boundary inputs. Decisions and returned views are retained |
| `BenchmarkStartExpr`, `BenchmarkResumeWith` | Complete expression activations with a fresh suspension and retained completed result. Program construction is excluded |
| `BenchmarkExprCompile` | `Setup` prepares a three-test expression. `Tree` and `Compiled` evaluate it on the same changing inputs. `Optional`, `Negated` and `UnreachableSuffix` prepare one reachable predicate with an unchanged, negated or fixed answer. `SharedConstant` skips a constant subtree. `RepeatedStops` prepares lists that stop early |
| `BenchmarkExprCompile` with nested lists | `Nested` wraps the first of two tests in 1,024 lists of the form `All(True, p)`. `Wrapped` wraps the entire `Setup` expression in the same way. Compare `Wrapped` with `Setup` for compilation and `WrappedEval` with `Tree` for direct evaluation |
| `BenchmarkExprCompile` with repeated wrappers | `RepeatedSetup` and `RepeatedWrapped` compile 512 uses of the same three tests, with 1,024 surrounding lists per use in `RepeatedWrapped`. Compare setup time and heap storage |
| `BenchmarkExprCompile` with shared operands | `SharedChecks` compiles 14 lists representing 16,384 reachable tests. `SharedEval` runs the prepared check. `Repeated254` and `Repeated255` compile 512 uses of one list with 254 or 255 predicates. Compare bytes as well as allocation counts |
| `BenchmarkTemporalRefresh` | One event in a shared history and a view refreshed with the product observation |
| `BenchmarkTemporalAnswer` | A fresh expression suspension and immediate reply, comparing direct handling with typed matching and delivery |
| `BenchmarkTemporalObservation` | The same eligibility and generation check on changing contexts, using direct fields, a predicate on the observed context, or a prebuilt expression with a direct or projected generation predicate |
| `BenchmarkTemporalProductGuard` | Two events per decision across four readiness and receipt combinations. Compares direct transitions, `tempo.Both` with a cove requirement, and `Parts` with concrete transitions and a `tempo.Pair` passed to the same requirement |
| `BenchmarkTemporalPullbackSetup` | Construction and retention of `Pullback` and `expr.Pullback`. `Shared` projects 14 nested lists, each using the same child twice. `WrappedShared` adds 1,024 enclosing `All(True, …)` lists. Compare bytes and allocations. Evaluation is excluded |
| `BenchmarkTemporalResume` | A complete guarded activation, including a fresh kont suspension and terminal resumption via direct delivery, a pending view or `step.ResumeIf` |
| `BenchmarkTemporalSuccessor` | A complete activation that yields and consumes a successor. Immutable program construction is excluded |
| `BenchmarkForcingTransition` | Direct and cove edge/endpoint checks across changing worlds. Requirement construction is excluded |
| `BenchmarkForcingTransitionPaths` | Edge rejection, failure at either endpoint, success and an explicit unconditional predicate |
| `BenchmarkFrontier` | Construct, weaken and retain a frontier by value, including the bound order |
| [`BenchmarkWeakening`](world/transition_bench_test.go) | Compare a scalar world and a 128-byte snapshot. From two credits, cycle through targets 0 to 3. `View` and `Frontier` retain the result and success flag. `Relation` pairs each target with thresholds 0 to 3 to check whether `credit > threshold` still holds after weakening. |
| `BenchmarkAdmission` | Check the same time windows with a direct function, composed commands and a prebuilt expression. All three use the same indirect call in the loop. |
| `BenchmarkAdmissionSetup` | Build and retain a decision or report command from a prebuilt slice of zero, one or two checks. Compare bytes per operation as well as allocation counts. Evaluation is excluded. |
| `BenchmarkAdmissionExplain` | Retained decision, index and count for mixed observations, including a rejection after a wait |
| `BenchmarkAdmissionConjoin` | Short-circuit on early rejection, continue past Hold to rejection, mix inputs or permit all checks |

Compare corresponding direct and cove cases within a workload. Requirement construction is excluded from observation measurements. Constructing requirements per event makes that cost part of your event path. Complete activations include kont's continuation and frame costs, so they do not isolate the context wrapper.

Run `make check` to check formatting, module drift, imports and vet without rewriting files. `make test` runs the plain suite first so `TestImmediateCheckAllocations` exercises the usual inlining decisions. It then runs the suite with race detection and coverage. Use `make bench` for the full benchmark suite or the commands above to select workloads.

Inspect allocation counts alongside timing. Rounded `0 allocs/op` does not establish absence of first-use allocation. For a concrete instantiation, inspect escape diagnostics and emitted code as well.

```bash
go test -timeout=120s -c -o cove.test -gcflags='-m=2 -S' . 2> codegen.txt
```

The log contains escape diagnostics and compiler assembly for the tested package. Follow calls that remain in the measured loop and inspect the relevant dependencies separately. Account for frames, copies, and indirect dispatch. These microbenchmarks measure local operations. They do not establish application tail latency, deadline compliance, or idle CPU behavior.
