// Copyright Red Hat
// SPDX-License-Identifier: Apache-2.0

package helper

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"k8s.io/apimachinery/pkg/util/wait"

	ocmerrors "github.com/openshift-online/ocm-sdk-go/errors"

	. "github.com/terraform-redhat/terraform-provider-rhcs/tests/utils/log" //nolint:staticcheck
)

const (
	// idpLeaseConflictReason is the reason a Classic cluster returns, as part of a
	// CLUSTERS-MGMT-409, while a previous IDP update is still being applied. The
	// condition clears on its own, so the operation only needs to be repeated until
	// that update has settled.
	idpLeaseConflictReason = "another idp update in progress"

	// idpConflictErrorCode is the clusters-mgmt error code for every HTTP 409, so it
	// identifies a conflict but not which one.
	idpConflictErrorCode = "clusters-mgmt-409"

	// idpLeaseConflictMarker is the part of idpLeaseConflictReason that tells the lease
	// conflict apart from the permanent 409s. Matching it alongside idpConflictErrorCode
	// keeps a reworded lease message retryable without ever retrying a conflict that
	// repeating cannot resolve, such as creating an IDP whose name is already taken.
	idpLeaseConflictMarker = "in progress"
)

// Retry knobs. They are variables rather than constants only so the unit tests can
// shorten them; production callers always use these values.
var (
	// idpConflictRetryInterval is the delay between two attempts.
	idpConflictRetryInterval = 30 * time.Second
	// idpConflictRetryTimeout is the total budget for all attempts together.
	idpConflictRetryTimeout = 10 * time.Minute
)

// isIDPLeaseConflictText reports whether text carries the transient IDP lease
// conflict described in idpLeaseConflictReason. Anything else, a permanent conflict
// included, is left for the caller to report.
func isIDPLeaseConflictText(text string) bool {
	normalized := normalizeConflictText(text)
	if strings.Contains(normalized, idpLeaseConflictReason) {
		return true
	}
	return strings.Contains(normalized, idpConflictErrorCode) &&
		strings.Contains(normalized, idpLeaseConflictMarker)
}

// normalizeConflictText lowercases text and collapses every run of whitespace into a
// single space. Terraform wraps a long diagnostic over several lines, so a line break
// can fall in the middle of the text being matched.
func normalizeConflictText(text string) string {
	return strings.ToLower(strings.Join(strings.Fields(text), " "))
}

// isIDPLeaseConflictError reports whether err is the transient IDP lease
// conflict. Terraform reports it as text inside the apply error, while a direct OCM
// SDK call reports it as a typed *ocmerrors.Error, so both shapes are inspected.
func isIDPLeaseConflictError(err error) bool {
	if err == nil {
		return false
	}
	var ocmErr *ocmerrors.Error
	if errors.As(err, &ocmErr) {
		// Error() carries the status, the code and the reason, so the typed and the
		// text paths decide on the same input.
		return ocmErr.Status() == http.StatusConflict && isIDPLeaseConflictText(ocmErr.Error())
	}
	return isIDPLeaseConflictText(err.Error())
}

// RetryOnIDPConflict retries fn while it fails with the transient IDP lease
// conflict: the first attempt is immediate, further attempts follow at most every
// idpConflictRetryInterval until idpConflictRetryTimeout is spent. The interval is not
// sliding, so an attempt that runs longer than the interval is followed immediately by
// the next one. Any other result, success or failure, is returned straight away, so
// validation errors and permanent conflicts are not delayed. When the budget runs out
// the last output and the last error are returned, not a context error, so the caller
// reports the conflict it was waiting on. operation names the call for the retry log.
func RetryOnIDPConflict(operation string, fn func() (string, error)) (string, error) {
	var output string
	err := retryOnIDPConflict(operation, func() error {
		var fnErr error
		output, fnErr = fn()
		return fnErr
	})
	return output, err
}

// RetryOnIDPConflictErr is RetryOnIDPConflict for a call that returns only an error,
// such as a direct OCM SDK IDP mutation.
func RetryOnIDPConflictErr(operation string, fn func() error) error {
	return retryOnIDPConflict(operation, fn)
}

func retryOnIDPConflict(operation string, fn func() error) error {
	var (
		err     error
		attempt int
	)
	started := time.Now()

	pollErr := wait.PollUntilContextTimeout(
		context.Background(),
		idpConflictRetryInterval,
		idpConflictRetryTimeout,
		true,
		func(_ context.Context) (bool, error) {
			attempt++
			err = fn()
			if err == nil {
				return true, nil
			}
			if !isIDPLeaseConflictError(err) {
				return false, err
			}
			Logger.Infof(
				"IDP lease conflict on %s (attempt %d, elapsed %s of %s): next attempt in up to %s",
				operation,
				attempt,
				time.Since(started).Round(time.Second),
				idpConflictRetryTimeout,
				idpConflictRetryInterval,
			)
			return false, nil
		},
	)
	// pollErr is deliberately not returned: on success it is nil, on a non-retryable
	// failure it is the error already captured in err, and on timeout it is a context
	// error that would hide the conflict the caller needs to see.
	if wait.Interrupted(pollErr) {
		Logger.Errorf(
			"IDP lease conflict on %s still present after %d attempts over %s: reporting the last error",
			operation,
			attempt,
			time.Since(started).Round(time.Second),
		)
	}
	return err
}
