export GOFLAGS := -tags=sqlite_fts5,sqlite_omit_load_extension
export GOTOOLCHAIN := local
export CGO_ENABLED := 1
.PHONY: build check test race contract
build:
	go build -trimpath -buildvcs=false -o bin/lite-scholar ./cmd/lite-scholar
test:
	go test -count=1 ./...
race:
	go test -race -count=1 ./...
check: build
	test -z "$$(gofmt -l cmd internal tools/inventory tools/pagereview)"
	go mod verify
	go vet ./...
	$(MAKE) test

contract: build
	bin/lite-scholar openapi > api/openapi.json
