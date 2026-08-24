GO ?= go
GOTOOLCHAIN ?= local

test:
	GOTOOLCHAIN=$(GOTOOLCHAIN) $(GO) test ./... -count=1

race:
	GOTOOLCHAIN=$(GOTOOLCHAIN) $(GO) test -race ./... -count=1

vet:
	GOTOOLCHAIN=$(GOTOOLCHAIN) $(GO) vet ./...

build:
	GOTOOLCHAIN=$(GOTOOLCHAIN) $(GO) build ./...

run:
	GOTOOLCHAIN=$(GOTOOLCHAIN) $(GO) run ./cmd/server
