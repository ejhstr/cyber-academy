# Cyber Academy — build helpers
GO ?= $(shell command -v go 2>/dev/null || echo $(HOME)/.local/go/bin/go)
# Only plain characters: a tag fetched from somebody else's repository can hold a shell command.
VERSION ?= $(shell (git describe --tags --always --dirty 2>/dev/null || echo dev) | tr -cd 'A-Za-z0-9._-')

# SQLite is C code: without this, Go silently builds a binary that stops at start
# when no C compiler is installed.
export CGO_ENABLED = 1

.PHONY: all check ui build install test attacker package clean
all: build

check:
	@./scripts/check-tools.sh "$(GO)"

# reinstalled whenever an update changes the lock file
web/node_modules/.package-lock.json: web/package-lock.json
	cd web && npm ci --no-fund --no-audit
	@touch $@

ui: check web/node_modules/.package-lock.json
	cd web && npm run build

build: ui
	$(GO) build -trimpath -ldflags "-s -w -X main.version=$(VERSION)" -o bin/academy ./cmd/academy

# builds, installs and (re)starts the user service: also the way to apply an update
install: build
	./deploy/install.sh

# Go code and all content (labs, lessons, questions). Labs themselves: see scripts/
test:
	$(GO) vet ./...
	$(GO) test ./...

# pre-build the attacker image (otherwise built on the first lab start)
attacker:
	docker build -t academy/attacker:latest content/images/attacker

# the ready-made download of a release: dist/cyber-academy-linux-x86_64.tar.gz
package: build
	./scripts/package.sh

clean:
	rm -rf bin dist web/dist/assets web/dist/index.html
