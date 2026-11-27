.PHONY: all hooks lint test vuln precommit

# `go install` puts binaries in GOBIN or GOPATH/bin; prepend so make works
# even when that directory is not on the login PATH. Skip empty GOBIN so PATH
# does not gain a leading ":" (which means "current directory").
GOBIN := $(shell go env GOBIN)
GOPATHBIN := $(shell go env GOPATH)/bin
ifneq ($(GOBIN),)
export PATH := $(GOBIN):$(GOPATHBIN):$(PATH)
else
export PATH := $(GOPATHBIN):$(PATH)
endif

all: lint test

hooks:
	git config core.hooksPath .githooks

lint:
	golangci-lint run

test:
	go test ./...

vuln:
	govulncheck ./...

precommit:
	.githooks/pre-commit
