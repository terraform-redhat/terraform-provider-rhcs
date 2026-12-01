// Copyright Red Hat
// SPDX-License-Identifier: Apache-2.0

package provider

import (
	"go/build"
	"os"
	"path/filepath"
	"strings"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

// The provider binary pins the pre-Go-1.27 certificate-trust behaviour on the
// platforms that have a native verifier, via a //go:debug directive in the
// root main package (see godebug_platform_trust.go).
//
// The directive only reaches a binary when the file carrying it is selected
// for the target platform, and it cannot be observed from this package's test
// binary: the go command applies //go:debug from the main package of the build
// plus the test files of the package under test, not from an unrelated main
// package. These specs therefore assert the build configuration that produces
// the directive, which is what a regression would silently change -- the
// compiled result is verified out of band with `go version -m` on the release
// artifacts.
const (
	godebugTrustFile      = "godebug_platform_trust.go"
	godebugTrustDirective = "//go:debug x509sslcertoverrideplatform=0"
)

// moduleRoot returns the directory holding go.mod, and therefore the root main
// package. It walks up from the working directory, which Ginkgo sets to the
// directory of the suite under test, so it does not rely on compile-time paths
// or on this package sitting at a fixed depth.
func moduleRoot() string {
	dir, err := os.Getwd()
	Expect(err).ToNot(HaveOccurred(), "unable to determine the working directory")

	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			Fail("unable to locate go.mod in any parent of the working directory")
		}
		dir = parent
	}
}

// mainPackageFor loads the root main package as the go command would for the
// given target operating system.
func mainPackageFor(goos string) *build.Package {
	ctx := build.Default
	ctx.GOOS = goos
	ctx.GOARCH = "amd64"
	ctx.CgoEnabled = false

	pkg, err := ctx.ImportDir(moduleRoot(), 0)
	Expect(err).ToNot(HaveOccurred(), "loading the root main package for GOOS=%s", goos)
	Expect(pkg.Name).To(Equal("main"), "root package for GOOS=%s should be package main", goos)
	return pkg
}

// godebugDirectives returns the //go:debug directives the go command would
// apply to a binary built from the given main package.
func godebugDirectives(pkg *build.Package) []string {
	var found []string
	for _, directive := range pkg.Directives {
		if strings.HasPrefix(directive.Text, "//go:debug") {
			found = append(found, strings.TrimSpace(directive.Text))
		}
	}
	return found
}

var _ = Describe("Platform certificate trust GODEBUG default", func() {
	// Go 1.27 made SSL_CERT_FILE and SSL_CERT_DIR suppress the macOS and
	// Windows platform verifiers. crypto/x509 consults the setting only when
	// GOOS is darwin, ios or windows.
	//
	// ios is covered incidentally rather than deliberately: it is not a
	// supported or released target for this provider and is not named in the
	// build constraint, but Go treats GOOS=ios as also satisfying the darwin
	// build tag. The entry records that fact so the coverage is not mistaken
	// for an iOS support claim.
	DescribeTable("is compiled into the provider binary for platforms with a native verifier",
		func(goos string) {
			pkg := mainPackageFor(goos)

			Expect(pkg.GoFiles).To(ContainElement(godebugTrustFile),
				"%s must be selected for GOOS=%s, otherwise the directive is dropped", godebugTrustFile, goos)
			Expect(godebugDirectives(pkg)).To(ConsistOf(godebugTrustDirective),
				"GOOS=%s must apply exactly the platform-trust directive and no other //go:debug setting", goos)
		},
		Entry("macOS", "darwin"),
		Entry("Windows", "windows"),
		Entry("iOS (via the darwin build tag, not a supported target)", "ios"),
	)

	It("is not applied on Linux, where the setting has no effect", func() {
		pkg := mainPackageFor("linux")

		Expect(pkg.GoFiles).ToNot(ContainElement(godebugTrustFile))
		Expect(pkg.IgnoredGoFiles).To(ContainElement(godebugTrustFile),
			"%s should be excluded by its build constraint rather than missing", godebugTrustFile)
		Expect(godebugDirectives(pkg)).To(BeEmpty(),
			"Linux must keep the stock Go 1.27 defaults")
	})

	It("restores the documented pre-Go-1.27 value rather than pinning every compatibility default", func() {
		// "default=go1.26" would freeze unrelated behaviour changes too, so
		// the directive must name this single setting and set it to "0".
		directives := godebugDirectives(mainPackageFor("darwin"))
		Expect(directives).To(HaveLen(1))

		setting := strings.TrimSpace(strings.TrimPrefix(directives[0], "//go:debug"))
		Expect(setting).To(Equal("x509sslcertoverrideplatform=0"))
	})
})
