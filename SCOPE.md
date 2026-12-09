# Scope and Principles

The RHCS Terraform provider (`rhcs`) manages Red Hat OpenShift Service on AWS (ROSA)
Classic and ROSA HCP through OpenShift Cluster Manager (`OCM`). It models ROSA service
objects as Terraform resources and data sources so that cluster configuration can live
in version-controlled infrastructure code. It is not a Kubernetes client, and it is not
a replacement for the AWS provider.

Read this document before planning or implementing a change. Architecture rules that
support it live in [`developer-docs/architecture.md`](developer-docs/architecture.md);
`AGENTS.md` routes to both.

## Design principles

- **`OCM` owns service decisions.** The provider submits requests to `OCM`, reconciles
  Terraform state from the responses, and reports service results as diagnostics.
  Validating user input, rejecting configurations the schema cannot express, and
  mapping service errors onto actionable diagnostics stay in scope. Do not add a local
  eligibility, support-status, or other service-policy engine to the provider. Propose
  new service-side checks to `OCM` instead. A few narrow client-side version guards
  already exist, such as the `MinVersion` constants in the Classic and HCP cluster
  resources and `awstags.MinimalVersion` for day-2 AWS tag edits. Keep those aligned
  with what the service supports; they are not a reason to add more service policy
  here.
- **Terraform semantics come first.** Resources describe desired state: plan, apply,
  refresh, update, delete, and import where the resource supports it. Prefer parity
  with the ROSA CLI for business rules, validation, naming, and user-facing messages
  when the provider can express the same behavior, and call out intentional divergence
  in the pull request. Do not copy CLI patterns that break desired-state
  reconciliation.
- **Do not reach a running cluster.** The provider does not read or modify a running
  cluster through its Kubernetes or OpenShift APIs, and it does not run `oc` or
  `kubectl` on the user's behalf. Returning an `OCM`-issued break-glass kubeconfig as a
  sensitive computed attribute of `rhcs_break_glass_credential` is in scope; using that
  kubeconfig from the provider to connect to the cluster is not.
- **Do not expand the provider's direct AWS access.** Accepting AWS identifiers as
  configuration and forwarding them to `OCM` is the normal pattern and is in scope.
  Calling AWS APIs from the shipped provider is not, apart from the single existing
  read-only exception recorded below, and creating, modifying, or deleting AWS
  resources from the provider is outside the current scope. Adding a direct AWS call,
  broadening the permissions an existing one needs, or managing an AWS resource
  requires the recorded approval described in
  [How scope changes](#how-scope-changes) before implementation.

## In scope

These are capability areas, not an inventory of types.

- **ROSA lifecycle and configuration through `OCM`:** Classic and HCP clusters, machine
  pools and node pools, identity providers and external authentication, ingress,
  autoscalers, kubelet configuration, tuning configurations, image mirrors, log
  forwarders, notification contacts, break-glass credentials, group membership, DNS
  domains, OIDC configuration, and waiting for a cluster to become ready.
- **Read-only ROSA and `OCM` data:** data sources for versions, machine types, cloud
  providers, account and operator role policies, groups, trusted IP addresses,
  provider information, and existing clusters and pools.
- **Provider mechanics and maintenance:** schema and state modeling, plan modifiers and
  validators, import support, diagnostics and logging, `OCM` authentication and
  connection handling, generated registry documentation under `docs/`, examples, and
  the build, CI, and tests used to maintain the provider.

The provider also ships the generic `OCM` cluster resource `rhcs_cluster`, whose
`product` attribute accepts OSD or ROSA. It is deprecated in favor of
`rhcs_cluster_rosa_classic` and stays supported for compatibility. It is not an
argument for widening the provider beyond ROSA.

## AWS boundary

- **Consume AWS inputs; do not manage AWS resources.** Role ARNs, subnet IDs, KMS key
  ARNs, availability zones, and a creator ARN taken from
  `data.aws_caller_identity.current.arn` are configuration that the provider validates
  and passes to `OCM`. Managing the underlying AWS objects belongs to the AWS provider.
  `rhcs_rosa_ocm_role_link` states this split in its own schema description: it links an
  AWS IAM role to an `OCM` organization, and the role, its permission policy, and its
  trust relationship "should be created using the AWS provider". The account-role
  example under `examples/create_account_roles/` follows the same split: it declares
  the AWS provider and delegates IAM creation to the `account-iam-resources` Terraform
  module rather than to an `rhcs` resource.
- **Existing direct AWS read exception.** Creating a ROSA cluster with STS validates
  the `sts.trust_policy_external_id` attribute by reading the installer and support
  IAM role trust policies from AWS
  (`provider/clusterrosa/sts/trust_policy.go`, reached from Create in both the Classic
  and the HCP cluster resource). `README.md` separately notes that creating a cluster
  uses the AWS credentials configured on the machine running Terraform.
  This read-only pre-validation is the only direct AWS access in the shipped provider,
  and it is an exception rather than a precedent. Fixing its error handling,
  diagnostics, or tests is maintenance. Adding another AWS API call, broadening the
  AWS permissions it requires, or writing to AWS is a scope change and needs the
  recorded approval described in [How scope changes](#how-scope-changes).
- **Test and example integrations are not runtime precedent.** Configurations under
  `examples/` and `tests/tf-manifests/aws/` compose the AWS provider with `rhcs`, and
  the Go end-to-end harness under `tests/utils/` calls AWS directly, for example in
  `tests/utils/helper/aws.go`. Those are supported ways for users and CI to build and
  clean up ROSA prerequisites. They do not place AWS resource management inside the
  shipped provider, and they are not precedent for adding AWS calls under `provider/`
  or `internal/`.

## Out of scope

These areas are outside the current scope. Moving any of them in follows
[How scope changes](#how-scope-changes).

- **Live cluster diagnostics and workload changes.** Use `oc`, `kubectl`, or dedicated
  cluster tooling to inspect or modify workloads on a running cluster.
- **Local copies of service policy.** Extend `OCM` rather than adding a second
  eligibility or policy engine to the provider.
- **General AWS resource management, fleet orchestration, and application delivery.**
  Use the AWS provider, fleet management, or deployment tools for those workflows.
- **Capabilities ROSA does not offer.** Confirm availability in ROSA and in the `OCM`
  API, and confirm whether a capability applies to Classic, HCP, or both, before
  implementing it.

## Overlap with other tools

The ROSA CLI, this provider, and the composable ROSA modules, such as
[`terraform-rhcs-rosa-classic`](https://github.com/terraform-redhat/terraform-rhcs-rosa-classic)
and
[`terraform-rhcs-rosa-hcp`](https://github.com/terraform-redhat/terraform-rhcs-rosa-hcp),
all cover workflows such as cluster creation. Use the CLI for command-driven ROSA
operations, this provider for declarative ROSA configuration, the modules to compose
this provider with the AWS provider, and the AWS provider itself for AWS
infrastructure. That overlap does not put general AWS provisioning or live cluster
operations in scope here.

The CLI remains the design source of truth for new features, as described in
[`CONTRIBUTING.md`](CONTRIBUTING.md). A provider change that has a CLI counterpart
still has to fit this document.

## How scope changes

New capabilities and integrations that are not clearly covered by this document are out
of scope by default. If the fit is unclear, ask in an issue before writing code. In the
issue, describe the user problem, what the provider would gain access to or manage, and
why the existing tools are not a better fit. Do not implement a scope expansion until
the provider maintainers explicitly approve it in that issue. If a scope change is
approved, update `SCOPE.md` as part of the change.

Routine fixes, tests, documentation updates, dependency updates, and refactors that
preserve supported capabilities do not require separate scope approval.
