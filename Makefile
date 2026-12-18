GO ?= go
COMPOSE ?= docker compose -f lab/compose.yaml

.PHONY: build test vet fmt fmt-check compose-config check

build:
	$(GO) build ./...

test:
	$(GO) test ./...

vet:
	$(GO) vet ./...

fmt:
	gofmt -w cmd internal

fmt-check:
	@files="$$(gofmt -l cmd internal)"; if [ -n "$$files" ]; then echo "gofmt needed for:"; echo "$$files"; exit 1; fi

compose-config:
	$(COMPOSE) config --quiet

check: fmt-check vet test compose-config
