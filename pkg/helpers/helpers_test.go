/*
Copyright 2026 The BlanketOps Authors.
Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package helpers

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/blanketops/environments-server/pkg/types"
)

func TestWriteJSON(t *testing.T) {
	w := httptest.NewRecorder()
	v := map[string]string{"key": "value"}

	WriteJSON(w, 200, v)

	if w.Code != 200 {
		t.Errorf("Status code = %d, want 200", w.Code)
	}
	if w.Header().Get("Content-Type") != "application/json" {
		t.Errorf("Content-Type = %q, want application/json", w.Header().Get("Content-Type"))
	}

	var got map[string]string
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatalf("Unmarshal failed: %v", err)
	}
	if got["key"] != "value" {
		t.Errorf("Body = %v, want {key:value}", got)
	}
}

func TestWriteErr(t *testing.T) {
	w := httptest.NewRecorder()

	WriteErr(w, 404, "not found", "NotFound")

	if w.Code != 404 {
		t.Errorf("Status code = %d, want 404", w.Code)
	}
	if w.Header().Get("Content-Type") != "application/json" {
		t.Errorf("Content-Type = %q, want application/json", w.Header().Get("Content-Type"))
	}

	var got types.APIError
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatalf("Unmarshal failed: %v", err)
	}
	if got.Message != "not found" || got.Reason != "NotFound" || got.Code != 404 {
		t.Errorf("Error response = %+v, want {Message:not found, Reason:NotFound, Code:404}", got)
	}
}

func TestDecode_Success(t *testing.T) {
	body := `{"metadata":{"name":"test","namespace":"default"},"spec":{"replicas":3}}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/environments", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")

	got, err := Decode[types.CreateBody](req)
	if err != nil {
		t.Fatalf("Decode failed: %v", err)
	}

	if got.Metadata.Name != "test" || got.Metadata.Namespace != "default" {
		t.Errorf("Decoded = %+v, want name=test namespace=default", got)
	}
	var spec map[string]any
	if err := json.Unmarshal(got.Spec, &spec); err != nil {
		t.Fatalf("Unmarshal spec failed: %v", err)
	}
	if spec["replicas"] != float64(3) {
		t.Errorf("Spec replicas = %v, want 3", spec["replicas"])
	}
}

func TestDecode_InvalidJSON(t *testing.T) {
	body := `{"metadata":{invalid}}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/environments", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")

	_, err := Decode[types.CreateBody](req)
	if err == nil {
		t.Fatal("Expected error for invalid JSON")
	}
	if err.Error()[:21] != "invalid request body:" {
		t.Errorf("Error message = %q, want prefix 'invalid request body:'", err.Error())
	}
}

func TestDecode_EmptyBody(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/api/v1/environments", bytes.NewBufferString(""))
	req.Header.Set("Content-Type", "application/json")

	_, err := Decode[types.CreateBody](req)
	if err == nil {
		t.Fatal("Expected error for empty body")
	}
}

func TestPlatformDependencies_NotEmpty(t *testing.T) {
	if len(PlatformDependencies) == 0 {
		t.Fatal("PlatformDependencies should not be empty")
	}

	// Check that each dependency has required fields
	for _, dep := range PlatformDependencies {
		if dep.Name == "" {
			t.Errorf("Dependency missing Name: %+v", dep)
		}
		if dep.Namespace == "" {
			t.Errorf("Dependency missing Namespace: %+v", dep)
		}
		if dep.Kind == "" {
			t.Errorf("Dependency missing Kind: %+v", dep)
		}
		if dep.Phase == "" {
			t.Errorf("Dependency missing Phase: %+v", dep)
		}
	}
}

func TestPlatformDependencies_ContainsExpected(t *testing.T) {
	expected := []string{"carvel", "argoevents", "tekton-pipelines", "tekton-dashboard", "shipwright", "crossplane", "externalsecrets", "buildstrategies", "flux", "knative", "kourier"}

	found := make(map[string]bool)
	for _, dep := range PlatformDependencies {
		found[dep.Kind] = true
	}

	for _, exp := range expected {
		if !found[exp] {
			t.Errorf("Expected platform dependency %q not found", exp)
		}
	}
}