// Copyright Red Hat
// SPDX-License-Identifier: Apache-2.0

package seaplane

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const imageMirrorTestView = `{
	"id": "mirror-a",
	"type": "digest",
	"source": "registry.example.com/team/app",
	"mirrors": ["mirror.example.com/team/app"],
	"creationTimestamp": "2026-12-03T10:00:00Z",
	"lastUpdateTimestamp": "2026-12-03T10:00:00Z"
}`

func newImageMirrorTestClient(t *testing.T, handler http.HandlerFunc) *SeaplaneImageMirrorClient {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	return NewSeaplaneImageMirrorClient(server.URL, server.Client())
}

func TestImageMirrorClientGet(t *testing.T) {
	var gotPath string
	client := newImageMirrorTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(imageMirrorTestView))
	})

	mirror, err := client.Get(context.Background(), "cluster-a", "mirror-a")
	if err != nil {
		t.Fatalf("Get() error = %v", err)
	}
	if gotPath != "/api/v0/clusters/cluster-a/image_mirrors/mirror-a" {
		t.Fatalf("path = %q", gotPath)
	}
	if mirror == nil {
		t.Fatal("Get() returned nil mirror")
	}
	if mirror.Type != "digest" || mirror.Source != "registry.example.com/team/app" {
		t.Fatalf("unexpected mirror %+v", mirror)
	}
	if mirror.CreationTimestamp != "2026-12-03T10:00:00Z" {
		t.Fatalf("creation timestamp = %q", mirror.CreationTimestamp)
	}
	if len(mirror.Mirrors) != 1 || mirror.Mirrors[0] != "mirror.example.com/team/app" {
		t.Fatalf("mirrors = %v", mirror.Mirrors)
	}
}

func TestImageMirrorClientGetNotFound(t *testing.T) {
	client := newImageMirrorTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"code":"IMAGE-MIRROR-NOTFOUND-001","message":"Image mirror not found"}`))
	})

	mirror, err := client.Get(context.Background(), "cluster-a", "mirror-a")
	if err != nil {
		t.Fatalf("Get() error = %v", err)
	}
	if mirror != nil {
		t.Fatalf("Get() = %+v, want nil", mirror)
	}
}

func TestImageMirrorClientCreateSendsPayload(t *testing.T) {
	var body map[string]any
	client := newImageMirrorTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("method = %s, want POST", r.Method)
		}
		if r.URL.Path != "/api/v0/clusters/cluster-a/image_mirrors" {
			t.Errorf("path = %s", r.URL.Path)
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decode body: %v", err)
		}
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(imageMirrorTestView))
	})

	created, err := client.Create(context.Background(), "cluster-a", ImageMirrorSeaplane{
		ID:      "mirror-a",
		Type:    "digest",
		Source:  "registry.example.com/team/app",
		Mirrors: []string{"mirror.example.com/team/app"},
	})
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	if created.ID != "mirror-a" {
		t.Fatalf("created id = %q", created.ID)
	}
	if body["id"] != "mirror-a" || body["source"] != "registry.example.com/team/app" {
		t.Fatalf("payload = %v", body)
	}
}

func TestImageMirrorClientUpdateSendsOnlyMirrors(t *testing.T) {
	var body map[string]any
	client := newImageMirrorTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPatch {
			t.Errorf("method = %s, want PATCH", r.Method)
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decode body: %v", err)
		}
		_, _ = w.Write([]byte(imageMirrorTestView))
	})

	if _, err := client.Update(context.Background(), "cluster-a", "mirror-a",
		[]string{"other.example.com/team/app"}); err != nil {
		t.Fatalf("Update() error = %v", err)
	}
	if _, ok := body["id"]; ok {
		t.Fatalf("update payload must not send id: %v", body)
	}
	mirrors, ok := body["mirrors"].([]any)
	if !ok || len(mirrors) != 1 || mirrors[0] != "other.example.com/team/app" {
		t.Fatalf("update payload mirrors = %v", body["mirrors"])
	}
}

func TestImageMirrorClientDelete(t *testing.T) {
	for _, status := range []int{http.StatusNoContent, http.StatusNotFound} {
		client := newImageMirrorTestClient(t, func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodDelete {
				t.Errorf("method = %s, want DELETE", r.Method)
			}
			w.WriteHeader(status)
		})
		if err := client.Delete(context.Background(), "cluster-a", "mirror-a"); err != nil {
			t.Fatalf("Delete() with %d error = %v", status, err)
		}
	}
}

func TestImageMirrorClientSurfacesAPIError(t *testing.T) {
	client := newImageMirrorTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnprocessableEntity)
		_, _ = w.Write([]byte(`{"code":"IMAGE-MIRROR-VALIDATION-001","message":"Invalid image mirror"}`))
	})

	_, err := client.Create(context.Background(), "cluster-a", ImageMirrorSeaplane{ID: "mirror-a"})
	if err == nil {
		t.Fatal("Create() error = nil, want API error")
	}
	var httpErr *ImageMirrorHTTPError
	if !errors.As(err, &httpErr) || httpErr.StatusCode != http.StatusUnprocessableEntity {
		t.Fatalf("error = %v, want *ImageMirrorHTTPError 422", err)
	}
	if !strings.Contains(err.Error(), "IMAGE-MIRROR-VALIDATION-001") {
		t.Fatalf("error = %v, want API code in message", err)
	}
}

func TestImageMirrorClientCreateNotFoundHintsAtAccount(t *testing.T) {
	client := newImageMirrorTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"code":"IMAGE-MIRROR-NOTFOUND-001","message":"Image mirror not found"}`))
	})

	_, err := client.Create(context.Background(), "cluster-a", ImageMirrorSeaplane{ID: "mirror-a"})
	if err == nil {
		t.Fatal("Create() error = nil, want not-found error")
	}
	if !strings.Contains(err.Error(), "AWS account") || !strings.Contains(err.Error(), "AWS_PROFILE") {
		t.Fatalf("error = %v, want account/profile hint", err)
	}
}
