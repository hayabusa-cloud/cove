.PHONY: check test bench

check:
	@files="$$(gofmt -l .)" && test -z "$$files" || { printf '%s\n' "$$files"; exit 1; }
	go mod tidy -diff
	@test "$$(go list -f '{{len .Imports}}' .)" = 0 || { echo 'cove must import no packages'; exit 1; }
	go vet ./...

test:
	go test -timeout 120s ./...
	go test -timeout 120s -race -cover ./...

bench:
	go test -timeout 120s -bench=. -benchmem ./...
