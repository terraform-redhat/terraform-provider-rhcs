# Agent Guide — terraform-provider-rhcs

This repository contains the Terraform provider for Red Hat Cloud Services (RHCS), with primary focus on ROSA APIs exposed through OCM.

This guide defines how coding agents should make decisions, implement changes, and decide when to escalate to a human reviewer.

## Preflight: check scope first

**Before planning or implementing any change, read [`SCOPE.md`](SCOPE.md) and apply it to the requested work.** It defines what this provider is for, the AWS and live-cluster boundaries, and what belongs in the ROSA CLI, the composable ROSA modules, or the AWS provider instead.

- If the fit is unclear, ask in an issue before writing code.
- Do not implement a capability outside the documented scope unless the provider maintainers have explicitly approved it in that issue. Record that approval in the issue; an accompanying edit to `SCOPE.md` is not approval on its own.
- Routine fixes, tests, documentation updates, dependency updates, and refactors that preserve supported capabilities do not need separate scope approval.

These three points restate the "How scope changes" section of [`SCOPE.md`](SCOPE.md); keep them aligned. `SCOPE.md` holds the full policy.

Only after the change is in scope, continue with the guidance below.

## Where rules live (avoid drift)

Do **not** duplicate checklists or command lists here. Use one source per concern:

| Topic | When to read | Doc |
|-------|--------------|-----|
| Scope | Whether the work belongs in this provider at all — **read this first** | [`SCOPE.md`](SCOPE.md) |
| Architecture | Any change; Classic versus HCP; ROSA/OCM boundaries | [`developer-docs/architecture.md`](developer-docs/architecture.md) |
| Package layout | New package, file layout, Classic/HCP dirs | [`developer-docs/packages/package-layout.md`](developer-docs/packages/package-layout.md) |
| Shared helpers | `provider/common` or feature `.../common` | [`developer-docs/packages/package-common.md`](developer-docs/packages/package-common.md) |
| Naming | Type or attribute/block names | [`developer-docs/naming.md`](developer-docs/naming.md) |
| Resources | Add or change a resource | [`developer-docs/resources/resource-overview.md`](developer-docs/resources/resource-overview.md) |
| Data sources | Add or change a data source | [`developer-docs/datasources/datasource-overview.md`](developer-docs/datasources/datasource-overview.md) |
| Logging | Provider log statements | [`developer-docs/logging.md`](developer-docs/logging.md) |
| Errors | Diagnostics, warn versus error, API failures and state | [`developer-docs/errors.md`](developer-docs/errors.md) |
| Testing | Unit, subsystem, e2e, registry | [`developer-docs/testing.md`](developer-docs/testing.md) |
| Security | Secrets, Sensitive, Trivy | [`developer-docs/security.md`](developer-docs/security.md) |
| Breaking changes | Schema/behavior/deps; human review | [`developer-docs/breaking-changes.md`](developer-docs/breaking-changes.md) |
| Docs and examples | Generated docs, templates, examples | [`developer-docs/docs-and-examples.md`](developer-docs/docs-and-examples.md) |
| Commits, DCO, changelog | Commit format, sign-off, changelog automation | [`CONTRIBUTING.md`](CONTRIBUTING.md) |
| Commands and PR checks | Before opening a PR | [`CONTRIBUTING.md`](CONTRIBUTING.md) |
| PR submission checklist | Before opening a PR | [`.github/pull_request_template.md`](.github/pull_request_template.md) |

| Source | Use it for |
|--------|------------|
| `SCOPE.md` | What this provider is for, its design principles, the in-scope and out-of-scope areas, the AWS and live-cluster boundaries, and how a scope change is proposed and approved — **scope authority**. |
| `README.md` | Project overview, prerequisites, contributor setup summary, limitations, and links to deeper docs — **read this** for context before changing behavior or docs. |
| `docs/` | Published provider documentation (often **generated** from `templates/` and schema); do not edit generated pages by hand when the workflow requires regeneration — follow `CONTRIBUTING.md`. |
| `examples/` | Runnable Terraform under `examples/` (resources, data sources, guides paths); use for manual checks and as references for HCL style — align with provider schema and HashiCorp Terraform style. |
| `CONTRIBUTING.md` | Commands, hooks, tests, formatting, release, and **Go version bump checklist** — **procedural authority**. |
| `.github/pull_request_template.md` | What to complete on a PR and the **Developer Verification Checklist** — **submission checklist**. |
| [`developer-docs/`](developer-docs/) | Tool-agnostic guardrails: architecture, resources and data sources, naming and code style, testing, security, breaking changes, docs and examples — the **MUST/WHEN/DEFAULT** rules. |
| **`AGENTS.md` (this file)** | ROSA/OCM boundaries, escalation triggers, and **high-level** implementation flow — not step-by-step commands. |

Thin entrypoints `CLAUDE.md` and `GEMINI.md` should only point here to avoid drift.

**Precedence:** `SCOPE.md` is authoritative on whether work belongs in this provider. For everything else, if anything here conflicts with `CONTRIBUTING.md` or [`developer-docs/`](developer-docs/), follow `CONTRIBUTING.md` first, then `developer-docs/`.

**Before opening a PR:** Complete the checklist in `.github/pull_request_template.md`.

## Workflow

1. Confirm the change is in scope — [`SCOPE.md`](SCOPE.md). Then confirm ROSA/OCM support — [`developer-docs/architecture.md`](developer-docs/architecture.md). Before coding a change that existing configurations could notice (including a fix), complete the [compatibility check](developer-docs/breaking-changes.md#compatibility-check).
2. Resource? — [`developer-docs/resources/resource-overview.md`](developer-docs/resources/resource-overview.md). Data source? — [`developer-docs/datasources/datasource-overview.md`](developer-docs/datasources/datasource-overview.md). Follow an analogous package under `provider/`.
3. Tests — [`developer-docs/testing.md`](developer-docs/testing.md); commands in [`CONTRIBUTING.md`](CONTRIBUTING.md).
4. Docs/examples — [`developer-docs/docs-and-examples.md`](developer-docs/docs-and-examples.md).
5. Security — [`developer-docs/security.md`](developer-docs/security.md).
6. Breaking or high-risk? — [`developer-docs/breaking-changes.md`](developer-docs/breaking-changes.md).
7. Commits / DCO / changelog — [`CONTRIBUTING.md`](CONTRIBUTING.md).
8. For any PR that changes Terraform provider or E2E/harness code, post a completed [`developer-docs/verification_template.md`](developer-docs/verification_template.md) as a PR comment and use the appropriate [`/verified` command](https://docs.ci.openshift.org/architecture/jira/#verified-command-examples). Every test case and required output is mandatory; skips require a specific technical justification, and sensitive values must be `REDACTED`.
9. Before PR — [`CONTRIBUTING.md`](CONTRIBUTING.md) and [`.github/pull_request_template.md`](.github/pull_request_template.md).

## Guardrails

- MUST NOT: Document bypassing local hooks or verification gates.
- MUST NOT: Hand-edit `CHANGELOG.md` for ordinary PRs (changelog is automated; see [`CONTRIBUTING.md`](CONTRIBUTING.md)).
- MUST: Prefer existing patterns; keep changes small and reviewable.
- MUST: Keep PR descriptions concrete with reproducible validation steps.
- MUST NOT: Speculate refactors while implementing functional changes.

## CI Container Images

This repo uses **OpenShift ci-operator** (config in `openshift/release`) and **Konflux** (`.tekton/`). Each Dockerfile serves a different job type. Dockerfiles and Go bumps: [CI container images and Go version bumps](CONTRIBUTING.md#ci-container-images-and-go-version-bumps) in **`CONTRIBUTING.md`**.

| Dockerfile | Built by | Used for |
|------------|----------|----------|
| `Dockerfile` | Konflux + Prow (main config) | Shipping provider binary (product); Prow builds it as `terraform-provider-rhcs-release` |
| `Dockerfile.clients` | nothing (superseded) | Former presubmit image; kept only until it is deleted |
| `build/Dockerfile.ci` | Prow (main config, active) | Presubmit: `make pre-push-checks` → image `terraform-provider-rhcs-clients` |
| `build/ci-tf-e2e.Dockerfile` | Prow (e2e variants) | E2E runner; image `rhcs-tf-e2e` |
| `build/custom-ci-build-root.Dockerfile` | Prow (`project_image`, active) | ci-operator `build_root` / src image (clone, image builds, Snyk) |

- Presubmit jobs run inside **`terraform-provider-rhcs-clients`**, built from `build/Dockerfile.ci`: `openshift/release` `...-rhcs-main.yaml` already sets `images.items[].dockerfile_path: build/Dockerfile.ci`.
- Prow E2E runs inside **`rhcs-tf-e2e`** (from `build/ci-tf-e2e.Dockerfile`); step scripts expect `/root/terraform-provider-rhcs`.
- **`.ci-operator.yaml`** pins ci-operator `build_root` to an `ocp/builder` imagestream. It now applies only to the two e2e variants (`...-main__e2e.yaml`, `...-main__e2e-presubmits.yaml`), which still use `build_root: from_repository: true` and also set `binary_build_commands: make install`. The e2e runner image itself compiles the provider in its own `ubi10/go-toolset` builder stage, so the `ocp/builder` Go version does not gate it. Keep the pinned tag to one that exists and carries a Go at least as new as `go.mod`: as of the Go 1.27.5 bump `ocp/builder` publishes `rhel-9-golang-1.27-openshift-5.2` and `rhel-10-golang-1.27-openshift-5.2`, but both ship Go 1.27.4.
- **`build/custom-ci-build-root.Dockerfile`** (`ubi10/go-toolset`) is the build root for the main config: `openshift/release` `...-rhcs-main.yaml` already sets `build_root.project_image.dockerfile_path: build/custom-ci-build-root.Dockerfile`, so this file — not `.ci-operator.yaml` — provides the main config's `build_root`/`src` image (repo clone and in-cluster image builds). It does **not** select the Go toolchain for `pre-push-checks` or `govulncheck`: both tests set `container.from: terraform-provider-rhcs-clients`, so their Go comes from `build/Dockerfile.ci`. The Snyk `security` test declares `workflow: openshift-ci-security` rather than a `container.from:` image, and sets `SNYK_PRE_EXECUTION_HOOK_CMD` to unset `GOFLAGS`/`GOROOT`, export `GOTOOLCHAIN=auto` and run `go mod tidy && go mod vendor`.
- **`build/Dockerfile.ci`** replaced root `Dockerfile.clients` for layout consistency (`Dockerfile.ci` is a common OpenShift CI name). `openshift/release` has made the switch, so root `Dockerfile.clients` is no longer built by any job. It is kept functionally in sync (same base image, packages, `TERRAFORM_VERSION`) until a follow-up deletes it; keep both updated in the meantime.

### Bumping the Go version

See [CI container images and Go version bumps](CONTRIBUTING.md#ci-container-images-and-go-version-bumps) in `CONTRIBUTING.md`.

## HashiCorp Terraform Skills

Upstream skills: https://github.com/hashicorp/agent-skills/tree/main/terraform

Recommended for this provider: `terraform-provider-development`, `terraform-test`, `terraform-style-guide` (open each skill’s `SKILL.md`). Treat `CONTRIBUTING.md` and [`developer-docs/`](developer-docs/) as overriding generic skill text when they disagree.

## Product boundaries (ROSA + OCM)

- [`SCOPE.md`](SCOPE.md) is the authoritative statement of what this provider is for, where the AWS and live-cluster boundaries sit, and how its scope changes. The points below summarize how to work inside it.
- Do not implement provider support for capabilities that are not available in ROSA.
- Validate feature availability against ROSA documentation and the official OCM API behavior before implementing resource or data source code.
- When unsure whether support is ROSA HCP versus Classic (or both), stop and verify before implementation.

Reference sources:

- ROSA docs: https://docs.redhat.com/en/documentation/red_hat_openshift_service_on_aws/
- OCM API model (API specification): https://github.com/openshift-online/ocm-api-model

## Expectations for agent-produced changes

These are **review and design expectations**. They are not all enforced by automation; contributors and reviewers still apply them. Concrete commands and gates are in `CONTRIBUTING.md` (for example hooks, `make pre-push-checks`, subsystem registry, and the full test suite). Optional local coverage targets exist but are not merge gates.

- Do not hard code secrets, API keys, tokens, kubeconfigs, AWS credentials, or customer identifiers in code, tests, docs, examples, or logs.
- Do not document bypassing local hooks or verification gates (`git commit --no-verify`, `SKIP=gitleaks`).
- Do not bypass gitleaks; it runs in pre-commit and again in `make pre-push-checks` (Prow). Prefer fixing findings; allowlist only justified mocks in `.gitleaks.toml` (see `developer-docs/security.md` and `CONTRIBUTING.md`).
- Terraform is the repository default: CI runs `make pre-push-checks` with the Terraform version pinned in `build/Dockerfile.ci`. Locally, make falls back to OpenTofu when `terraform` is not in `PATH` and warns about it. Differences are unlikely but possible (for example `fmt` output); when a check passes locally with OpenTofu and fails in CI, Terraform's result wins — fix the code, do not change checks to fit OpenTofu. See `CONTRIBUTING.md` for `TF_BIN`.
- Do not ship silent breaking changes: call out impact and migration in the PR (see **Breaking Changes** in the PR template).
- Do not edit generated provider docs by hand when the workflow requires regeneration; edit sources and regenerate per `CONTRIBUTING.md`.
- Prefer existing patterns in this repo over new architecture or naming.
- Keep error messages actionable and consistent with project standards.

### Code readability

Apply to new and changed code in implementation, tests, and examples.

- **Naming**: Name variables for what they carry, not for their type or the call chain that produced them (`cluster` over `clusterObject`, `region` over `awsRegionValue`). In small scopes a short name is enough; in wider scopes spell out what distinguishes the value.
- **Helpers and indirection**: Keep single-use logic inline. Extract a helper when its name states a rule the inline code would not show, when it makes the caller easier to follow, or when the logic repeats. Do not add pass-through wrappers around a single call, one-off types built and consumed in one place, or intermediate variables for values used once on the next line.
- **Comments**: Explain what the reader cannot tell from the code, in one line. Keep required Go doc comments, invariants, bounds, security rationale, and upstream references. Keep task and ticket history in the PR or commit, not in code. Update or remove comments that are outdated, wrong, or no longer match the code they describe.

## Common implementation flows

### Add or change a resource

1. Confirm capability exists in ROSA and OCM API.
2. Inspect analogous resource implementations in `provider/` and follow schema/state/CRUD conventions.
3. Add or update schema and state structs using existing package patterns.
4. Implement create/read/update/delete behavior and diagnostics.
5. Add/update unit tests in `provider/.../*_test.go`.
6. Add/update subsystem coverage under `subsystem/` for behavior changes.
7. Update docs source (`templates/` and schema descriptions), regenerate docs, and verify generated files.

### Add or change a data source

1. Confirm capability exists and is queryable through OCM APIs used by the provider.
2. Follow existing data source patterns for schema, read behavior, and diagnostics.
3. Validate shape and computed attributes against analogous data sources.
4. Add/update unit tests and subsystem tests for the primary query flow.
5. Regenerate and validate docs for the new/changed data source.

## Review tests when behavior changes

When provider behavior, validation, error messages, schema, or test harness wiring changes, review **all layers** that can exercise it — not only the package you edited. Concrete test commands are in `CONTRIBUTING.md`.

| Layer | Where to look |
|-------|----------------|
| Unit | `provider/.../*_test.go`, `internal/.../*_test.go` — validators, state mapping, diagnostics text |
| Subsystem | `subsystem/classic/`, `subsystem/hcp/` — plan/apply and negative cases against stubbed OCM |
| E2E | `tests/e2e/` — full Terraform apply against CI profiles; error substring and side-effect assertions |
| Harness | `tests/utils/exec/`, `tests/utils/profilehandler/`, `tests/tf-manifests/`, `tests/ci/profiles/` — how args and profiles map to Terraform variables and provider attributes |

Apply these checks when the change fits:

- **Config wiring** — If how values reach Terraform changes (flat versus nested variables, renamed tfvars keys, or `ClusterArgs` HCL tags), verify **Classic and HCP manifests** under `tests/tf-manifests/` stay aligned unless divergence is intentional.
- **Validation and errors** — If rules or error messages change, update matching subsystem and e2e assertions; do not assume stale substring checks still pass.
- **Profile gating** — If profile fields or skip conditions change (for example `IsAdminEnabled()`), confirm newly enabled e2e cases have correct fixtures and expectations.
- **Subsystem is not enough** — Adding subsystem coverage does not replace reviewing e2e harness wiring when the change touches `tests/utils/exec` or tf-manifests.
- **E2E coverage and contracts** — For provider or harness behavior changes, follow [`developer-docs/testing.md`](developer-docs/testing.md#e2e-coverage-and-contracts): add/update E2E coverage or record a technical justification, then distinguish stale E2E coverage from an intentional breaking contract change.

## Subsystem registry check

`make check-subsystem-registry` (script: `hack/check-subsystem-registry.sh`) verifies that every Terraform type registered in `provider/` is referenced in at least one subsystem test (`resource "rhcs_…"` or `data "rhcs_…"` under `subsystem/`). It runs as part of `make pre-push-checks` and fails the push/CI when the check fails.

**When adding a resource or data source:** add or update a subsystem test that references the type. Do **not** add an allowlist entry for new types.

**When to use `hack/subsystem-registry-allowlist.yaml`:** only for **temporary, documented exceptions** — for example a known gap being fixed in a follow-up PR. Each entry must include `type`, `ticket`, and `reason`. Remove the entry in the same PR that adds subsystem coverage. Allowlist is not a substitute for subsystem tests on new provider types.

**New types on the branch** (compared to the merge base with `main`) without a subsystem reference always fail the check, even if allowlisted elsewhere.

Run locally: `make check-subsystem-registry`.

## Breaking change policy

Treat any change below as potentially breaking unless proven otherwise:

- Attribute rename/removal/type change.
- Required versus optional/computed contract changes.
- Behavioral changes in plan/apply that alter existing successful configurations.
- Import/state format changes.
- Provider-wide dependency changes that can impact runtime, generated docs, authentication, or API compatibility.

When a breaking change is necessary, use the PR template’s **Breaking Changes** section and migration fields, add tests that show the impact, update docs/examples, and request human review as required by `CONTRIBUTING.md`.

## Human-in-the-loop triggers

Stop and request explicit human review before merge when any of the following occurs:

- Dependency bump for provider-wide tooling/runtime with possible broad impact, including:
  - `terraform-plugin-docs`
  - AWS SDK modules (for example `aws-sdk-go-v2`)
  - Terraform Plugin Framework/core dependencies
- Schema or state model changes affecting existing resources/data sources.
- New feature appears unsupported or ambiguous in ROSA docs or OCM API.
- Security-sensitive behavior changes (auth, token handling, trust bundles, proxy behavior, logging of request/response data).
- CI failures suggest cross-repo or infrastructure issues rather than isolated code defects.

## Dependency review

Applies when any `go.mod` changes dependency versions or replacements,
including Renovate PRs. Reviewers and review tools, including CodeRabbit,
assess compatibility from their own evidence instead of requiring the author
to supply a dependency impact report. `.coderabbit.yaml` restates this section
for the CodeRabbit walkthrough summary, `go.mod` review, and dependency
pre-merge check; those instructions guide automated review and do not
guarantee enforcement.

- Dependency Impact Report: for each changed module, state the old and new
  versions or replacement targets, upstream release notes and source
  comparisons inspected (including intermediate releases, or that evidence was
  unavailable), affected usage and call paths (including code outside the
  diff), behavior changes that reach those paths, and remaining verification
  gaps.
- Evidence: do not infer compatibility from compilation, unrelated CI, a
  patch-version bump, or release-note titles alone. Distinguish source
  inspection from runtime verification.
- Blocking: only a demonstrated incompatibility, or a concrete upstream
  behavior change that reaches affected provider behavior (schema, state,
  plan/apply, provider configuration and authentication, or OCM requests for
  Classic or HCP) without the targeted compatibility tests needed to verify it.
  State the failure condition and the exact checks required. Passing targeted
  tests or an explicit maintainer decision accepting a documented
  support-policy change resolves the finding.
- Warning: incomplete or unavailable evidence, or relevant upstream changes
  whose impact remains unresolved.
- Informational: optional improvements, new features, and simplification
  opportunities.

## Trivy (IaC misconfiguration)

Repo config: root **`trivy.yaml`** is the source of truth for severity, scanners, skips, and the paths that are scanned — read it rather than relying on a list here. CodeRabbit may run Trivy when enabled in **`.coderabbit.yaml`**. References: [Trivy config file](https://trivy.dev/latest/docs/references/configuration/config-file/), [filtering / ignores](https://trivy.dev/latest/docs/configuration/filtering/).

When **`trivy config`** reports a **misconfiguration** (check IDs like **`AWS-0104`**, **`DS-0002`** — not CVE vulnerability rows from **`trivy fs`** vuln scans):

1. **Prefer fixing** the HCL/Dockerfile (least privilege, encryption, IMDSv2, non-root user, etc.).
2. If an ignore is required, add **`#trivy:ignore:<id>`** on the line **immediately above** the Terraform resource or Dockerfile instruction, with a **short `#` comment** on the same line or the line above explaining why (narrow scope).
3. Use **`.trivyignore`** only when inline suppression is not possible — one ID per line with a **`#` justification** above each.

## Use existing patterns first

Before introducing new structure, identify and reuse:

- Similar resource/data source package layouts.
- Existing CRUD and diagnostics patterns.
- Existing subsystem test wiring and assertions.
- Existing docs template style and generated docs workflow.

If no suitable pattern exists, document why in the PR description.

To see how a similar change was done, search **merged** pull requests in this repository for the relevant `provider/` or `subsystem/` paths instead of relying on a single historical PR link.

## Practical review heuristics for agents

- Tide squash-merges PRs in this repo, so each PR lands as a single commit. Prefer one commit per PR, as CONTRIBUTING.md describes: amend and force-push the PR branch for follow-up changes instead of stacking fixup commits, and use the commit subject format for the PR title.
- Keep PR descriptions concrete with reproducible validation steps (align with the template’s **How to Test**).
- Avoid speculative refactors while implementing functional changes.
- If a change touches both Classic and HCP behavior, call out parity or intentional divergence explicitly.
