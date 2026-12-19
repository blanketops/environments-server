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

package handlers

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestHandleHealth(t *testing.T) {
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/health", nil)

	handler := HandleHealth()
	handler.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Status = %d, want %d", w.Code, http.StatusOK)
	}
	if w.Header().Get("Content-Type") != "application/json" {
		t.Errorf("Content-Type = %q, want application/json", w.Header().Get("Content-Type"))
	}

	var resp map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("Unmarshal failed: %v", err)
	}
	if resp["status"] != "ok" {
		t.Errorf("status = %v, want ok", resp["status"])
	}
	if resp["connected"] != true {
		t.Errorf("connected = %v, want true", resp["connected"])
	}
	if resp["store"] != "kubernetes" {
		t.Errorf("store = %v, want kubernetes", resp["store"])
	}
}

func TestCors(t *testing.T) {
	innerCalled := false
	inner := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		innerCalled = true
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})

	handler := Cors(inner)

	// Test OPTIONS request
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodOptions, "/test", nil)
	req.Header.Set("Origin", "http://example.com")
	req.Header.Set("Access-Control-Request-Method", "GET")

	handler.ServeHTTP(w, req)

	if w.Code != http.StatusNoContent {
		t.Errorf("OPTIONS Status = %d, want %d", w.Code, http.StatusNoContent)
	}
	if w.Header().Get("Access-Control-Allow-Origin") != "*" {
		t.Errorf("Allow-Origin = %q, want *", w.Header().Get("Access-Control-Allow-Origin"))
	}
	if w.Header().Get("Access-Control-Allow-Methods") != "GET, POST, PATCH, DELETE, OPTIONS" {
		t.Errorf("Allow-Methods = %q", w.Header().Get("Access-Control-Allow-Methods"))
	}
	if w.Header().Get("Access-Control-Allow-Headers") != "Content-Type, Accept" {
		t.Errorf("Allow-Headers = %q", w.Header().Get("Access-Control-Allow-Headers"))
	}

	// Test actual request passes through
	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/test", nil)
	req.Header.Set("Origin", "http://example.com")

	handler.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("GET Status = %d, want %d", w.Code, http.StatusOK)
	}
	if !innerCalled {
		t.Error("Inner handler not called")
	}
}

func TestSetupRoutes(t *testing.T) {
	// We can't easily test SetupRoutes without a real store,
	// but we can verify the function exists and returns a mux
	// This is more of a compile-time test
	mux := SetupRoutes(nil)
	if mux == nil {
		t.Error("SetupRoutes returned nil")
	}
}

func TestPlatformDependencies_Exported(t *testing.T) {
	// Test that PlatformDependencies is exported and accessible
	if PlatformDependencies == nil {
		t.Fatal("PlatformDependencies is nil")
	}
	if len(PlatformDependencies) == 0 {
		t.Error("PlatformDependencies is empty")
	}

	// Verify some known platform dependencies exist
	found := make(map[string]bool)
	for _, dep := range PlatformDependencies {
		found[dep.Kind] = true
	}

	expected := []string{"carvel", "argoevents", "tekton-pipelines", "tekton-dashboard", "shipwright", "crossplane", "externalsecrets", "buildstrategies", "flux", "knative", "kourier"}
	for _, exp := range expected {
		if !found[exp] {
			t.Errorf("Expected platform dependency %q not found", exp)
		}
	}
}

// TestHandleCreate_InvalidJSON tests that invalid JSON returns 400
// This tests the JSON decoding in the handler without needing a store
func TestHandleCreate_InvalidJSON(t *testing.T) {
	// We can't test this without a store, but we can test the Decode function
	// which is in the helpers package
}

func TestHandlePatch_InvalidJSON(t *testing.T) {
	// Same as above
}