#
# Copyright (c) 2021 Red Hat, Inc.
#
# Licensed under the Apache License, Version 2.0 (the "License");
# you may not use this file except in compliance with the License.
# You may obtain a copy of the License at
#
#   http://www.apache.org/licenses/LICENSE-2.0
#
# Unless required by applicable law or agreed to in writing, software
# distributed under the License is distributed on an "AS IS" BASIS,
# WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
# See the License for the specific language governing permissions and
# limitations under the License.
#

# Disable CGO so that we always generate static binaries:
SHELL := bash

export CGO_ENABLED=0
export GOTOOLCHAIN=auto
unexport GOROOT
export version=""

ifeq ($(shell go env GOOS),windows)
	BINARY=terraform-provider-rhcs.exe
	DESTINATION_PREFIX=$(APPDATA)/terraform.d/plugins
	BIN_EXT=.exe
else
	BINARY=terraform-provider-rhcs
	DESTINATION_PREFIX=$(HOME)/.terraform.d/plugins
	BIN_EXT=
endif
RHCS_LOCAL_DIR=$(DESTINATION_PREFIX)/terraform.local/local/rhcs

GO_ARCH=$(shell go env GOARCH)
TARGET_ARCH=$(shell go env GOOS)_${GO_ARCH}
LOCALBIN ?= $(CURDIR)/bin
LOCALBIN_ABS := $(abspath $(LOCALBIN))
RUN_CHECKS_SCRIPT := ./hack/run-checks.sh

GCI_VERSION ?= v0.14.0
GOLANGCI_LINT_VERSION ?= v2.14.0
VALE_VERSION ?= v3.24.0
ADDLICENSE_VERSION ?= v1.2.0
GOVULNCHECK_VERSION ?= v1.1.4
# Release tag for the binary used by make verify-gitleaks. Pre-commit pins the
# matching commit SHA in .pre-commit-config.yaml (# frozen: <same tag>).
# renovate: datasource=github-releases depName=gitleaks/gitleaks
GITLEAKS_VERSION ?= v8.30.1
GITLEAKS_CONFIG ?= .gitleaks.toml

GCI := $(LOCALBIN)/gci$(BIN_EXT)
GINKGO := $(LOCALBIN)/ginkgo$(BIN_EXT)
MOCKGEN := $(LOCALBIN)/mockgen$(BIN_EXT)
GOLANGCI_LINT := $(LOCALBIN)/golangci-lint$(BIN_EXT)
VALE := $(LOCALBIN)/vale$(BIN_EXT)
ADDLICENSE := $(LOCALBIN)/addlicense$(BIN_EXT)
GOVULNCHECK := $(LOCALBIN)/govulncheck$(BIN_EXT)
GITLEAKS := $(LOCALBIN)/gitleaks$(BIN_EXT)

LINT_OUTPUT_FLAGS ?=
GO_SOURCE_TARGETS := main.go build internal logging provider subsystem tests tools
LINT_TARGETS := ./ ./build/... ./internal/... ./logging/... ./provider/... ./tests/...

# Import path of the project:
import_path:=github.com/terraform-redhat/terraform-provider-rhcs
GCI_FLAGS := -s standard -s default -s "prefix(k8s)" -s "prefix(sigs.k8s)" -s "prefix(github.com)" -s "prefix(gitlab)" -s "prefix($(import_path))" --custom-order --skip-generated --skip-vendor

# Version of the project:
version=$(shell git describe --abbrev=0 | sed 's/^v//' | sed 's/-prerelease\.[0-9]*//')
commit:=$(shell git rev-parse --short HEAD)
git_status:=$(shell git status --porcelain)
REL_VER=$(version)

# Set the linker flags so that the version will be included in the binaries:
ldflags:=\
	-X $(import_path)/build.Version=$(version) \
	-X $(import_path)/build.Commit=$(commit) \
	$(NULL)

$(LOCALBIN):
	mkdir -p "$(LOCALBIN)"

.PHONY: $(GCI) $(GINKGO) $(MOCKGEN) $(GOLANGCI_LINT) $(VALE) $(ADDLICENSE) $(GOVULNCHECK)

$(GCI): | $(LOCALBIN)
	GOBIN="$(LOCALBIN_ABS)" go install github.com/daixiang0/gci@$(GCI_VERSION)

$(GINKGO): | $(LOCALBIN)
	GOBIN="$(LOCALBIN_ABS)" go install -mod=mod github.com/onsi/ginkgo/v2/ginkgo@$$(go list -m -f '{{.Version}}' github.com/onsi/ginkgo/v2)

$(MOCKGEN): | $(LOCALBIN)
	GOBIN="$(LOCALBIN_ABS)" go install -mod=mod go.uber.org/mock/mockgen@$$(go list -m -f '{{.Version}}' go.uber.org/mock)

$(GOLANGCI_LINT): | $(LOCALBIN)
	GOBIN="$(LOCALBIN_ABS)" go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(GOLANGCI_LINT_VERSION)

$(VALE): | $(LOCALBIN)
	CGO_ENABLED=1 GOBIN="$(LOCALBIN_ABS)" go install github.com/vale-cli/vale/v3/cmd/vale@$(VALE_VERSION)

$(ADDLICENSE): | $(LOCALBIN)
	GOBIN="$(LOCALBIN_ABS)" go install github.com/google/addlicense@$(ADDLICENSE_VERSION)

$(GOVULNCHECK): | $(LOCALBIN)
	GOBIN="$(LOCALBIN_ABS)" go install golang.org/x/vuln/cmd/govulncheck@$(GOVULNCHECK_VERSION)

$(GITLEAKS): $(LOCALBIN)/.gitleaks-$(GITLEAKS_VERSION).stamp

$(LOCALBIN)/.gitleaks-$(GITLEAKS_VERSION).stamp: | $(LOCALBIN)
	bash hack/install-gitleaks.sh "$(GITLEAKS_VERSION)" "$(LOCALBIN_ABS)"
	@rm -f "$(LOCALBIN)"/.gitleaks-*.stamp
	@touch "$@"

.PHONY: build
build:
	go build -ldflags="$(ldflags)" -o ${BINARY}

.PHONY: install
install: clean build
	platform=$$(terraform version -json | jq -r .platform); \
	extension=""; \
	if [[ "$${platform}" =~ ^windows_.*$$ ]]; then \
		extension=".exe"; \
	fi; \
	if [ -z "${version}" ]; then \
    	version="0.0.2"; \
    fi; \
    dir="$(RHCS_LOCAL_DIR)/$${version}/$(TARGET_ARCH)"; \
	file="terraform-provider-rhcs$${extension}"; \
	mkdir -p "$${dir}"; \
	mv ${BINARY} "$${dir}/$${file}"

.PHONY: subsystem-test
subsystem-test: $(GINKGO) install
	$(GINKGO) run \
		--succinct \
		-ldflags="$(ldflags)" \
		-r subsystem

.PHONY: unit-test
unit-test: $(GINKGO)
	$(GINKGO) run \
		--succinct \
		-ldflags="$(ldflags)" \
		-r provider internal/... logging

# Optional local diagnostics — not run by pre-push-checks or CI.
.PHONY: unit-test-coverage
unit-test-coverage: $(GINKGO)
	$(GINKGO) run \
		--succinct \
		--cover \
		--coverprofile coverage.out \
		-ldflags="$(ldflags)" \
		-r provider internal/... logging


.PHONY: test tests
test tests: unit-test subsystem-test e2e-unit-test

.PHONY: fmt_go
fmt_go: $(GCI)
	"$(GCI)" write $(GCI_FLAGS) $(GO_SOURCE_TARGETS)
	gofmt -s -w $(GO_SOURCE_TARGETS)

.PHONY: fmt_go_check
fmt_go_check: $(GCI)
	@test -z "$$("$(GCI)" list $(GCI_FLAGS) $(GO_SOURCE_TARGETS))"
	@test -z "$$(gofmt -s -l $(GO_SOURCE_TARGETS))"

.PHONY: fmt_tf
fmt_tf:
	terraform fmt -recursive examples

.PHONY: fmt_tests
fmt_tests:
	terraform fmt -recursive tests

.PHONY: fmt
fmt:
	./hack/fmt.sh

.PHONY: fmt-staged
fmt-staged:
	./hack/fmt-staged.sh

.PHONY: fmt-check
fmt-check: fmt_go_check
	@for dir in examples tests; do \
		if [ -d "$$dir" ]; then \
			terraform fmt -check -recursive "$$dir" >/dev/null; \
		fi; \
	done

.PHONY: gci
gci: $(GCI)

.PHONY: golangci-lint
golangci-lint: $(GOLANGCI_LINT)

.PHONY: vale
vale: $(VALE)

.PHONY: lint
lint: $(GOLANGCI_LINT)
	"$(GOLANGCI_LINT)" run $(LINT_OUTPUT_FLAGS) $(LINT_TARGETS)

.PHONY: docs-lint
docs-lint: $(VALE)
	@echo "Note: Errors in docs/ must be fixed in schema descriptions (provider/ Go files), then regenerate with 'make docs'"
	@echo "Note: RedHat.Spacing errors are ignored in docs/ - fix them incrementally in schema descriptions"
	"$(VALE)" --minAlertLevel=error --glob='!.vale.ini' .

.PHONY: clean
clean:
	rm -rf "$(RHCS_LOCAL_DIR)" || true

generate: $(MOCKGEN)
	PATH="$(LOCALBIN_ABS):$$PATH" go generate ./...

.PHONY: generate-seaplane
SEAPLANE_REPO ?= https://github.com/openshift-online/rosa-seaplane-api.git
SEAPLANE_BRANCH ?= clientset/v0.1.28

generate-seaplane:
	@echo "Generating Terraform resource code from Seaplane pathbind configuration..."
	@if [ ! -f "provider/seaplane/pathbind-overrides.yaml" ]; then \
		echo "Error: provider/seaplane/pathbind-overrides.yaml not found"; \
		exit 1; \
	fi
	@SEAPLANE_TMPDIR=$$(mktemp -d); \
	PATHBIND_GEN_BIN=$$(mktemp); \
	OUTPUT_DIR=provider/seaplane/generated; \
	trap 'rm -rf "$$SEAPLANE_TMPDIR" "$$PATHBIND_GEN_BIN"' EXIT; \
	echo "Fetching $(SEAPLANE_REPO) ($(SEAPLANE_BRANCH)) to $$SEAPLANE_TMPDIR..."; \
	git -C "$$SEAPLANE_TMPDIR" init --quiet && \
	git -C "$$SEAPLANE_TMPDIR" fetch --depth=1 "$(SEAPLANE_REPO)" "$(SEAPLANE_BRANCH)" && \
	git -C "$$SEAPLANE_TMPDIR" checkout --quiet --detach FETCH_HEAD || exit 1; \
	echo "Building pathbind-gen..."; \
	cd "$$SEAPLANE_TMPDIR/clientset" && go build -o "$$PATHBIND_GEN_BIN" ./cmd/pathbind-gen || exit 1; \
	cd - > /dev/null; \
	echo "Running pathbind-gen in TF mode..."; \
	"$$PATHBIND_GEN_BIN" \
		--mode=tf \
		--draft="$$SEAPLANE_TMPDIR/clientset/pathbind/pathbind-draft.yaml" \
		--overrides=provider/seaplane/pathbind-overrides.yaml \
		--output-dir="$$OUTPUT_DIR" || exit 1; \
	echo "Generated files written to $$OUTPUT_DIR"

.PHONY: docs
docs:
	go run github.com/hashicorp/terraform-plugin-docs/cmd/tfplugindocs generate
	go run github.com/hashicorp/terraform-plugin-docs/cmd/tfplugindocs validate

.PHONY: tools
tools:
	@$(MAKE) --no-print-directory $(GCI) $(GINKGO) $(MOCKGEN) $(GOLANGCI_LINT) $(VALE) $(ADDLICENSE) $(GOVULNCHECK) $(GITLEAKS)

.PHONY: verify-govulncheck govulncheck
verify-govulncheck: $(GOVULNCHECK) build
	GOVULNCHECK_BIN="$(GOVULNCHECK)" ./hack/govulncheck.sh

govulncheck: verify-govulncheck

# Secret scan of the working tree (not full git history). Binary version is
# GITLEAKS_VERSION; pre-commit uses the matching commit SHA. Included in
# pre-push-checks so Prow enforces it.
.PHONY: verify-gitleaks gitleaks
verify-gitleaks: $(GITLEAKS)
	@echo "== Gitleaks secret scan (config=$(GITLEAKS_CONFIG), version=$(GITLEAKS_VERSION)) =="
	@"$(GITLEAKS)" detect --source . --config "$(GITLEAKS_CONFIG)" --no-banner --no-git --redact 100

gitleaks: verify-gitleaks

.PHONY: e2e-unit-test
e2e-unit-test: $(GINKGO)
	$(GINKGO) run \
		--succinct \
		-ldflags="$(ldflags)" \
		-r tests/utils/...

.PHONY: e2e_sanity_test
e2e_sanity_test: $(GINKGO) install
	$(GINKGO) run $(ginkgo_flags) \
		--timeout 5h \
		-r \
		--focus-file ci/e2e/.* \
		-- \
		--token-url=$(test_token_url) \
		--gateway-url=$(test_gateway_url) \
		--offline-token=$(test_token) \
		--openshift-version=$(openshift_version) \
		$(NULL)

.PHONY: e2e_clean_tf_states
e2e_clean_tf_states:
	find tests/tf-manifests -name 'terraform.tfstate*' -exec rm -rf {} \; || true

.PHONY: e2e_clean_tf_vars
e2e_clean_tf_vars:
	find tests/tf-manifests -name 'terraform.tfvars*' -exec rm -rf {} \; || true

.PHONY: e2e_clean_tf_init
e2e_clean_tf_init:
	find tests/tf-manifests -name '.terraform*' -exec rm -rf {} \; || true

.PHONY: e2e_clean_tf
e2e_clean_tf: e2e_clean_tf_init e2e_clean_tf_states e2e_clean_tf_vars

.PHONY: apply_folder
apply_folder: install
	bash ./ci/apply_folder.sh

.PHONY: destroy_folder
destroy_folder: install
	bash ./ci/destroy_folder.sh

.PHONY: binary
binary:
	podman run --pull=always --rm registry.ci.openshift.org/ci/rhcs-tf-bin:latest cat /root/terraform-provider-rhcs > ~/terraform-provider-rhcs && chmod +x ~/terraform-provider-rhcs

.PHONY: e2e_test
e2e_test: $(GINKGO) install
	$(GINKGO) run \
        --label-filter $(LabelFilter)\
        --timeout 5h \
        -r \
        --focus-file tests/e2e/.* \
		$(NULL)

.PHONY: e2e-seaplane
e2e-seaplane: $(GINKGO) install
	$(GINKGO) run \
		--timeout 3h \
		./tests/e2e/seaplane/... \
		$(NULL)

.PHONY: e2e-seaplane-validated
e2e-seaplane-validated: $(GINKGO)
	./hack/run-seaplane-validated.sh

# Optional local diagnostic (gocovdiff on changed provider/internal lines vs main).
.PHONY: coverage-changed-files
coverage-changed-files:
	./hack/coverage-changed-files.sh

.PHONY: check-subsystem-registry
check-subsystem-registry:
	./hack/check-subsystem-registry.sh

.PHONY: check-gen
check-gen:
	@before_unstaged=$$(mktemp); \
	before_staged=$$(mktemp); \
	before_untracked=$$(mktemp); \
	trap 'rm -f "$$before_unstaged" "$$before_staged" "$$before_untracked"' EXIT; \
	git diff --binary --no-ext-diff > "$$before_unstaged"; \
	git diff --cached --binary --no-ext-diff > "$$before_staged"; \
	git ls-files --others --exclude-standard > "$$before_untracked"; \
	$(MAKE) --no-print-directory generate; \
	scripts/assert_no_diff.sh "generate" "$$before_unstaged" "$$before_staged" "$$before_untracked"

.PHONY: install-hooks
install-hooks:
	@if ! command -v pre-commit &> /dev/null; then \
		echo "Error: pre-commit is not installed."; \
		echo "See https://pre-commit.com/#install for installation instructions"; \
		exit 1; \
	fi
	@hooks_path=$$(git config --local core.hooksPath 2>/dev/null || true); \
	if [ "$$hooks_path" = ".githooks" ]; then \
		echo "Detected legacy core.hooksPath=.githooks (from the old hook system)."; \
		echo "Unsetting it so pre-commit hooks are picked up correctly..."; \
		git config --unset core.hooksPath; \
	fi
	@pre-commit install --install-hooks --hook-type pre-commit --hook-type commit-msg --hook-type pre-push
	@echo "Installed pre-commit hooks (pre-commit, commit-msg, pre-push). YOU MUST RUN THESE HOOKS ON EVERY COMMIT AND PUSH."

.PHONY: license-check
license-check: $(ADDLICENSE)
	@echo "Checking for missing license headers..."
	@ADDLICENSE="$(ADDLICENSE)" bash scripts/add-license-header.sh -check

.PHONY: license-add
license-add: $(ADDLICENSE)
	@echo "Adding license headers to files..."
	@ADDLICENSE="$(ADDLICENSE)" bash scripts/add-license-header.sh

.PHONY: license-add-staged
license-add-staged: $(ADDLICENSE)
	@ADDLICENSE="$(ADDLICENSE)" ./hack/license-add-staged.sh

.PHONY: basic-checks
basic-checks:
	@$(RUN_CHECKS_SCRIPT) basic

.PHONY: pre-commit-checks
pre-commit-checks:
	@$(MAKE) --no-print-directory fmt-staged
	@$(MAKE) --no-print-directory license-add-staged

.PHONY: pre-push-checks
pre-push-checks:
	@$(RUN_CHECKS_SCRIPT) pre-push

.PHONY: pre-push-checks-fast
pre-push-checks-fast:
	@$(RUN_CHECKS_SCRIPT) pre-push-fast

.PHONY: run-checks
run-checks:
	@$(RUN_CHECKS_SCRIPT) $(filter-out $@,$(MAKECMDGOALS))

.PHONY: commits/check
commits/check:
	@./hack/commit-msg-verify.sh

RUN_CHECKS_PASSTHROUGH_ARGS := basic pre-push pre-push-fast --dry-run --list-steps -h --help
.PHONY: $(RUN_CHECKS_PASSTHROUGH_ARGS)
$(RUN_CHECKS_PASSTHROUGH_ARGS):
	@:

.PHONY: prepare_release
prepare_release:
	import_path=${import_path} ldflags="${ldflags}" bash ./build/build_multiarch
