# Contributing to RHCS Terraform Provider
The RHCS (Red Hat Cloud Services) provider is maintained by a team within Red Hat.
This document contains instructions about how to contribute and how the RHCS provider works.
It was targeted to developers who want to help improve the provider, and does not intended for users of the provider.

Please read this document and follow this guide to ensure your contribution will be accepted as fast as possible.

## Communication

For internal Red Hat contributors: post your PR link and Jira story in `#forum-rosa-service-engineering` and ping `@rosa-cli-tf-devs` on Red Hat Slack.

## AI assistants

| Location | Purpose |
|----------|---------|
| [`developer-docs/`](developer-docs/) | Tool-agnostic guardrails: architecture, resources/data sources, testing, security, breaking changes, docs/examples |
| [`AGENTS.md`](AGENTS.md) | Agent hub (links to **`developer-docs/`**), skills, workflow; commands live in **`CONTRIBUTING.md`** |
| [`CLAUDE.md`](CLAUDE.md), [`GEMINI.md`](GEMINI.md) | One-line pointers to [`AGENTS.md`](AGENTS.md) (names match Claude Code / Gemini CLI defaults) |

**HashiCorp Terraform skills** (optional): [terraform skills in agent-skills](https://github.com/hashicorp/agent-skills/tree/main/terraform) — e.g. **terraform-provider-development**, **terraform-test**, **terraform-style-guide**. If a skill conflicts with **`CONTRIBUTING.md`** or **`developer-docs/`**, those win (see [`AGENTS.md`](AGENTS.md)).

## Feature process

For all new features and changes, the CLI serves as our design source of truth, meaning any corresponding provider PRs will be placed on hold until the CLI PR is approved and merged. Use the existing `/hold` mechanism on your PR and reference the upstream CLI PR it depends on.

## Contributing Code Guidelines
To begin with, we appreciate your enthusiasm for contributing to RHCS Provider.
If you have any questions or uncertainties, feel free to reach out for help.

### 1. Report an issue
You can report us issues, documentation, bug fixes, code and feature requests.
Issues can be open [here](https://github.com/terraform-redhat/terraform-provider-rhcs/issues), as well as feature requests. Please look though the list of open issues before opening a new
issue. If you find an open issue you have encountered and can provide additional information, please feel free to join the conversation.

Code contributions are done by opening a pull request (PR). Please be sure that your PR is linked to an open issue/feature-request.

### 2. Development Environment
* [Terraform](https://www.terraform.io/) (the repository default, and the CLI CI uses) or [OpenTofu](https://opentofu.org/) - the formatting targets need a Terraform-compatible CLI. CI pins the Terraform version through `TERRAFORM_VERSION` in `build/Dockerfile.ci`.
  - `make` detects the CLI and exports it as `TF_BIN`: `terraform` when it is on the `PATH`, otherwise `tofu`. Override the choice with `make TF_BIN=/path/to/cli <target>`.
  - When `make` falls back to OpenTofu it prints a warning once per invocation, because CI runs Terraform and the two can differ in rare cases. Install Terraform, or set `TF_BIN`, to match CI exactly.
* [golang](https://go.dev/) - use the version declared in `go.mod` to build the provider plugin
  - You also need to correctly setup a `GOPATH`, as well as adding `$GOPATH/bin` to your `$PATH`.
  - Fork and clone the repository to `$GOPATH/src/github.com/terraform-redhat/terraform-provider-rhcs` by the `git clone` command
  - Create a new branch `git switch -c <branch-name>`
  - Run `go mod download` to download all the modules in the dependency graph.
  - Install [pre-commit](https://pre-commit.com/#install)
  - BEFORE YOUR FIRST COMMIT IN A NEW CLONE, YOU MUST RUN `make install-hooks`.
  - Try building the project by running `make build`

### 3. Make your changes with a Coding Style
Use the repository formatting helpers before committing:

```shell
make fmt         # formats Go import order and syntax plus Terraform files under examples/ and tests/, then fails if rewrites were needed
make fmt-staged  # formats staged Go import order and syntax plus staged Terraform files under examples/ and tests/, then fails if rewrites were needed
make fmt-check   # verifies Go import order/formatting plus Terraform formatting without rewriting files
make lint        # runs the pinned golangci-lint v2 configuration used by CI
make docs-lint  # runs Vale with the repo's custom style only (inclusive terminology); see .vale.ini
```

Keep the code clean and readable. Functions should be concise, exit the function as early as possible.
Best coding standards for golang can be found [here](https://go.dev/doc/effective_go).

### Required local hooks

This repository uses [pre-commit](https://pre-commit.com/) to manage git hooks. BEFORE YOUR FIRST COMMIT IN A CLONE, YOU MUST:

1. Install `pre-commit` following the [official installation guide](https://pre-commit.com/#install)
2. Run `make install-hooks` to configure the hooks

YOU MUST LET THE LOCAL HOOKS RUN ON EVERY COMMIT AND PUSH. DO NOT BYPASS LOCAL HOOKS.

The hooks are configured in `.pre-commit-config.yaml` (source of truth for hook IDs and stages):

- `pre-commit` / `commit-msg` / `pre-push` stages — see that file for what each hook runs
- `pre-push` runs the same checks as `make pre-push-checks` (`make run-checks -- pre-push --list-steps`)
- `pre-push` runs against committed content and blocks when staged or unstaged tracked changes are present
- `verify-gitleaks` runs the secret scan on every push, including a push that changes only documentation
- `pre-push-checks` is skipped when a push touches only hand-written Markdown outside `docs/`, or only `renovate.json`; `docs/` is generated from schema descriptions, so a change there still runs the fast checks
- `docs-lint` runs Vale when a push touches Markdown or another format that `.vale.ini` covers
- Checks are fail-fast: execution stops at the first failing step
- Never bypass security hooks. `pre-push-checks` (and Prow `ci/prow/pre-push-checks`) re-runs Gitleaks so PRs remain gated.

To manually run all hooks on all files:
```shell
pre-commit run --all-files
```

This covers only the `pre-commit` stage. The `commit-msg` hook cannot be exercised manually because it requires a commit message file that git creates during `git commit` — without it the script exits 0 unconditionally. The `pre-push` stage can be run explicitly:
```shell
pre-commit run --all-files --hook-stage push
```

To update hook versions:
```shell
pre-commit autoupdate
```

#### Migrating from the legacy `.githooks` system

If you previously set `core.hooksPath=.githooks` in a local clone, run `make install-hooks` — it will automatically unset that configuration and install the pre-commit hooks in its place. No manual cleanup is needed.

### 4. Test your changes and use the CI (Pre Merge)

The provider uses four automated test layers before merge:

| Layer | Command | What it exercises |
|-------|---------|-------------------|
| **Unit** | `make unit-test` | Validators, plan modifiers, mapping, and helpers in `provider/` and `internal/` |
| **Subsystem** | `make subsystem-test` | Terraform plan/apply against a mock OCM API (`subsystem/`) |
| **Utils** | `make e2e-unit-test` | Unit tests for e2e harness helpers under `tests/utils/` |
| **E2e** | `make e2e_test` | Real clusters on OpenShift CI — **not** required for every PR |

Run unit, subsystem, and utils tests locally with:

```shell
make test
```

#### Pre-merge requirements

`make pre-push-checks` (also run by the pre-push git hook and GitHub Actions) verifies:

- Formatting, build, generated files, lint, docs-lint, and license headers
- **`make check-subsystem-registry`** — every registered resource and data source type must be referenced in `subsystem/` tests, or listed in `hack/subsystem-registry-allowlist.yaml` with a ticket and reason; **new types** added on the branch must include a subsystem test
- **`make test`** — unit, subsystem, and utils suites pass

See [`developer-docs/testing.md`](developer-docs/testing.md) for when to add unit versus subsystem tests.

#### When to add which test

| Change | Required test |
|--------|----------------|
| New or changed **resource or data source** | **Subsystem** test under `subsystem/classic/` or `subsystem/hcp/` |
| New or changed **validation, plan modifiers, or helpers** (Go code) | **Unit** test in the same package (`*_test.go`) |
| **Schema / ConfigValidators** (plan-time errors) | **Unit** and/or **one** subsystem test expecting plan/apply failure — avoid duplicating the same cases in both layers |

Unit tests for validators and helpers are required by review policy and the PR testing checklist; they are **not** enforced by an automated coverage percentage gate.

#### Optional coverage tools (not merge gates)

These commands help locally; CI and pre-push do not enforce them:

| Command | Purpose |
|---------|---------|
| `make unit-test-coverage` | Package-level unit coverage for `provider/` and `internal/`; produces `coverage.out` for `go tool cover -html=coverage.out` |
| `make coverage-changed-files` | Changed-line unit coverage compared to merge base with `main` (gocovdiff, 80% threshold). **Does not include subsystem tests.** Useful before large refactors; not required to merge |

Pre-merge quality for provider behavior relies on **`make test`** (unit + subsystem + utils) and **`make check-subsystem-registry`** for registered types.

Use these commands before pushing:

```shell
make basic-checks      # convenience flow: starts with make fmt and may stop after rewrites so you can review/stage
make pre-push-checks   # exact non-mutating verification used by the pre-push hook
```

`make basic-checks` and `make pre-push-checks` run the verification steps defined in
`hack/run-checks.sh` (wired from the Makefile). To list the current steps without running them:

```shell
make run-checks -- basic --list-steps
make run-checks -- pre-push --list-steps
```

`make lint` uses the repo's pinned `golangci-lint` v2 configuration.
`make docs-lint` runs the pinned [Vale](https://docs.vale.sh/) CLI with only the custom inclusive-language rules under `styles/InclusiveLanguage/` (general Vale styles and packages are not used). Building Vale uses `CGO_ENABLED=1` and requires a C compiler toolchain on the first install.

#### CI container images and Go version bumps

This repository uses **OpenShift ci-operator** (config in `openshift/release`) and **Konflux** (`.tekton/`). See [`AGENTS.md`](AGENTS.md) for which Dockerfile maps to which job type.

When bumping the Go version, update these together so compile, presubmits, E2E builds, and product images stay aligned:

- `go.mod` (`go` directive)
- `renovate.json` — `gomod.constraints.go` (must match `go.mod` so Renovate `gomodTidy` PRs succeed)
- `Dockerfile`, `Dockerfile.clients`, `build/Dockerfile.ci`, `build/ci-tf-e2e.Dockerfile`, `build/custom-ci-build-root.Dockerfile` — `ubi10/go-toolset` image tag (keep `Dockerfile.clients` and `build/Dockerfile.ci` in sync until root `Dockerfile.clients` is deleted)
- `.ci-operator.yaml` — `build_root_image` imagestream (`namespace` / `name` / `tag`). This now drives only the two e2e variants, which still use `from_repository: true`; the main config switched to `project_image.dockerfile_path`, so Go for build_root/Snyk comes from `build/custom-ci-build-root.Dockerfile`. Point `build_root_image` at an `ocp/builder` tag that actually exists and carries a Go at least as new as `go.mod`: as of the Go 1.27.5 bump `ocp/builder` does publish `rhel-9-golang-1.27-openshift-5.2` and `rhel-10-golang-1.27-openshift-5.2`, but both ship Go 1.27.4, so neither satisfies `go 1.27.5` and the pin stays on `rhel-9-golang-1.26-openshift-4.23`. The e2e runner image compiles the provider in its own `ubi10/go-toolset` builder stage, so that tag does not gate the e2e Go version
- `templates/index.md.tmpl` — the `GoLang version N.M or newer` prerequisite, then regenerate `docs/` with `make docs` (the generated-files check enforces it)
- `TERRAFORM_VERSION` in `Dockerfile.clients` / `build/Dockerfile.ci` when `terraform fmt` checks need a newer Terraform CLI

Sibling checklist for the ROSA CLI: `openshift/rosa` `AGENTS.md`.

`make verify-govulncheck` scans the module for known Go vulnerabilities using the pinned
[govulncheck](https://go.dev/doc/security/vuln/) tool. It runs two passes:

- **Source mode** (`./...`) for reachable dependency CVEs in the codebase (including tests).
- **Binary mode** (`terraform-provider-rhcs`) for stdlib/toolchain CVEs in the compiled provider artifact.

The check is enforced by the optional Prow presubmit `govulncheck` (context `ci/prow/govulncheck`) and is **not** part of
`pre-push-checks`. It complements the optional Snyk `security` presubmit.

When a vulnerability has no fix available, or a fix cannot be adopted yet (for example
a stdlib fix that requires a newer Go toolchain), add an entry to `.govulncheck-ignore.yaml`
with the GO ID, exact module path, and reason. Remove entries once the fix is adopted.

The ignore wrapper requires `jq` to parse govulncheck JSON output. Provider Prow jobs use the
`terraform-provider-rhcs-clients` image (`build/Dockerfile.ci`), which includes `jq` as a system
package. For local runs, install `jq` if it is not already available. `yq` is optional; the
wrapper falls back to awk when `yq` is not installed.

`make verify-gitleaks` scans the working tree for hard-coded secrets using the pinned
[gitleaks](https://github.com/gitleaks/gitleaks) release (`GITLEAKS_VERSION` in the Makefile).
The pre-commit hook pins the matching commit SHA (`# frozen: <tag>` in
`.pre-commit-config.yaml`). Configuration lives in `.gitleaks.toml` (extends upstream
defaults plus provider-specific rules/allowlists).

The scan is part of `make pre-push-checks` (and therefore Prow `ci/prow/pre-push-checks`) and
also runs as a blocking pre-commit hook. Prefer fixing findings. For justified mocks/fixtures
only, add a documented allowlist entry in `.gitleaks.toml` — never disable the scan. Renovate
is configured to bump the Makefile release tag and the pre-commit SHA together.

FYI: Terraform module repos already run gitleaks inside `make security-check` / Prow
`ci/prow/security-check`; that is separate from this provider gate.

### 5. Manual testing and debugging using the locally compiled RHCS Provider binary
Manual testing should be performed before opening a PR to ensure there isn't any regression behavior in the provider. You can find [here an example for that](https://github.com/terraform-redhat/terraform-rhcs-rosa/tree/main/examples/rosa-classic-public-with-unmanaged-oidc)

### Terraform resource PR verification

For every PR that changes Terraform provider or E2E/harness code, copy and complete the [PR Verification Template](developer-docs/verification_template.md) in a PR comment. Every test case and required output in the template is mandatory. Skip a test only when it cannot apply, and record a specific technical justification in **Note / Blockers**; do not leave checklist items or required outputs blank. Redact sensitive values in all posted logs, state output, and CLI output as `REDACTED`. Then use the appropriate [`/verified` command](https://docs.ci.openshift.org/architecture/jira/#verified-command-examples) in a PR comment. Use `/verified by <test name>, @github_username` for completed pre-merge verification; use `/verified later @github_username` only when post-merge verification is required.

After compiling the RHCS provider, debugging terraform provider can be difficult. But here are a some tips to make your life easier.

First, Make sure you are using your local build of the provider. `make install` will compile the project and place the binary in the local `~/.terraform/` folder.
You can then use that build in your manifests by pointing the provider to that location as such:
```
terraform {
  required_providers {
    rhcs = {
      source  = "terraform.local/local/rhcs" # points the provider to your local build
      version = ">= 1.1.0"
    }
  }
}
```
Use the `tflog` for println debugging:
```go
    tflog.Debug(ctx, msg)
```
Set environment variable `TF_LOG` to one of the log levels (`TRACE`, `DEBUG`, `INFO`, `WARN`, `ERROR`). This will result in a more verbose output that can help you identify issues.

### 6. Commit Messages

Be sure to practice good git commit hygiene as you make your changes. Tide squash-merges pull requests, so each pull
request lands as a single commit. Prefer one commit per pull request: amend and force-push your branch for follow-up
changes instead of adding fixup commits, and give reviewers context in the pull request description. We strive to follow
[conventional commits](https://www.conventionalcommits.org/en/v1.0.0/#summary).

The commit message should follow this template:
```shell
[JIRA-TICKET] | [TYPE][(scope)][!]: <MESSAGE>

[optional BODY]

[optional FOOTER(s)]
```

Supported JIRA ticket formats: `OCM-XXXXX` or `ROSAENG-XXXX`

The commit contains the following structural types, to communicate your intent:

- `fix:` a commit of the type fix patches a bug in your codebase (this correlates with PATCH in Semantic Versioning).
- `feat:` a commit of the type feat introduces a new feature to the codebase (this correlates with MINOR in Semantic
  Versioning).

Types other than `fix:` and `feat:` are allowed:
- `build`: Changes that affect the build system or external dependencies
- `ci`: Changes to our CI configuration files and scripts
- `docs`: Documentation only changes
- `perf`: A code change that improves performance
- `refactor`: A code change that neither fixes a bug nor adds a feature
- `style`: Changes that do not affect the meaning of the code (white-space, formatting, missing semi-colons, etc)
- `test`: Adding missing tests or correcting existing tests

Use `feat` or `fix` for user-visible functionality or behavior changes, including
changes to defaults and interactive behavior. Do not label these changes `chore`.
Reserve `chore` for internal maintenance with no user-facing behavior change; use
`chore(deps)` for dependency updates that should appear in release notes.

Mark breaking commits with `!` after the type or scope (for example,
`feat(cluster)!: change a default`) or a `BREAKING CHANGE:` footer. When applicable,
include the actual impact and migration instructions in that footer, not just a
generic warning. For example:

```text
ROSAENG-1234 | fix!: remove the old configuration attribute

BREAKING CHANGE: old_config was removed; use config instead.
```

Reviewers should verify that the commit type reflects user-visible impact and that
breaking changes explain any required migration. This is contributor and review
guidance, not automated semantic-impact enforcement.

[!IMPORTANT]
DCO Sign-off Required: Every commit must include a Developer Certificate of Origin (DCO) sign-off line (Signed-off-by: Name <email>). Use git commit -s when committing.

### 7. Release Process and Changelog Automation

The changelog is automatically generated using [git-cliff](https://git-cliff.org/) configured via `cliff.toml`. Only the `CHANGELOG.md` in the `main` branch contains the complete changelog history.

**Workflow:**
1. Push a release tag (`v1.7.3`) to trigger the automation
2. GitHub Actions automatically generates the changelog from the previous release tag
3. A PR is created to `main` with the new changelog entry, labeled `changelog` to be reviewed.

When a release has breaking commits, a BREAKING CHANGES section appears immediately
below its heading, before FEATURES. Each breaking commit appears only there, with
its impact and migration details when provided. The section is omitted when empty.
Other commits are grouped by conventional commit type into FEATURES, ENHANCEMENTS
(including Bug fixes, Documentation, and Dependencies), and other categories.
Ordinary maintenance types (`test`, `ci`, `build`, `chore`) and internal scopes
(`ci`, `test`, `e2e`) are excluded, except for breaking commits and `chore(deps)`
dependency release notes. Internal scopes still exclude nonbreaking commits.

These conventions apply to future commits; published CHANGELOG entries are not
retroactively regenerated. Historical user-facing commits labeled `chore` can be
omitted by the current filtering policy, so reviewers should account for that
tradeoff when inspecting historical previews.

**Manual Changelog Generation:**
```bash
# Generate changelog for a specific release range
git-cliff <previous-tag>..<current-tag> --prepend CHANGELOG.md

# Example:
git-cliff v1.7.2..v1.7.3 --prepend CHANGELOG.md
```

## Related Documentation Links
* [RHCS rosa module](https://github.com/terraform-redhat/terraform-rhcs-rosa) - for creating ROSA clusters much more easily.
* [RHCS rosa HCP module](https://github.com/terraform-redhat/terraform-rhcs-rosa-hcp/) -  for creating ROSA HCP clusters much more easily.
* [ROSA project](https://docs.openshift.com/rosa/welcome/index.html) - RedHat Openshift Service on AWS (ROSA)
* [OpenShift Cluster Management API](https://api.openshift.com/) - Since the RHCS provider uses OpenShift APIs.
* [Terraform Plugin Framework](https://developer.hashicorp.com/terraform/plugin/framework) documentation. RHCS provider is leveraging this framework heavily.
* [Debugging Terraform](https://developer.hashicorp.com/terraform/internals/debugging) - More info about Terraform Logging and Debugging
* [Terraform Language Documentation](https://developer.hashicorp.com/terraform/language) - Information about Terraform resources and data sources.
