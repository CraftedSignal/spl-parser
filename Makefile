.DEFAULT_GOAL := build

.PHONY: build all test test-full test-race lint fmt generate clean scrape-corpus

all: test

build:
	GOWORK=off go build -mod=readonly ./...
	# Select the existing parser dependency too so multiple-package builds discard output.
	cd cmd/generated-corpus && GOWORK=off go build -mod=readonly ./... github.com/craftedsignal/spl-parser

# Match ordinary CI: deterministic fixtures and native seed replay, then race.
# Full structured generator sweeps are explicit SPL_STRESS=1 nightly/manual work.
test:
	$(MAKE) test-full
	$(MAKE) test-race

test-full:
	go test -v -count=1 -timeout=10m ./...

test-race:
	go test -v -short -race -count=1 -timeout=5m ./...

lint:
	golangci-lint run --config=.github/golangci.yml

fmt:
	gofmt -s -w .
	goimports -w -local github.com/craftedsignal/spl-parser .

generate:
	@echo "Generating parser from ANTLR grammar..."
	@command -v antlr4 >/dev/null 2>&1 || { echo "antlr4 is required but not installed. Install with: brew install antlr"; exit 1; }
	antlr4 -Dlanguage=Go -package spl -visitor -listener -o . SPLLexer.g4 SPLParser.g4
	@echo "Done."

clean:
	go clean -testcache

benchmark:
	go test -bench=. -benchmem ./...

scrape-corpus:
	go run ./cmd/scrape-corpus $(DETECTIONS_DIR)

coverage:
	go test -coverprofile=coverage.out ./...
	go tool cover -html=coverage.out -o coverage.html
