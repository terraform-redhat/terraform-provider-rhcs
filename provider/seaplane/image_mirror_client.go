// Copyright Red Hat
// SPDX-License-Identifier: Apache-2.0

package seaplane

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const imageMirrorResponseLimit = 1 << 20

// ImageMirrorSeaplane is one customer-configured Day 2 image mirror (IDMS
// entry) returned by the Platform API image_mirrors endpoints.
type ImageMirrorSeaplane struct {
	ID                  string
	Type                string
	Source              string
	Mirrors             []string
	CreationTimestamp   string
	LastUpdateTimestamp string
}

type imageMirrorView struct {
	ID                  string     `json:"id"`
	Type                string     `json:"type"`
	Source              string     `json:"source"`
	Mirrors             []string   `json:"mirrors"`
	CreationTimestamp   *time.Time `json:"creationTimestamp,omitempty"`
	LastUpdateTimestamp *time.Time `json:"lastUpdateTimestamp,omitempty"`
}

type imageMirrorListView struct {
	Kind  string            `json:"kind"`
	Total int               `json:"total"`
	Items []imageMirrorView `json:"items"`
}

type imageMirrorCreatePayload struct {
	ID      string   `json:"id"`
	Type    string   `json:"type,omitempty"`
	Source  string   `json:"source"`
	Mirrors []string `json:"mirrors"`
}

type imageMirrorUpdatePayload struct {
	Mirrors []string `json:"mirrors"`
}

// ImageMirrorHTTPError reports a non-2xx Platform API response.
type ImageMirrorHTTPError struct {
	StatusCode int
	Body       string
}

func (e *ImageMirrorHTTPError) Error() string {
	body := strings.TrimSpace(e.Body)
	if body == "" {
		return fmt.Sprintf("Platform API returned HTTP %d", e.StatusCode)
	}
	return fmt.Sprintf("Platform API returned HTTP %d: %s", e.StatusCode, body)
}

// SeaplaneImageMirrorClient manages per-cluster image mirrors through the
// bespoke /api/v0/clusters/{id}/image_mirrors endpoints, which the generated
// clientset does not cover yet.
type SeaplaneImageMirrorClient struct {
	baseURL    string
	httpClient *http.Client
}

// NewSeaplaneImageMirrorClient builds an image mirror client. httpClient must
// carry the Seaplane SigV4 transport configured by the provider.
func NewSeaplaneImageMirrorClient(baseURL string, httpClient *http.Client) *SeaplaneImageMirrorClient {
	return &SeaplaneImageMirrorClient{
		baseURL:    strings.TrimSuffix(baseURL, "/"),
		httpClient: httpClient,
	}
}

// List returns every image mirror configured on the cluster, sorted by id by
// the Platform API.
func (c *SeaplaneImageMirrorClient) List(ctx context.Context, clusterName string) ([]ImageMirrorSeaplane, error) {
	var list imageMirrorListView
	if err := c.do(ctx, http.MethodGet, clusterName, "", nil, &list); err != nil {
		return nil, err
	}
	mirrors := make([]ImageMirrorSeaplane, 0, len(list.Items))
	for _, item := range list.Items {
		mirrors = append(mirrors, imageMirrorSeaplaneFromView(item))
	}
	return mirrors, nil
}

// Get returns the image mirror with the given id. A missing mirror is reported
// as (nil, nil) so Terraform can drop it from state.
func (c *SeaplaneImageMirrorClient) Get(
	ctx context.Context,
	clusterName, mirrorID string,
) (*ImageMirrorSeaplane, error) {
	var view imageMirrorView
	err := c.do(ctx, http.MethodGet, clusterName, mirrorID, nil, &view)
	if err != nil {
		var httpErr *ImageMirrorHTTPError
		if errors.As(err, &httpErr) && httpErr.StatusCode == http.StatusNotFound {
			return nil, nil
		}
		return nil, err
	}
	mirror := imageMirrorSeaplaneFromView(view)
	return &mirror, nil
}

// Create adds an image mirror to a Ready cluster.
func (c *SeaplaneImageMirrorClient) Create(
	ctx context.Context,
	clusterName string,
	mirror ImageMirrorSeaplane,
) (*ImageMirrorSeaplane, error) {
	payload := imageMirrorCreatePayload{
		ID:      mirror.ID,
		Type:    mirror.Type,
		Source:  mirror.Source,
		Mirrors: mirror.Mirrors,
	}
	var view imageMirrorView
	if err := c.do(ctx, http.MethodPost, clusterName, "", payload, &view); err != nil {
		return nil, imageMirrorClusterHint(clusterName, err)
	}
	created := imageMirrorSeaplaneFromView(view)
	return &created, nil
}

// Update replaces the mirror list of an existing image mirror. id, type, and
// source are immutable on the Platform API.
func (c *SeaplaneImageMirrorClient) Update(
	ctx context.Context,
	clusterName, mirrorID string,
	mirrors []string,
) (*ImageMirrorSeaplane, error) {
	payload := imageMirrorUpdatePayload{Mirrors: mirrors}
	var view imageMirrorView
	if err := c.do(ctx, http.MethodPatch, clusterName, mirrorID, payload, &view); err != nil {
		return nil, imageMirrorClusterHint(clusterName, err)
	}
	updated := imageMirrorSeaplaneFromView(view)
	return &updated, nil
}

// Delete removes an image mirror. A mirror that is already gone is not an
// error.
func (c *SeaplaneImageMirrorClient) Delete(ctx context.Context, clusterName, mirrorID string) error {
	err := c.do(ctx, http.MethodDelete, clusterName, mirrorID, nil, nil)
	if err != nil {
		var httpErr *ImageMirrorHTTPError
		if errors.As(err, &httpErr) && httpErr.StatusCode == http.StatusNotFound {
			return nil
		}
		return err
	}
	return nil
}

// imageMirrorClusterHint explains the account-scoped 404. The Platform API
// reports IMAGE-MIRROR-NOTFOUND-001 when the cluster name is not visible to the
// caller's AWS account, which is usually a credentials or profile mismatch
// rather than a missing cluster.
func imageMirrorClusterHint(clusterName string, err error) error {
	var httpErr *ImageMirrorHTTPError
	if errors.As(err, &httpErr) && httpErr.StatusCode == http.StatusNotFound &&
		strings.Contains(httpErr.Body, "IMAGE-MIRROR-NOTFOUND") {
		return fmt.Errorf(
			"cluster %q was not found in the caller's AWS account; "+
				"check that the provider's AWS credentials (AWS_PROFILE) belong to the account that owns the cluster: %w",
			clusterName, err,
		)
	}
	return err
}

func (c *SeaplaneImageMirrorClient) do(
	ctx context.Context,
	method, clusterName, mirrorID string,
	body any,
	out any,
) error {
	if clusterName == "" {
		return fmt.Errorf("cluster name is required")
	}
	endpoint := fmt.Sprintf("%s/api/v0/clusters/%s/image_mirrors",
		c.baseURL, url.PathEscape(clusterName))
	if mirrorID != "" {
		endpoint += "/" + url.PathEscape(mirrorID)
	}

	var reader io.Reader
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			return fmt.Errorf("encode image mirror request: %w", err)
		}
		reader = bytes.NewReader(encoded)
	}

	req, err := http.NewRequestWithContext(ctx, method, endpoint, reader)
	if err != nil {
		return fmt.Errorf("build image mirror request: %w", err)
	}
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("call %s %s: %w", method, endpoint, err)
	}
	defer func() { _ = resp.Body.Close() }()

	data, err := io.ReadAll(io.LimitReader(resp.Body, imageMirrorResponseLimit))
	if err != nil {
		return fmt.Errorf("read image mirror response: %w", err)
	}
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return &ImageMirrorHTTPError{StatusCode: resp.StatusCode, Body: string(data)}
	}
	if out != nil && len(data) > 0 {
		if err := json.Unmarshal(data, out); err != nil {
			return fmt.Errorf("decode image mirror response: %w", err)
		}
	}
	return nil
}

func imageMirrorSeaplaneFromView(view imageMirrorView) ImageMirrorSeaplane {
	mirror := ImageMirrorSeaplane{
		ID:      view.ID,
		Type:    view.Type,
		Source:  view.Source,
		Mirrors: append([]string(nil), view.Mirrors...),
	}
	if view.CreationTimestamp != nil {
		mirror.CreationTimestamp = view.CreationTimestamp.UTC().Format(time.RFC3339)
	}
	if view.LastUpdateTimestamp != nil {
		mirror.LastUpdateTimestamp = view.LastUpdateTimestamp.UTC().Format(time.RFC3339)
	}
	return mirror
}
