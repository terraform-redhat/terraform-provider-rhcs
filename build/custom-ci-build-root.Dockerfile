# ci-operator build_root image (ubi10/go-toolset).
#
# Active for the main config: openshift/release
# ci-operator/config/terraform-redhat/terraform-provider-rhcs/
# terraform-redhat-terraform-provider-rhcs-main.yaml already sets
#
#   build_root:
#     project_image:
#       dockerfile_path: build/custom-ci-build-root.Dockerfile
#
# so this file — not .ci-operator.yaml — provides the main config's
# build_root/src image (repo clone and in-cluster image builds).
#
# It does NOT select the Go toolchain for the pre-push-checks or govulncheck
# tests: both set container.from: terraform-provider-rhcs-clients, which is
# built from build/Dockerfile.ci — bump Go there for those jobs.
#
# The two e2e variants
# (...-main__e2e.yaml and ...-main__e2e-presubmits.yaml) still use
# build_root.from_repository: true and therefore still read .ci-operator.yaml;
# their runner image compiles the provider in its own ubi10/go-toolset builder
# stage, so the ocp/builder Go version does not gate them.
# Motivation: pin Go via go-toolset so the build_root toolchain can be bumped
# here, independently of the ocp/builder tag in .ci-operator.yaml. The Snyk
# `security` test runs through the openshift-ci-security workflow rather than a
# container.from: image; its pre-execution hook exports its own GOTOOLCHAIN,
# overriding the ENV below, before it runs go mod tidy/vendor.
FROM registry.access.redhat.com/ubi10/go-toolset:1.27.4-1796321832
ENV GOTOOLCHAIN=local

USER root

RUN dnf install -y --setopt=install_weak_deps=False --nodocs git jq && \
    dnf clean all
