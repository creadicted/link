EXE := $(shell go env GOEXE)
BIN := link$(EXE)

.PHONY: build run test test-one test-race cover vet fmt fmt-check lint tidy check clean

build:
	go build -o $(BIN) .

run: build
	./$(BIN) $(ARGS)

test:
	go test ./...

# Single test: make test-one T=TestAgentLoop
test-one:
	go test -run '$(T)' -v ./...

test-race:
	go test -race -count=1 ./...

cover:
	go test -count=1 -coverprofile=cover.out ./... && go tool cover -func=cover.out | tail -n 1

# Needs golangci-lint v2: https://golangci-lint.run/welcome/install/
lint:
	golangci-lint run

fmt-check:
	@test -z "$$(gofmt -l .)" || { gofmt -l .; echo "run make fmt"; exit 1; }

# What CI runs, minus the race detector and the OS matrix.
check: fmt-check vet lint test

vet:
	go vet ./...

fmt:
	gofmt -l -w .

tidy:
	go mod tidy

clean:
	rm -f link link.exe
