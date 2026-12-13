SRC := src
BIN := bin

.PHONY: all build test vet fmt lint tidy clean

all: lint test build

build:
	cd $(SRC) && go build -o ../$(BIN)/tuiml ./cmd/tuiml

test:
	cd $(SRC) && go test -race ./...

vet:
	cd $(SRC) && go vet ./...

fmt:
	cd $(SRC) && gofmt -w .

lint: vet
	@cd $(SRC) && unformatted="$$(gofmt -l .)"; \
	if [ -n "$$unformatted" ]; then echo "not gofmt-formatted:"; echo "$$unformatted"; exit 1; fi
	@if command -v golangci-lint >/dev/null 2>&1; then cd $(SRC) && golangci-lint run; fi

tidy:
	cd $(SRC) && go mod tidy

clean:
	rm -rf $(BIN)
