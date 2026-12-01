// Copyright Red Hat
// SPDX-License-Identifier: Apache-2.0

//go:build darwin || windows

// Keep the Go 1.26 certificate-trust default on the platforms that ship a
// native certificate verifier.
//
// Go 1.27 changed crypto/x509.SystemCertPool: on macOS and Windows, setting
// SSL_CERT_FILE or SSL_CERT_DIR now prevents the platform verification APIs
// from being used, and the roots come only from those locations. Operators
// commonly set those variables for unrelated tooling, which would silently
// drop an enterprise or proxy CA that exists only in the Keychain or the
// Windows certificate store and break OCM token and API calls.
//
// x509sslcertoverrideplatform=0 is the documented pre-Go-1.27 value of that
// setting, so this restores the previous behaviour for the provider binary:
//
//   - Linux is unaffected. crypto/x509 consults this setting only when GOOS is
//     darwin, ios or windows, which is why this file is build-constrained
//     rather than applied module-wide. The provider is released for linux,
//     darwin and windows; GOOS=ios is not a supported target and is not listed
//     here, but Go treats ios as also satisfying the darwin build tag, so an
//     ios build would pick this file up incidentally.
//   - Certificate chain and hostname verification are unchanged. Only the
//     source of the root pool differs.
//   - The provider's explicit trusted_cas argument still wins either way: the
//     OCM SDK loads the system pool first but then replaces it outright with
//     the pool built from trusted_cas, so that path does not depend on this
//     setting.
//   - An operator can still opt in to the Go 1.27 behaviour at run time with
//     GODEBUG=x509sslcertoverrideplatform=1; the environment takes precedence
//     over this build-time default.
//
// Lifecycle caveat: GODEBUG compatibility settings are kept only for a
// deprecation window and are eventually removed, so this is a migration aid
// and must be revisited before the Go release that drops the setting.
//
//go:debug x509sslcertoverrideplatform=0

package main
