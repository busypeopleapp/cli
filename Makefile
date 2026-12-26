GO                 := $(shell command -v go 2> /dev/null)

# bp's releases are tagged v1.2.3.
VERSION            := $(shell git describe --tags --abbrev=0 --match 'v[0-9]*' 2> /dev/null || echo "0.0.0")
BUILD              := $(shell git rev-parse --short HEAD 2> /dev/null)
PLATFORMS          := linux/amd64 linux/arm64 darwin/amd64 darwin/arm64 windows/amd64 windows/arm64
LDFLAGS            := -X busypeople.tech/cli/internal/version.semver=$(VERSION) \
                      -X busypeople.tech/cli/internal/version.build=$(BUILD)
# GoReleaser's version for make snapshot, when it is not installed.
GORELEASER_VERSION := v2.20.6
# The shell scripts that shell-lint checks.
SHELL_SCRIPTS      := $(wildcard .git-templates/hooks/* .github/scripts/*.sh packaging/*.sh scripts/*.sh \
                      scripts/*/*.sh scripts/*/*.bash)

.PHONY: install-hooks check-generated license-check licenses licences-generate clean-bin go-clean go-check go-deps go-generate reference \
        go-format go-lint verify-modules go-test e2e go-cover go-doc go-vuln shell-lint completion-check packages-check i18n-update \
        i18n-check $(PLATFORMS) go-build install snapshot changelog release-notes \
        build checks ci clean deps generate format lint prepare test cover

# Points git to the repository's hooks (.git-templates/hooks): pre-commit
# checks, the commit message format, and no push to main or next.
install-hooks: go-check go-deps
	@echo ">> Installing git hooks..."
	@git config core.hooksPath .git-templates/hooks

# Fails when a generated file (*.gen.go, *.enum.go) is tracked by git: they
# are rebuilt by `make generate`, never committed.
check-generated:
	@echo ">> Checking that no generated file is tracked"
	@files="$$(git ls-files '*.gen.go' '*.enum.go')"; \
	if [ -n "$$files" ]; then \
		echo "$$files"; \
		echo ">> Generated files must not be committed, unstage them with: git rm --cached <file>"; \
		exit 1; \
	fi

# Licenses of the modules compiled into bp: only those of ALLOWED_LICENSES
# pass, so a new license fails until it is reviewed and added. They are the
# notice licenses, MPL-2.0 (reciprocal, file by file), and OFL-1.1, the font
# license of the Liberation Mono font that Chroma's SVG formatter embeds
# (Glamour links it); none is restricted (GPL, AGPL) or forbidden. go-licenses
# checks the modules of this platform, cmd/licences what bp ships on all of
# them: every package must have a license, a version and a text.
ALLOWED_LICENSES   := Apache-2.0,BSD-2-Clause,BSD-3-Clause,ISC,MIT,MPL-2.0,OFL-1.1
license-check: go-check
	@echo ">> Checking third-party licenses"
	@go tool go-licenses check ./cmd/bp --allowed_licenses=$(ALLOWED_LICENSES) \
		--logtostderr=false --stderrthreshold=ERROR
	@go run ./cmd/licences -check -allowed $(ALLOWED_LICENSES)

# Writes the list of the third-party packages of bp, with the texts of their
# licenses, which bp licences shows (internal/licences); part of generate.
licences-generate: go-check
	@echo ">> Listing the third-party packages"
	@go generate ./internal/licences

# License texts, NOTICE files and reciprocal sources of the modules compiled
# into bp, shipped with the binaries and packages: into LICENSES_DIR
# (GoReleaser saves them at the repository root, since it empties dist/).
# cmd/licences knows the modules go-licenses save refuses, and copies their
# files, with those of the assets bp embeds, which are no Go module
# (cmd/licences/reviewed.go).
LICENSES_DIR       ?= dist/third_party_licenses
licenses: go-check
	@echo ">> Saving third-party licenses into $(LICENSES_DIR)"
	@ignored="$$(go run ./cmd/licences -unclassified)" && \
		go tool go-licenses save ./cmd/bp --save_path $(LICENSES_DIR) --force \
		$$(printf -- '--ignore %s ' $$ignored) --logtostderr=false --stderrthreshold=ERROR
	@go run ./cmd/licences -save $(LICENSES_DIR)

# Removes the built binaries and saved licenses (dist/).
clean-bin:
	@echo ">> Cleaning old distributables"
	@rm -rf dist

# Deletes every generated Go file; `make generate` rebuilds them.
go-clean:
	@echo ">> Cleaning go generated code"
	@find . -type f \( -name '*.gen.go' -o -name '*.enum.go' \) -delete

# Fails when Go is not installed; the other Go targets depend on it.
go-check:
	@[ "${GO}" ] || ( echo ">> Go is not installed"; exit 1 )

# Downloads the Go modules, tools included.
go-deps: go-check
	@echo ">> Installing go dependencies..."
	@go mod download

# Runs the //go:generate directives.
go-generate: go-check
	@echo ">> Generating go code.."
	@go generate busypeople.tech/cli/...

# Writes the command reference (docs/reference) from the commands of bp; it is
# committed, and a test fails when it is out of date.
reference: go-check
	@echo ">> Writing the command reference"
	@go run ./cmd/reference -markdown docs/reference

# Formats the Go code with go fmt, then with golangci-lint's formatters.
go-format: go-check
	@echo ">> Formatting go code (go fmt)"
	@go fmt ./...
	@echo ">> Formatting go code (golangci-lint)"
	@go tool golangci-lint fmt -c configs/golangci.yaml ./...

# Formats, checks that go.mod and go.sum are tidy, runs golangci-lint, then
# the custom vet tools (funclayout: exported declarations before unexported
# ones).
go-lint: go-format
	@echo ">> Checking go modules (tidy)"
	@go mod tidy -diff
	@echo ">> Linting go code"
	@go tool golangci-lint run --path-mode=abs -c configs/golangci.yaml ./...
	@echo ">> Running custom vet tools"
	@go vet -vettool=$$(go tool -n busypeople.tech/cli/cmd/analysis/funclayout) ./...

# Checks that the module cache still holds what go.sum lists (slow: run by
# hand).
verify-modules: go-check
	@echo ">> Verifying the module cache"
	@go mod verify

# Known vulnerabilities in the code bp calls (govulncheck).
go-vuln: go-check
	@echo ">> Checking for known vulnerabilities"
	@go tool govulncheck ./...

# Runs the tests, with the race detector; JUNIT_FILE, when set, receives a
# JUnit report (CI).
go-test: go-check
	@echo ">> Running go tests"
	@go tool gotestsum --junitfile "$${JUNIT_FILE:-/dev/null}" --format pkgname -- -race -vet off -timeout 2m ./...

# Runs bp beside the real web app and server, in Docker (internal/e2e): not
# part of checks. BP_E2E_SERVER_IMAGE and BP_E2E_WEB_IMAGE try other
# versions; what the browser showed when it failed is in dist/e2e.
e2e: go-check
	@echo ">> Running the end-to-end tests"
	@command -v docker > /dev/null || ( echo ">> Docker is not installed"; exit 1 )
	@mkdir -p dist/e2e
	@BP_E2E=1 go test -race -vet off -count=1 -timeout 10m -v -artifacts -outputdir "$(CURDIR)/dist/e2e" ./internal/e2e

# Writes coverage.out and prints the coverage per function, generated code
# and the developer tools excluded.
go-cover: go-check
	@echo ">> Generating test coverage file"
	@go test $$(go list ./... | grep -v -E '/testhelpers|busypeople.tech/cli/cmd/(analysis|githooks|reference|xgettext|locales-update)') \
		-coverprofile=coverage.out
	@grep -v -E '\.gen\.go|\.enum\.go' coverage.out > coverage.filtered.out
	@go tool cover -func=coverage.filtered.out

# Serves the Go documentation of the code on http://localhost:6060.
go-doc: go-check
	@echo ">> Launching go doc server on http://localhost:6060"
	@go doc -http=localhost:6060

# Checks the shell scripts: hooks, CI scripts, scripts/.
shell-lint:
	@echo ">> Checking shell scripts"
	@command -v shellcheck > /dev/null || ( echo ">> shellcheck is not installed (brew install shellcheck)"; exit 1 )
	@shellcheck $(SHELL_SCRIPTS)

# Checks the shell completion in real shells (scripts/completion): bash and
# zsh here, fish and pwsh here or in Docker. Not part of checks: it may need
# Docker and the network.
completion-check: go-check
	@echo ">> Checking the shell completion"
	@bash scripts/completion/check.sh

# Checks the signed Linux packages and their repositories, installed in
# Debian and Fedora containers (scripts/packages). Not part of checks: it
# needs Docker and the network. It rebuilds dist/.
packages-check: go-check
	@echo ">> Checking the Linux packages"
	@bash scripts/packages/check.sh

# Extracts the translatable strings into the .pot files, then merges them
# into the .po files of locales/. Needs GNU gettext (msginit, msgmerge,
# msgattrib, msgfilter).
i18n-update:
	@echo ">> Updating pot files for sources ..."
	@go tool xgettext .
	@echo ">> Updating po files ..."
	@go tool locales-update locales

# Fails when the catalogs are out of date with the code (run make
# i18n-update and commit them), when a catalog does not compile, or when a
# translation is missing (the source locale's catalog excepted: its empty
# entries mean the source text).
i18n-check: i18n-update
	@echo ">> Checking the catalogs"
	@if [ -n "$$(git status --porcelain -- locales)" ] && \
		! git diff --quiet -I 'POT-Creation-Date|PO-Revision-Date' -- locales; then \
		git diff --stat -I 'POT-Creation-Date|PO-Revision-Date' -- locales; \
		echo ">> The catalogs are out of date: run make i18n-update and commit them"; \
		exit 1; \
	fi
	@for po in locales/*/*.po; do \
		msgfmt --check -o /dev/null "$$po" || exit 1; \
		case "$$po" in locales/en_US/*) continue ;; esac; \
		if msgattrib --untranslated --no-obsolete --no-wrap "$$po" | grep -q '^msgid "[^"]'; then \
			echo ">> $$po has untranslated entries:"; \
			msgattrib --untranslated --no-obsolete --no-wrap "$$po" | grep '^msgid "[^"]'; \
			exit 1; \
		fi; \
	done

temp 	= $(subst /, ,$@)
os 		= $(word 1, $(temp))
arch 	= $(word 2, $(temp))
ext     = $(shell if [ "$(os)" = "windows" ]; then echo ".exe"; fi)

# One target per platform (linux/amd64, darwin/arm64, ...): builds
# dist/bp-<os>-<arch> with the version, stripped and without local paths.
$(PLATFORMS): go-check licences-generate
	@echo ">> Building bp for $(os)/$(arch) ..."
	@CGO_ENABLED=0 GOOS=$(os) GOARCH=$(arch) go build -trimpath -ldflags "-s -w $(LDFLAGS)" \
		-o "dist/bp-$(os)-$(arch)$(ext)" ./cmd/bp

# Builds bp for every platform.
go-build: $(PLATFORMS)

# Installs bp into $(go env GOBIN), or $(go env GOPATH)/bin, to try it.
install: go-check licences-generate
	@echo ">> Installing bp ($(VERSION)-$(BUILD))"
	@go install -trimpath -ldflags "$(LDFLAGS)" ./cmd/bp

# Builds the release artifacts locally, publishing nothing (GoReleaser:
# archives, deb and rpm packages, checksums in dist/). Uses goreleaser when
# installed, GORELEASER_VERSION through go run otherwise. The rpm packages and
# the checksums are signed with GPG_KEY_FILE only (packaging/signing-key.sh).
snapshot: go-check
	@echo ">> Building a snapshot release into dist/"
	@if command -v goreleaser > /dev/null; then \
		goreleaser release --snapshot --clean $(if $(GPG_KEY_FILE),,--skip=sign) -f packaging/goreleaser.yaml; \
	else \
		go run github.com/goreleaser/goreleaser/v2@$(GORELEASER_VERSION) release --snapshot --clean \
			$(if $(GPG_KEY_FILE),,--skip=sign) -f packaging/goreleaser.yaml; \
	fi

# Regenerates CHANGELOG.md from the commits. With NEXT_TAG (v1.2.3), the
# unreleased commits go under that version.
changelog:
	@echo ">> Updating changelog ..."
	@go tool git-chglog -c configs/git-chglog.yml $(if $(NEXT_TAG),--next-tag $(NEXT_TAG)) -o CHANGELOG.md

# Prints the changelog section of one release (TAG, the latest tag by
# default), without its heading: the notes of its GitHub release.
release-notes:
	@go tool git-chglog -c configs/git-chglog.yml $(or $(TAG),$(VERSION)) | \
		awk -v tag='$(or $(TAG),$(VERSION))' ' \
			/^## / { if (index($$0, "[" tag "]") || index($$0, "## " tag " ")) { on = 1; next } else if (on) exit } \
			/^\[/ { if (on) exit } \
			on' | sed -e '/./,$$!d'

# Saves the third-party licenses, then builds bp for every platform.
build: licenses go-build
# Removes the built binaries and the generated code.
clean: clean-bin go-clean
# Downloads the Go modules.
deps: go-deps
# Generates all the code, then the command reference, and formats the code.
generate: go-generate reference go-format
# Formats the Go code.
format: go-format
# All the checks of CI's lint job.
lint: check-generated go-lint license-check i18n-check shell-lint
# Sets up a fresh clone: hooks, modules, generated code.
prepare: install-hooks clean go-deps generate
# Runs the tests.
test: go-test
# Writes and prints the test coverage.
cover: go-cover
# What CI runs, and what to run before each commit until the repository is
# published: lint, test, known vulnerabilities, builds of every platform.
checks: generate lint test go-vuln go-build
# Same as checks.
ci: checks
