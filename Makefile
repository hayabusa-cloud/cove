.PHONY: check test bench

# Vet must fail on diagnostics even when GOFLAGS requests JSON.
check:
	@files="$$(gofmt -l .)" && test -z "$$files" || { printf '%s\n' "$$files"; exit 1; }
	go mod tidy -diff
	@imports="$$(go list -json=false -f '{{len .Imports}}' .)" || exit 1; \
		test "$$imports" = 0 || { echo 'cove must import no packages'; exit 1; }
	go vet -json=false ./...

test:
	go test -timeout 120s ./...
	go test -timeout 120s -race -cover ./...

bench:
	go test -timeout 120s -bench=. -benchmem ./...
