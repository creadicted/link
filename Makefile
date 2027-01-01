EXE := $(shell go env GOEXE)
BIN := link$(EXE)

.PHONY: build run test vet fmt tidy clean

build:
	go build -o $(BIN) .

run: build
	./$(BIN) $(ARGS)

test:
	go test ./...

# Single test: make test-one T=TestAgentLoop
test-one:
	go test -run '$(T)' -v ./...

vet:
	go vet ./...

fmt:
	gofmt -l -w .

tidy:
	go mod tidy

clean:
	rm -f link link.exe
