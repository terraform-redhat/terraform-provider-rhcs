// Copyright Red Hat
// SPDX-License-Identifier: Apache-2.0

package helper

import (
	"errors"
	"fmt"
	"net/http"
	"testing"
	"time"

	ocmerrors "github.com/openshift-online/ocm-sdk-go/errors"
)

const (
	leaseConflictText = "status is 409, identifier is '409', code is 'CLUSTERS-MGMT-409': " +
		"Another IDP update in progress"
	duplicateNameConflictText = "status is 409, identifier is '409', code is 'CLUSTERS-MGMT-409': " +
		"Identity Provider Name 'OCP-65816-gitlab-idp-reconcil' already exists"
)

// shortenIDPConflictRetry makes the retry knobs test-sized and restores them when the
// test finishes, so the suite does not wait the production 30s/10m.
func shortenIDPConflictRetry(t *testing.T, interval time.Duration, timeout time.Duration) {
	t.Helper()
	previousInterval := idpConflictRetryInterval
	previousTimeout := idpConflictRetryTimeout
	idpConflictRetryInterval = interval
	idpConflictRetryTimeout = timeout
	t.Cleanup(func() {
		idpConflictRetryInterval = previousInterval
		idpConflictRetryTimeout = previousTimeout
	})
}

func newOCMError(t *testing.T, status int, reason string) *ocmerrors.Error {
	t.Helper()
	ocmErr, err := ocmerrors.NewError().
		ID(fmt.Sprintf("%d", status)).
		Code(fmt.Sprintf("CLUSTERS-MGMT-%d", status)).
		Status(status).
		Reason(reason).
		Build()
	if err != nil {
		t.Fatalf("building the OCM error: %v", err)
	}
	return ocmErr
}

func TestIsIDPLeaseConflictText(t *testing.T) {
	testCases := []struct {
		name     string
		text     string
		expected bool
	}{
		{name: "empty text", text: "", expected: false},
		{name: "lease conflict with the error code", text: leaseConflictText, expected: true},
		{name: "lease reason without the error code", text: "Another IDP update in progress", expected: true},
		{name: "lease reason in a different case", text: "ANOTHER idp Update In Progress", expected: true},
		{
			// Terraform hard-wraps a long diagnostic, so the line break can land in the
			// middle of the reason. tests/e2e/idps_test.go already asserts on a wrapped
			// "Identity Provider Name\n... already exists" for the same reason.
			name:     "lease reason wrapped over two lines",
			text:     "Error: Can't create identity provider\n\n  code is 'CLUSTERS-MGMT-409': Another IDP\n  update in progress",
			expected: true,
		},
		{
			name:     "reworded lease reason alongside the error code",
			text:     "status is 409, code is 'CLUSTERS-MGMT-409': Another IDP update is already in progress",
			expected: true,
		},
		{
			name:     "bare CLUSTERS-MGMT-409 without the lease marker",
			text:     "status is 409, code is 'CLUSTERS-MGMT-409': conflict",
			expected: false,
		},
		{name: "duplicate IDP name conflict is permanent", text: duplicateNameConflictText, expected: false},
		{
			// The live diagnostic asserted by spec 65816.
			name:     "duplicate IDP name conflict wrapped over two lines",
			text:     "code is 'CLUSTERS-MGMT-409': Identity Provider Name\nOCP-65816-gitlab-idp-reconcil already exists",
			expected: false,
		},
		{
			name:     "reserved name conflict is permanent",
			text:     "code is 'CLUSTERS-MGMT-409': the name \"cluster-admin\" is reserved for admin user IDP",
			expected: false,
		},
		{
			name:     "server error",
			text:     "code is 'CLUSTERS-MGMT-500': Internal error",
			expected: false,
		},
		{
			name:     "terraform validation failure",
			text:     "Error: Attribute 'name' is mandatory",
			expected: false,
		},
		{
			name:     "unrelated 409 on another resource",
			text:     "exit status 1: the object has been modified, status 409",
			expected: false,
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			if got := isIDPLeaseConflictText(testCase.text); got != testCase.expected {
				t.Errorf("isIDPLeaseConflictText(%q) = %v, want %v", testCase.text, got, testCase.expected)
			}
		})
	}
}

func TestIDPConflictRetryDefaults(t *testing.T) {
	// The 30s interval and the 10 minute budget are fixed by ROSAENG-78218 and match
	// the backend test suite, so they are asserted rather than left to drift.
	if idpConflictRetryInterval != 30*time.Second {
		t.Errorf("idpConflictRetryInterval = %s, want 30s", idpConflictRetryInterval)
	}
	if idpConflictRetryTimeout != 10*time.Minute {
		t.Errorf("idpConflictRetryTimeout = %s, want 10m", idpConflictRetryTimeout)
	}
}

func TestIsIDPLeaseConflictError(t *testing.T) {
	testCases := []struct {
		name     string
		err      error
		expected bool
	}{
		{name: "no error", err: nil, expected: false},
		{
			name:     "terraform apply error carrying the lease conflict",
			err:      fmt.Errorf("exit status 1: %s", leaseConflictText),
			expected: true,
		},
		{
			name:     "terraform apply error carrying a duplicate name conflict",
			err:      fmt.Errorf("exit status 1: %s", duplicateNameConflictText),
			expected: false,
		},
		{
			name:     "typed OCM 409 with the lease reason",
			err:      newOCMError(t, http.StatusConflict, "Another IDP update in progress"),
			expected: true,
		},
		{
			name:     "typed OCM 409 with a duplicate name reason",
			err:      newOCMError(t, http.StatusConflict, "Identity Provider Name 'gitlab' already exists"),
			expected: false,
		},
		{
			name:     "typed OCM 500",
			err:      newOCMError(t, http.StatusInternalServerError, "Internal error"),
			expected: false,
		},
		{
			name:     "wrapped typed OCM 409 with the lease reason",
			err:      fmt.Errorf("patching the idp: %w", newOCMError(t, http.StatusConflict, "Another IDP update in progress")),
			expected: true,
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			if got := isIDPLeaseConflictError(testCase.err); got != testCase.expected {
				t.Errorf("isIDPLeaseConflictError(%v) = %v, want %v", testCase.err, got, testCase.expected)
			}
		})
	}
}

func TestRetryOnIDPConflictRunsTheFirstAttemptImmediately(t *testing.T) {
	// An interval longer than the test could ever wait for proves the first attempt
	// does not sit behind it.
	shortenIDPConflictRetry(t, time.Hour, time.Hour)
	calls := 0

	output, err := RetryOnIDPConflict("terraform apply (idp)", func() (string, error) {
		calls++
		return "Apply complete!", nil
	})

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if output != "Apply complete!" {
		t.Errorf("output = %q, want %q", output, "Apply complete!")
	}
	if calls != 1 {
		t.Errorf("calls = %d, want 1", calls)
	}
}

func TestRetryOnIDPConflictReturnsImmediatelyOnSuccess(t *testing.T) {
	shortenIDPConflictRetry(t, time.Millisecond, time.Second)
	calls := 0

	output, err := RetryOnIDPConflict("terraform apply (idp)", func() (string, error) {
		calls++
		return "Apply complete!", nil
	})

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if output != "Apply complete!" {
		t.Errorf("output = %q, want %q", output, "Apply complete!")
	}
	if calls != 1 {
		t.Errorf("calls = %d, want 1", calls)
	}
}

func TestRetryOnIDPConflictDoesNotRetryOtherFailures(t *testing.T) {
	shortenIDPConflictRetry(t, time.Millisecond, time.Second)

	testCases := []struct {
		name string
		err  error
	}{
		{name: "terraform validation failure", err: errors.New("Error: Attribute 'name' is mandatory")},
		{name: "duplicate IDP name conflict", err: fmt.Errorf("exit status 1: %s", duplicateNameConflictText)},
		{name: "server error", err: errors.New("code is 'CLUSTERS-MGMT-500': Internal error")},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			calls := 0
			output, err := RetryOnIDPConflict("terraform apply (idp)", func() (string, error) {
				calls++
				return "failed", testCase.err
			})

			if !errors.Is(err, testCase.err) {
				t.Errorf("err = %v, want %v", err, testCase.err)
			}
			if output != "failed" {
				t.Errorf("output = %q, want %q", output, "failed")
			}
			if calls != 1 {
				t.Errorf("calls = %d, want 1", calls)
			}
		})
	}
}

func TestRetryOnIDPConflictRetriesUntilSuccess(t *testing.T) {
	shortenIDPConflictRetry(t, time.Millisecond, 10*time.Second)
	calls := 0

	output, err := RetryOnIDPConflict("terraform apply (idp)", func() (string, error) {
		calls++
		if calls < 3 {
			return "failed", fmt.Errorf("exit status 1: %s", leaseConflictText)
		}
		return "Apply complete!", nil
	})

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if output != "Apply complete!" {
		t.Errorf("output = %q, want %q", output, "Apply complete!")
	}
	if calls != 3 {
		t.Errorf("calls = %d, want 3", calls)
	}
}

func TestRetryOnIDPConflictStopsWhenTheConflictTurnsIntoAnotherError(t *testing.T) {
	shortenIDPConflictRetry(t, time.Millisecond, 10*time.Second)
	calls := 0
	finalErr := errors.New("code is 'CLUSTERS-MGMT-500': Internal error")

	output, err := RetryOnIDPConflict("terraform apply (idp)", func() (string, error) {
		calls++
		if calls < 2 {
			return "failed", fmt.Errorf("exit status 1: %s", leaseConflictText)
		}
		return "failed again", finalErr
	})

	if !errors.Is(err, finalErr) {
		t.Errorf("err = %v, want %v", err, finalErr)
	}
	if output != "failed again" {
		t.Errorf("output = %q, want %q", output, "failed again")
	}
	if calls != 2 {
		t.Errorf("calls = %d, want 2", calls)
	}
}

func TestRetryOnIDPConflictReturnsLastConflictWhenBudgetRunsOut(t *testing.T) {
	shortenIDPConflictRetry(t, 20*time.Millisecond, 400*time.Millisecond)
	calls := 0
	conflictErr := fmt.Errorf("exit status 1: %s", leaseConflictText)

	output, err := RetryOnIDPConflict("terraform apply (idp)", func() (string, error) {
		calls++
		return fmt.Sprintf("attempt-%d", calls), conflictErr
	})

	if !errors.Is(err, conflictErr) {
		t.Errorf("err = %v, want the last conflict error %v", err, conflictErr)
	}
	if want := fmt.Sprintf("attempt-%d", calls); output != want {
		t.Errorf("output = %q, want the last attempt output %q", output, want)
	}
	// How many attempts fit in the budget is up to the scheduler, so it is not
	// asserted here; TestRetryOnIDPConflictRetriesUntilSuccess covers the repetition.
}

func TestRetryOnIDPConflictErrRetriesTypedConflict(t *testing.T) {
	shortenIDPConflictRetry(t, time.Millisecond, 10*time.Second)
	calls := 0

	err := RetryOnIDPConflictErr("cms.PatchIDP", func() error {
		calls++
		if calls < 2 {
			return newOCMError(t, http.StatusConflict, "Another IDP update in progress")
		}
		return nil
	})

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if calls != 2 {
		t.Errorf("calls = %d, want 2", calls)
	}
}

func TestRetryOnIDPConflictErrDoesNotRetryTypedNonLeaseConflict(t *testing.T) {
	shortenIDPConflictRetry(t, time.Millisecond, time.Second)
	calls := 0
	expectedErr := newOCMError(t, http.StatusConflict, "Identity Provider Name 'gitlab' already exists")

	err := RetryOnIDPConflictErr("cms.PatchIDP", func() error {
		calls++
		return expectedErr
	})

	if !errors.Is(err, expectedErr) {
		t.Errorf("err = %v, want %v", err, expectedErr)
	}
	if calls != 1 {
		t.Errorf("calls = %d, want 1", calls)
	}
}

func TestRetryOnIDPConflictErrReturnsLastConflictWhenBudgetRunsOut(t *testing.T) {
	shortenIDPConflictRetry(t, 20*time.Millisecond, 400*time.Millisecond)
	conflictErr := newOCMError(t, http.StatusConflict, "Another IDP update in progress")

	err := RetryOnIDPConflictErr("cms.PatchIDP", func() error {
		return conflictErr
	})

	if !errors.Is(err, conflictErr) {
		t.Errorf("err = %v, want the last conflict error %v", err, conflictErr)
	}
	// How many attempts fit in the budget is up to the scheduler, so it is not
	// asserted here; TestRetryOnIDPConflictErrRetriesTypedConflict covers the
	// repetition.
}
