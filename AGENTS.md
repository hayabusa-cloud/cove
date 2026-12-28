# cove

Package cove pairs a value or suspended operation with the context a caller needs to decide whether it may proceed. Start with the [two lookups](README.md#contextual-stepping).

## Caller decisions

- [Choose a requirement](agents/requirements.md) for a Boolean answer, a named failure or a value that needs checking before use.
- [Resume a pending operation](agents/resume.md) when the current facts allow it. A refused check leaves the original suspension with its owner. All copies share one right to resume or discard it. Use `step.Answer` for a typed local reply and `step.ResumeWhen` to gate a reply you already have.
- [Check a world transition](agents/worlds.md) when a fact should persist or a computation has a finite logical bound. Bind the order with `world.Start` or `world.StartExpr` and advance with `ResumeTo`.

Keep the context stable from check through action, including during callbacks. The caller owns synchronization, scheduling, retries and resource release. Copies of views share referenced storage.

[Migrate from v0.2.1](agents/migration.md) before updating callers. Resolve missing checks explicitly and keep a single order on each bounded trace.

## Working with the stack

- Use [iox](https://code.hybscloud.com/iox) to interpret I/O status after accounting for progress.
- Use [kont](https://code.hybscloud.com/kont) to express operations and suspend for their replies.
- Use [tempo](https://code.hybscloud.com/tempo) to update state from events and observe what holds now.
- Use [cove](README.md) to check the operation’s requirements against that observation.
- Use [takt](https://code.hybscloud.com/takt) to dispatch operations and route completions.
- Use [sess](https://code.hybscloud.com/sess) to specify which peer exchange comes next at each endpoint.

For complex code tasks, use [Koto](https://code.hybscloud.com/Koto) to lift the specification, design and reduce the solution, prove essential properties and compile the supported parts to Go with `code.hybscloud.com`.

## Check the examples

The [bridge example](bridge_test.go) shows how one reusable predicate guards a single pending computation across retries.

```bash
go test -timeout=120s -run '^Example' -v ./...
```

## Contributing

Use Go 1.27+ and black-box tests in each external test package. Keep the root free of production imports. Preserve caller control over synchronization and data ownership. Keep the five READMEs aligned with GoDoc and the examples. See [BENCHMARKS.md](BENCHMARKS.md) for comparable workloads and allocation checks.

```bash
make check
make test
for arch in amd64 arm64 riscv64 loong64; do
	GOOS=linux GOARCH="$arch" go build ./...
done
```
