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
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/blanketops/environments-server/pkg/platform"
	"github.com/blanketops/environments-server/pkg/store"
	"github.com/blanketops/environments-server/pkg/types"
)

// mockStore implements the store interface for testing
type mockStore struct {
	items  map[string]types.CRStatus
	events map[string][]types.CREvent
	errors map[string]error
}

func newMockStore() *mockStore {
	return &mockStore{
		items:  make(map[string]types.CRStatus),
		events: make(map[string][]types.CREvent),
		errors: make(map[string]error),
	}
}

func (m *mockStore) setItem(kind, ns, name string, item types.CRStatus) {
	key := kind + "/" + ns + "/" + name
	m.items[key] = item
}

func (m *mockStore) setError(kind, ns, name string, err error) {
	key := kind + "/" + ns + "/" + name
	m.errors[key] = err
}

func (m *mockStore) setEvents(kind, ns, name string, events []types.CREvent) {
	key := kind + "/" + ns + "/" + name
	m.events[key] = events
}

func (m *mockStore) isKnown(kind string) bool {
	_, ok := store.GVKMap[kind]
	return ok
}

func (m *mockStore) List(kind, namespace string) ([]types.CRStatus, error) {
	if !m.isKnown(kind) {
		return nil, store.StoreErr(400, "unknown kind: "+kind, "BadRequest")
	}

	var items []types.CRStatus
	for key, item := range m.items {
		if len(key) > len(kind)+1 && key[:len(kind)+1] == kind+"/" {
			if namespace == "" || item.Namespace == namespace {
				items = append(items, item)
			}
		}
	}
	return items, nil
}

func (m *mockStore) Get(kind, namespace, name string) (types.CRStatus, error) {
	if !m.isKnown(kind) {
		return types.CRStatus{}, store.StoreErr(404, kind+"/"+name+" not found", "NotFound")
	}

	key := kind + "/" + namespace + "/" + name
	if err, ok := m.errors[key]; ok {
		return types.CRStatus{}, err
	}

	if item, ok := m.items[key]; ok {
		return item, nil
	}
	return types.CRStatus{}, store.StoreErr(404, kind+"/"+name+" not found", "NotFound")
}

func (m *mockStore) Create(kind, defaultNS string, body types.CreateBody) (types.CRStatus, error) {
	if !m.isKnown(kind) {
		return types.CRStatus{}, store.StoreErr(400, "unknown kind: "+kind, "BadRequest")
	}

	name := body.Metadata.Name
	if name == "" {
		return types.CRStatus{}, store.StoreErr(400, "name is required", "BadRequest")
	}
	ns := body.Metadata.Namespace
	if ns == "" {
		ns = defaultNS
	}

	key := kind + "/" + ns + "/" + name
	if _, ok := m.items[key]; ok {
		return types.CRStatus{}, store.StoreErr(409, kind+"/"+name+" already exists", "AlreadyExists")
	}

	var specMap map[string]interface{}
	if body.Spec != nil {
		if err := json.Unmarshal(body.Spec, &specMap); err != nil {
			return types.CRStatus{}, store.StoreErr(500, err.Error(), "InternalServerError")
		}
	}

	item := types.CRStatus{
		Name:        name,
		Namespace:   ns,
		Kind:        kind,
		Phase:       "Pending",
		Generation:  1,
		Labels:      body.Metadata.Labels,
		Annotations: body.Metadata.Annotations,
		Spec:        body.Spec,
	}

	m.items[key] = item
	return item, nil
}

func (m *mockStore) Patch(kind, namespace, name string, body types.PatchBody) (types.CRStatus, error) {
	if !m.isKnown(kind) {
		return types.CRStatus{}, store.StoreErr(404, kind+"/"+name+" not found", "NotFound")
	}

	key := kind + "/" + namespace + "/" + name
	if err, ok := m.errors[key]; ok {
		return types.CRStatus{}, err
	}

	item, ok := m.items[key]
	if !ok {
		return types.CRStatus{}, store.StoreErr(404, kind+"/"+name+" not found", "NotFound")
	}

	if body.Spec != nil {
		item.Spec = body.Spec
	}
	if body.Metadata != nil {
		if body.Metadata.Labels != nil {
			if item.Labels == nil {
				item.Labels = make(map[string]string)
			}
			for k, v := range body.Metadata.Labels {
				item.Labels[k] = v
			}
		}
		if body.Metadata.Annotations != nil {
			if item.Annotations == nil {
				item.Annotations = make(map[string]string)
			}
			for k, v := range body.Metadata.Annotations {
				item.Annotations[k] = v
			}
		}
	}
	item.Generation++
	m.items[key] = item
	return item, nil
}

func (m *mockStore) Delete(kind, namespace, name string) (types.DeleteResponse, error) {
	if !m.isKnown(kind) {
		return types.DeleteResponse{}, store.StoreErr(404, kind+"/"+name+" not found", "NotFound")
	}

	key := kind + "/" + namespace + "/" + name
	if err, ok := m.errors[key]; ok {
		return types.DeleteResponse{}, err
	}

	if _, ok := m.items[key]; !ok {
		return types.DeleteResponse{}, store.StoreErr(404, kind+"/"+name+" not found", "NotFound")
	}

	delete(m.items, key)
	return types.DeleteResponse{Name: name, Namespace: namespace, Kind: kind, Deleted: true}, nil
}

func (m *mockStore) GetEvents(kind, namespace, name string) ([]types.CREvent, error) {
	if !m.isKnown(kind) {
		return nil, store.StoreErr(404, kind+"/"+name+" not found", "NotFound")
	}

	// Check if resource exists
	key := kind + "/" + namespace + "/" + name
	if _, ok := m.items[key]; !ok {
		return nil, store.StoreErr(404, kind+"/"+name+" not found", "NotFound")
	}

	if events, ok := m.events[key]; ok {
		return events, nil
	}
	return []types.CREvent{}, nil
}

// TestHandleHealth tests the health endpoint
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

// TestCors tests CORS handling
func TestCors(t *testing.T) {
	innerCalled := false
	inner := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		innerCalled = true
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})

	handler := Cors(inner)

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

// TestSetupRoutes tests that routes are set up correctly
func TestSetupRoutes(t *testing.T) {
	mux := SetupRoutes(nil)
	if mux == nil {
		t.Error("SetupRoutes returned nil")
	}
}

// TestPlatformDependencies_Exported tests that PlatformDependencies is exported
func TestPlatformDependencies_Exported(t *testing.T) {
	if platform.PlatformDependencies == nil {
		t.Fatal("PlatformDependencies is nil")
	}
	if len(platform.PlatformDependencies) == 0 {
		t.Error("PlatformDependencies is empty")
	}

	found := make(map[string]bool)
	for _, dep := range platform.PlatformDependencies {
		found[dep.Kind] = true
	}

	expected := []string{"carvel", "argoevents", "tekton-pipelines", "tekton-dashboard", "shipwright", "crossplane", "externalsecrets", "buildstrategies", "flux", "knative", "kourier"}
	for _, exp := range expected {
		if !found[exp] {
			t.Errorf("Expected platform dependency %q not found", exp)
		}
	}
}

func newRequestWithBody(method, path string, body any) *http.Request {
	bodyBytes, _ := json.Marshal(body)
	req := httptest.NewRequest(method, path, io.NopCloser(bytes.NewReader(bodyBytes)))
	req.Header.Set("Content-Type", "application/json")
	return req
}

// TestHandleCreate_Build tests creating a Build resource
func TestHandleCreate_Build(t *testing.T) {
	mockStore := newMockStore()
	mux := SetupRoutes(mockStore)

	body := types.CreateBody{
		Metadata: types.CreateMetadata{
			Name:      "test-build",
			Namespace: "test-ns",
			Labels:    map[string]string{"app": "test"},
		},
		Spec: json.RawMessage(`{"image":"ghcr.io/test/app:v1","strategy":{"name":"kaniko","kind":"ClusterBuildStrategy"},"source":{"url":"git@github.com:test/repo.git","revision":"main"}}`),
	}

	w := httptest.NewRecorder()
	req := newRequestWithBody(http.MethodPost, "/api/v1/builds?namespace=test-ns", body)
	mux.ServeHTTP(w, req)

	if w.Code != http.StatusCreated {
		t.Errorf("Status = %d, want %d", w.Code, http.StatusCreated)
	}

	var resp types.CRStatus
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("Unmarshal failed: %v", err)
	}
	if resp.Name != "test-build" {
		t.Errorf("Name = %q, want test-build", resp.Name)
	}
	if resp.Kind != "builds" {
		t.Errorf("Kind = %q, want builds", resp.Kind)
	}
	if resp.Namespace != "test-ns" {
		t.Errorf("Namespace = %q, want test-ns", resp.Namespace)
	}
	if resp.Phase != "Pending" {
		t.Errorf("Phase = %q, want Pending", resp.Phase)
	}
	if resp.Labels["app"] != "test" {
		t.Errorf("Labels = %v, want app=test", resp.Labels)
	}
}

// TestHandleCreate_Deployment tests creating a Deployment resource
func TestHandleCreate_Deployment(t *testing.T) {
	mockStore := newMockStore()
	mux := SetupRoutes(mockStore)

	body := types.CreateBody{
		Metadata: types.CreateMetadata{
			Name:      "test-deploy",
			Namespace: "test-ns",
			Labels:    map[string]string{"app": "test"},
		},
		Spec: json.RawMessage(`{"replicas":3,"serviceUnitRef":{"name":"test-api","namespace":"test-ns"},"strategy":"RollingUpdate"}`),
	}

	w := httptest.NewRecorder()
	req := newRequestWithBody(http.MethodPost, "/api/v1/deployments?namespace=test-ns", body)
	mux.ServeHTTP(w, req)

	if w.Code != http.StatusCreated {
		t.Errorf("Status = %d, want %d", w.Code, http.StatusCreated)
	}

	var resp types.CRStatus
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("Unmarshal failed: %v", err)
	}
	if resp.Name != "test-deploy" {
		t.Errorf("Name = %q, want test-deploy", resp.Name)
	}
	if resp.Kind != "deployments" {
		t.Errorf("Kind = %q, want deployments", resp.Kind)
	}
}

// TestHandleCreate_GitRepository tests creating a GitRepository resource
func TestHandleCreate_GitRepository(t *testing.T) {
	mockStore := newMockStore()
	mux := SetupRoutes(mockStore)

	body := types.CreateBody{
		Metadata: types.CreateMetadata{
			Name:      "test-repo",
			Namespace: "test-ns",
			Labels:    map[string]string{"app": "test"},
		},
		Spec: json.RawMessage(`{"provider":"github","repository":{"owner":"test","name":"repo"},"webhooks":[{"events":["push"]}]}`),
	}

	w := httptest.NewRecorder()
	req := newRequestWithBody(http.MethodPost, "/api/v1/gitrepositories?namespace=test-ns", body)
	mux.ServeHTTP(w, req)

	if w.Code != http.StatusCreated {
		t.Errorf("Status = %d, want %d", w.Code, http.StatusCreated)
	}

	var resp types.CRStatus
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("Unmarshal failed: %v", err)
	}
	if resp.Name != "test-repo" {
		t.Errorf("Name = %q, want test-repo", resp.Name)
	}
	if resp.Kind != "gitrepositories" {
		t.Errorf("Kind = %q, want gitrepositories", resp.Kind)
	}
}

// TestHandleCreate_GitHubEvent tests creating a GitHubEvent resource
func TestHandleCreate_GitHubEvent(t *testing.T) {
	mockStore := newMockStore()
	mux := SetupRoutes(mockStore)

	body := types.CreateBody{
		Metadata: types.CreateMetadata{
			Name:      "test-event",
			Namespace: "test-ns",
			Labels:    map[string]string{"app": "test"},
		},
		Spec: json.RawMessage(`{"eventType":"push","repository":{"owner":"test","name":"repo"},"payload":{}}`),
	}

	w := httptest.NewRecorder()
	req := newRequestWithBody(http.MethodPost, "/api/v1/githubevents?namespace=test-ns", body)
	mux.ServeHTTP(w, req)

	if w.Code != http.StatusCreated {
		t.Errorf("Status = %d, want %d", w.Code, http.StatusCreated)
	}

	var resp types.CRStatus
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("Unmarshal failed: %v", err)
	}
	if resp.Name != "test-event" {
		t.Errorf("Name = %q, want test-event", resp.Name)
	}
	if resp.Kind != "githubevents" {
		t.Errorf("Kind = %q, want githubevents", resp.Kind)
	}
}

// TestHandleCreate_Package tests creating a Package resource
func TestHandleCreate_Package(t *testing.T) {
	mockStore := newMockStore()
	mux := SetupRoutes(mockStore)

	body := types.CreateBody{
		Metadata: types.CreateMetadata{
			Name:      "test-pkg",
			Namespace: "test-ns",
			Labels:    map[string]string{"app": "test"},
		},
		Spec: json.RawMessage(`{"packageName":"test-package","version":"v1.0.0","enabled":true}`),
	}

	w := httptest.NewRecorder()
	req := newRequestWithBody(http.MethodPost, "/api/v1/packages?namespace=test-ns", body)
	mux.ServeHTTP(w, req)

	if w.Code != http.StatusCreated {
		t.Errorf("Status = %d, want %d", w.Code, http.StatusCreated)
	}

	var resp types.CRStatus
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("Unmarshal failed: %v", err)
	}
	if resp.Name != "test-pkg" {
		t.Errorf("Name = %q, want test-pkg", resp.Name)
	}
	if resp.Kind != "packages" {
		t.Errorf("Kind = %q, want packages", resp.Kind)
	}
}

// TestHandleCreate_Route tests creating a Route resource
func TestHandleCreate_Route(t *testing.T) {
	mockStore := newMockStore()
	mux := SetupRoutes(mockStore)

	body := types.CreateBody{
		Metadata: types.CreateMetadata{
			Name:      "test-route",
			Namespace: "test-ns",
			Labels:    map[string]string{"app": "test"},
		},
		Spec: json.RawMessage(`{"host":"test.example.com","path":"/","serviceUnit":"test-api","enabled":true}`),
	}

	w := httptest.NewRecorder()
	req := newRequestWithBody(http.MethodPost, "/api/v1/routes?namespace=test-ns", body)
	mux.ServeHTTP(w, req)

	if w.Code != http.StatusCreated {
		t.Errorf("Status = %d, want %d", w.Code, http.StatusCreated)
	}

	var resp types.CRStatus
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("Unmarshal failed: %v", err)
	}
	if resp.Name != "test-route" {
		t.Errorf("Name = %q, want test-route", resp.Name)
	}
	if resp.Kind != "routes" {
		t.Errorf("Kind = %q, want routes", resp.Kind)
	}
}

// TestHandleCreate_Domain tests creating a Domain resource
func TestHandleCreate_Domain(t *testing.T) {
	mockStore := newMockStore()
	mux := SetupRoutes(mockStore)

	body := types.CreateBody{
		Metadata: types.CreateMetadata{
			Name:      "test-domain",
			Namespace: "test-ns",
			Labels:    map[string]string{"app": "test"},
		},
		Spec: json.RawMessage(`{"host":"test.example.com","strategy":"tls","certIssued":false}`),
	}

	w := httptest.NewRecorder()
	req := newRequestWithBody(http.MethodPost, "/api/v1/domains?namespace=test-ns", body)
	mux.ServeHTTP(w, req)

	if w.Code != http.StatusCreated {
		t.Errorf("Status = %d, want %d", w.Code, http.StatusCreated)
	}

	var resp types.CRStatus
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("Unmarshal failed: %v", err)
	}
	if resp.Name != "test-domain" {
		t.Errorf("Name = %q, want test-domain", resp.Name)
	}
	if resp.Kind != "domains" {
		t.Errorf("Kind = %q, want domains", resp.Kind)
	}
}

// TestHandleCreate_PlatformDependency_Rejected tests that platform dependencies cannot be created
func TestHandleCreate_PlatformDependency_Rejected(t *testing.T) {
	mockStore := newMockStore()
	mux := SetupRoutes(mockStore)

	body := types.CreateBody{
		Metadata: types.CreateMetadata{
			Name:      "test-crossplane",
			Namespace: "test-ns",
		},
		Spec: json.RawMessage(`{}`),
	}

	w := httptest.NewRecorder()
	req := newRequestWithBody(http.MethodPost, "/api/v1/crossplane?namespace=test-ns", body)
	mux.ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("Status = %d, want %d", w.Code, http.StatusBadRequest)
	}

	var resp types.APIError
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("Unmarshal failed: %v", err)
	}
	if resp.Reason != "BadRequest" {
		t.Errorf("Reason = %q, want BadRequest", resp.Reason)
	}
}

// TestHandleCreate_InvalidJSON tests invalid JSON body
func TestHandleCreate_InvalidJSON(t *testing.T) {
	mockStore := newMockStore()
	mux := SetupRoutes(mockStore)

	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/builds?namespace=test-ns", io.NopCloser(bytes.NewReader([]byte("{invalid json"))))
	req.Header.Set("Content-Type", "application/json")
	mux.ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("Status = %d, want %d", w.Code, http.StatusBadRequest)
	}
}

// TestHandleCreate_UnknownKind tests unknown kind
func TestHandleCreate_UnknownKind(t *testing.T) {
	mockStore := newMockStore()
	mux := SetupRoutes(mockStore)

	body := types.CreateBody{
		Metadata: types.CreateMetadata{Name: "test"},
		Spec:     json.RawMessage(`{}`),
	}

	w := httptest.NewRecorder()
	req := newRequestWithBody(http.MethodPost, "/api/v1/unknownkind?namespace=test-ns", body)
	mux.ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("Status = %d, want %d", w.Code, http.StatusBadRequest)
	}
}

// TestHandleCreate_AlreadyExists tests duplicate creation
func TestHandleCreate_AlreadyExists(t *testing.T) {
	mockStore := newMockStore()
	mux := SetupRoutes(mockStore)

	body := types.CreateBody{
		Metadata: types.CreateMetadata{
			Name:      "test-build",
			Namespace: "test-ns",
		},
		Spec: json.RawMessage(`{}`),
	}

	// First creation
	w := httptest.NewRecorder()
	req := newRequestWithBody(http.MethodPost, "/api/v1/builds?namespace=test-ns", body)
	mux.ServeHTTP(w, req)
	if w.Code != http.StatusCreated {
		t.Fatalf("First create failed: %d", w.Code)
	}

	// Second creation - should fail
	w = httptest.NewRecorder()
	req = newRequestWithBody(http.MethodPost, "/api/v1/builds?namespace=test-ns", body)
	mux.ServeHTTP(w, req)
	if w.Code != http.StatusConflict {
		t.Errorf("Status = %d, want %d", w.Code, http.StatusConflict)
	}
}

// TestHandleGet tests getting a resource
func TestHandleGet(t *testing.T) {
	mockStore := newMockStore()
	mux := SetupRoutes(mockStore)

	// Pre-populate store
	item := types.CRStatus{
		Name:       "test-build",
		Namespace:  "test-ns",
		Kind:       "builds",
		Phase:      "Running",
		Generation: 1,
		Labels:     map[string]string{"app": "test"},
	}
	mockStore.setItem("builds", "test-ns", "test-build", item)

	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/builds/test-ns/test-build", nil)
	mux.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Status = %d, want %d", w.Code, http.StatusOK)
	}

	var resp types.CRStatus
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("Unmarshal failed: %v", err)
	}
	if resp.Name != "test-build" {
		t.Errorf("Name = %q, want test-build", resp.Name)
	}
	if resp.Phase != "Running" {
		t.Errorf("Phase = %q, want Running", resp.Phase)
	}
}

// TestHandleGet_NotFound tests getting non-existent resource
func TestHandleGet_NotFound(t *testing.T) {
	mockStore := newMockStore()
	mux := SetupRoutes(mockStore)

	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/builds/test-ns/nonexistent", nil)
	mux.ServeHTTP(w, req)

	if w.Code != http.StatusNotFound {
		t.Errorf("Status = %d, want %d", w.Code, http.StatusNotFound)
	}
}

// TestHandleGet_UnknownKind tests unknown kind
func TestHandleGet_UnknownKind(t *testing.T) {
	mockStore := newMockStore()
	mux := SetupRoutes(mockStore)

	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/unknownkind/test-ns/test", nil)
	mux.ServeHTTP(w, req)

	if w.Code != http.StatusNotFound {
		t.Errorf("Status = %d, want %d", w.Code, http.StatusNotFound)
	}
}

// TestHandleList tests listing resources
func TestHandleList(t *testing.T) {
	mockStore := newMockStore()
	mux := SetupRoutes(mockStore)

	// Pre-populate store
	items := []types.CRStatus{
		{Name: "build-1", Namespace: "ns1", Kind: "builds", Phase: "Running"},
		{Name: "build-2", Namespace: "ns1", Kind: "builds", Phase: "Pending"},
		{Name: "build-3", Namespace: "ns2", Kind: "builds", Phase: "Failed"},
	}
	for _, item := range items {
		mockStore.setItem("builds", item.Namespace, item.Name, item)
	}

	// List all
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/builds", nil)
	mux.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Status = %d, want %d", w.Code, http.StatusOK)
	}

	var resp types.ListResponse
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("Unmarshal failed: %v", err)
	}
	if resp.Total != 3 {
		t.Errorf("Total = %d, want 3", resp.Total)
	}

	// List with namespace filter
	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/v1/builds?namespace=ns1", nil)
	mux.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Status = %d, want %d", w.Code, http.StatusOK)
	}

	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("Unmarshal failed: %v", err)
	}
	if resp.Total != 2 {
		t.Errorf("Total = %d, want 2", resp.Total)
	}
}

// TestHandleList_PlatformDependency tests listing platform dependencies
func TestHandleList_PlatformDependency(t *testing.T) {
	mockStore := newMockStore()
	mux := SetupRoutes(mockStore)

	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/crossplane", nil)
	mux.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Status = %d, want %d", w.Code, http.StatusOK)
	}

	var resp types.ListResponse
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("Unmarshal failed: %v", err)
	}
	if resp.Total != 1 {
		t.Errorf("Total = %d, want 1", resp.Total)
	}
	if resp.Items[0].Kind != "crossplane" {
		t.Errorf("Kind = %q, want crossplane", resp.Items[0].Kind)
	}
}

// TestHandlePatch tests patching a resource
func TestHandlePatch(t *testing.T) {
	mockStore := newMockStore()
	mux := SetupRoutes(mockStore)

	// Pre-populate store
	item := types.CRStatus{
		Name:       "test-build",
		Namespace:  "test-ns",
		Kind:       "builds",
		Phase:      "Running",
		Generation: 1,
		Labels:     map[string]string{"app": "test"},
		Spec:       json.RawMessage(`{"image":"ghcr.io/test/app:v1"}`),
	}
	mockStore.setItem("builds", "test-ns", "test-build", item)

	body := types.PatchBody{
		Metadata: &types.PatchMetadata{
			Labels: map[string]string{"app": "test", "version": "v2"},
		},
		Spec: json.RawMessage(`{"image":"ghcr.io/test/app:v2"}`),
	}

	w := httptest.NewRecorder()
	req := newRequestWithBody(http.MethodPatch, "/api/v1/builds/test-ns/test-build", body)
	mux.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Status = %d, want %d", w.Code, http.StatusOK)
	}

	var resp types.CRStatus
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("Unmarshal failed: %v", err)
	}
	if resp.Generation != 2 {
		t.Errorf("Generation = %d, want 2", resp.Generation)
	}
	if resp.Labels["version"] != "v2" {
		t.Errorf("Labels = %v, want version=v2", resp.Labels)
	}
	var specMap map[string]string
	if err := json.Unmarshal(resp.Spec, &specMap); err != nil {
		t.Fatalf("Unmarshal spec failed: %v", err)
	}
	if specMap["image"] != "ghcr.io/test/app:v2" {
		t.Errorf("Spec image = %q, want ghcr.io/test/app:v2", specMap["image"])
	}
}

// TestHandlePatch_NotFound tests patching non-existent resource
func TestHandlePatch_NotFound(t *testing.T) {
	mockStore := newMockStore()
	mux := SetupRoutes(mockStore)

	body := types.PatchBody{
		Spec: json.RawMessage(`{}`),
	}

	w := httptest.NewRecorder()
	req := newRequestWithBody(http.MethodPatch, "/api/v1/builds/test-ns/nonexistent", body)
	mux.ServeHTTP(w, req)

	if w.Code != http.StatusNotFound {
		t.Errorf("Status = %d, want %d", w.Code, http.StatusNotFound)
	}
}

// TestHandlePatch_InvalidJSON tests invalid JSON body
func TestHandlePatch_InvalidJSON(t *testing.T) {
	mockStore := newMockStore()
	mux := SetupRoutes(mockStore)

	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPatch, "/api/v1/builds/test-ns/test", io.NopCloser(bytes.NewReader([]byte("{invalid"))))
	req.Header.Set("Content-Type", "application/json")
	mux.ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("Status = %d, want %d", w.Code, http.StatusBadRequest)
	}
}

// TestHandleDelete tests deleting a resource
func TestHandleDelete(t *testing.T) {
	mockStore := newMockStore()
	mux := SetupRoutes(mockStore)

	// Pre-populate store
	item := types.CRStatus{
		Name:      "test-build",
		Namespace: "test-ns",
		Kind:      "builds",
		Phase:     "Running",
	}
	mockStore.setItem("builds", "test-ns", "test-build", item)

	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodDelete, "/api/v1/builds/test-ns/test-build", nil)
	mux.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Status = %d, want %d", w.Code, http.StatusOK)
	}

	var resp types.DeleteResponse
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("Unmarshal failed: %v", err)
	}
	if !resp.Deleted {
		t.Errorf("Deleted = %v, want true", resp.Deleted)
	}
	if resp.Name != "test-build" {
		t.Errorf("Name = %q, want test-build", resp.Name)
	}
	if resp.Kind != "builds" {
		t.Errorf("Kind = %q, want builds", resp.Kind)
	}
}

// TestHandleDelete_NotFound tests deleting non-existent resource
func TestHandleDelete_NotFound(t *testing.T) {
	mockStore := newMockStore()
	mux := SetupRoutes(mockStore)

	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodDelete, "/api/v1/builds/test-ns/nonexistent", nil)
	mux.ServeHTTP(w, req)

	if w.Code != http.StatusNotFound {
		t.Errorf("Status = %d, want %d", w.Code, http.StatusNotFound)
	}
}

// TestHandleDelete_PlatformDependency tests deleting platform dependency
func TestHandleDelete_PlatformDependency(t *testing.T) {
	mockStore := newMockStore()
	mux := SetupRoutes(mockStore)

	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodDelete, "/api/v1/crossplane/test-ns/test", nil)
	mux.ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("Status = %d, want %d", w.Code, http.StatusBadRequest)
	}

	var resp types.APIError
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("Unmarshal failed: %v", err)
	}
	if resp.Reason != "BadRequest" {
		t.Errorf("Reason = %q, want BadRequest", resp.Reason)
	}
}

// TestHandleEvents tests getting events for a resource
func TestHandleEvents(t *testing.T) {
	mockStore := newMockStore()
	mux := SetupRoutes(mockStore)

	// Pre-populate store with resource
	item := types.CRStatus{
		Name:       "test-build",
		Namespace:  "test-ns",
		Kind:       "builds",
		Phase:      "Running",
		Generation: 1,
	}
	mockStore.setItem("builds", "test-ns", "test-build", item)

	// Pre-populate events
	events := []types.CREvent{
		{Type: "Normal", Reason: "Created", Message: "Resource created", Count: 1, FirstTime: "2024-01-01T00:00:00Z", LastTime: "2024-01-01T00:00:00Z"},
		{Type: "Normal", Reason: "Updated", Message: "Resource updated", Count: 2, FirstTime: "2024-01-01T00:00:00Z", LastTime: "2024-01-01T01:00:00Z"},
	}
	mockStore.setEvents("builds", "test-ns", "test-build", events)

	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/builds/test-ns/test-build/events", nil)
	mux.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Status = %d, want %d", w.Code, http.StatusOK)
	}

	var resp []types.CREvent
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("Unmarshal failed: %v", err)
	}
	if len(resp) != 2 {
		t.Errorf("Events count = %d, want 2", len(resp))
	}
	if resp[0].Reason != "Created" {
		t.Errorf("First event reason = %q, want Created", resp[0].Reason)
	}
	if resp[1].Reason != "Updated" {
		t.Errorf("Second event reason = %q, want Updated", resp[1].Reason)
	}
}

// TestHandleEvents_NotFound tests getting events for non-existent resource
func TestHandleEvents_NotFound(t *testing.T) {
	mockStore := newMockStore()
	mux := SetupRoutes(mockStore)

	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/builds/test-ns/nonexistent/events", nil)
	mux.ServeHTTP(w, req)

	if w.Code != http.StatusNotFound {
		t.Errorf("Status = %d, want %d", w.Code, http.StatusNotFound)
	}
}

// TestHandleDebug tests getting debug info for a resource
func TestHandleDebug(t *testing.T) {
	mockStore := newMockStore()
	mux := SetupRoutes(mockStore)

	// Pre-populate store
	item := types.CRStatus{
		Name:       "test-build",
		Namespace:  "test-ns",
		Kind:       "builds",
		Phase:      "Running",
		Generation: 1,
		Conditions: []types.Condition{
			{Type: "Ready", Status: "True", Reason: "Reconciled", Message: "Build completed"},
		},
	}
	mockStore.setItem("builds", "test-ns", "test-build", item)

	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/builds/test-ns/test-build/debug", nil)
	mux.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Status = %d, want %d", w.Code, http.StatusOK)
	}

	var resp types.DebugInfo
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("Unmarshal failed: %v", err)
	}
	if resp.Name != "test-build" {
		t.Errorf("Name = %q, want test-build", resp.Name)
	}
	if resp.Kind != "builds" {
		t.Errorf("Kind = %q, want builds", resp.Kind)
	}
	if resp.QueueDepth != 1 {
		t.Errorf("QueueDepth = %d, want 1", resp.QueueDepth)
	}
	if resp.WorkerSlot != 2 {
		t.Errorf("WorkerSlot = %d, want 2", resp.WorkerSlot)
	}
	if resp.LastError != nil {
		t.Errorf("LastError = %v, want nil for Running phase", resp.LastError)
	}
}

// TestHandleDebug_FailedPhase tests debug info for failed resource
func TestHandleDebug_FailedPhase(t *testing.T) {
	mockStore := newMockStore()
	mux := SetupRoutes(mockStore)

	item := types.CRStatus{
		Name:       "test-build",
		Namespace:  "test-ns",
		Kind:       "builds",
		Phase:      "Failed",
		Generation: 1,
		Conditions: []types.Condition{
			{Type: "Ready", Status: "False", Reason: "Failed", Message: "Build failed: image pull error"},
		},
	}
	mockStore.setItem("builds", "test-ns", "test-build", item)

	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/builds/test-ns/test-build/debug", nil)
	mux.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Status = %d, want %d", w.Code, http.StatusOK)
	}

	var resp types.DebugInfo
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("Unmarshal failed: %v", err)
	}
	if resp.ReconcileAttempts != 3 {
		t.Errorf("ReconcileAttempts = %d, want 3 for Failed phase", resp.ReconcileAttempts)
	}
	if resp.LastError == nil {
		t.Error("LastError should be set for Failed phase")
	} else if *resp.LastError != "Build failed: image pull error" {
		t.Errorf("LastError = %q, want Build failed: image pull error", *resp.LastError)
	}
	if resp.WorkerSlot != -1 {
		t.Errorf("WorkerSlot = %d, want -1 for Failed phase", resp.WorkerSlot)
	}
}

// TestHandleDebug_NotFound tests debug for non-existent resource
func TestHandleDebug_NotFound(t *testing.T) {
	mockStore := newMockStore()
	mux := SetupRoutes(mockStore)

	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/builds/test-ns/nonexistent/debug", nil)
	mux.ServeHTTP(w, req)

	if w.Code != http.StatusNotFound {
		t.Errorf("Status = %d, want %d", w.Code, http.StatusNotFound)
	}
}

// TestHandleDebug_UnknownKind tests debug for unknown kind
func TestHandleDebug_UnknownKind(t *testing.T) {
	mockStore := newMockStore()
	mux := SetupRoutes(mockStore)

	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/unknownkind/test-ns/test/debug", nil)
	mux.ServeHTTP(w, req)

	if w.Code != http.StatusNotFound {
		t.Errorf("Status = %d, want %d", w.Code, http.StatusNotFound)
	}
}

// TestFullCRUD_Build tests full CRUD cycle for Build
func TestFullCRUD_Build(t *testing.T) {
	mockStore := newMockStore()
	mux := SetupRoutes(mockStore)

	// Create
	createBody := types.CreateBody{
		Metadata: types.CreateMetadata{
			Name:      "crud-build",
			Namespace: "test-ns",
			Labels:    map[string]string{"test": "crud"},
		},
		Spec: json.RawMessage(`{"image":"ghcr.io/test/app:v1"}`),
	}
	w := httptest.NewRecorder()
	req := newRequestWithBody(http.MethodPost, "/api/v1/builds?namespace=test-ns", createBody)
	mux.ServeHTTP(w, req)
	if w.Code != http.StatusCreated {
		t.Fatalf("Create failed: %d", w.Code)
	}

	// Get
	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/v1/builds/test-ns/crud-build", nil)
	mux.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("Get failed: %d", w.Code)
	}
	var item types.CRStatus
	if err := json.Unmarshal(w.Body.Bytes(), &item); err != nil {
		t.Fatalf("Get unmarshal failed: %v", err)
	}
	if item.Name != "crud-build" {
		t.Errorf("Get: Name = %q, want crud-build", item.Name)
	}

	// List
	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/v1/builds?namespace=test-ns", nil)
	mux.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("List failed: %d", w.Code)
	}
	var listResp types.ListResponse
	if err := json.Unmarshal(w.Body.Bytes(), &listResp); err != nil {
		t.Fatalf("List unmarshal failed: %v", err)
	}
	if listResp.Total != 1 {
		t.Errorf("List: Total = %d, want 1", listResp.Total)
	}

	// Patch
	patchBody := types.PatchBody{
		Metadata: &types.PatchMetadata{
			Labels: map[string]string{"test": "crud", "patched": "true"},
		},
		Spec: json.RawMessage(`{"image":"ghcr.io/test/app:v2"}`),
	}
	w = httptest.NewRecorder()
	req = newRequestWithBody(http.MethodPatch, "/api/v1/builds/test-ns/crud-build", patchBody)
	mux.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("Patch failed: %d", w.Code)
	}
	if err := json.Unmarshal(w.Body.Bytes(), &item); err != nil {
		t.Fatalf("Patch unmarshal failed: %v", err)
	}
	if item.Generation != 2 {
		t.Errorf("Patch: Generation = %d, want 2", item.Generation)
	}
	if item.Labels["patched"] != "true" {
		t.Errorf("Patch: Labels = %v, want patched=true", item.Labels)
	}

	// Delete
	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodDelete, "/api/v1/builds/test-ns/crud-build", nil)
	mux.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("Delete failed: %d", w.Code)
	}

	// Verify deleted
	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/v1/builds/test-ns/crud-build", nil)
	mux.ServeHTTP(w, req)
	if w.Code != http.StatusNotFound {
		t.Errorf("Get after delete: Status = %d, want %d", w.Code, http.StatusNotFound)
	}
}

// TestAllResourceTypes_CRUD tests CRUD for all resource types
func TestAllResourceTypes_CRUD(t *testing.T) {
	resourceTypes := map[string]types.CreateBody{
		"builds": {
			Metadata: types.CreateMetadata{Name: "test-build", Namespace: "test-ns"},
			Spec:     json.RawMessage(`{"image":"ghcr.io/test/app:v1"}`),
		},
		"deployments": {
			Metadata: types.CreateMetadata{Name: "test-deploy", Namespace: "test-ns"},
			Spec:     json.RawMessage(`{"replicas":3}`),
		},
		"gitrepositories": {
			Metadata: types.CreateMetadata{Name: "test-repo", Namespace: "test-ns"},
			Spec:     json.RawMessage(`{"provider":"github","repository":{"owner":"test","name":"repo"}}`),
		},
		"githubevents": {
			Metadata: types.CreateMetadata{Name: "test-event", Namespace: "test-ns"},
			Spec:     json.RawMessage(`{"eventType":"push"}`),
		},
		"packages": {
			Metadata: types.CreateMetadata{Name: "test-pkg", Namespace: "test-ns"},
			Spec:     json.RawMessage(`{"packageName":"test","version":"v1"}`),
		},
		"routes": {
			Metadata: types.CreateMetadata{Name: "test-route", Namespace: "test-ns"},
			Spec:     json.RawMessage(`{"host":"test.example.com","path":"/"}`),
		},
		"domains": {
			Metadata: types.CreateMetadata{Name: "test-domain", Namespace: "test-ns"},
			Spec:     json.RawMessage(`{"host":"test.example.com"}`),
		},
	}

	for kind, createBody := range resourceTypes {
		t.Run(kind, func(t *testing.T) {
			mockStore := newMockStore()
			mux := SetupRoutes(mockStore)

			// Create
			w := httptest.NewRecorder()
			req := newRequestWithBody(http.MethodPost, "/api/v1/"+kind+"?namespace=test-ns", createBody)
			mux.ServeHTTP(w, req)
			if w.Code != http.StatusCreated {
				t.Errorf("Create %s: Status = %d, want %d", kind, w.Code, http.StatusCreated)
				return
			}

			// Get
			w = httptest.NewRecorder()
			req = httptest.NewRequest(http.MethodGet, "/api/v1/"+kind+"/test-ns/"+createBody.Metadata.Name, nil)
			mux.ServeHTTP(w, req)
			if w.Code != http.StatusOK {
				t.Errorf("Get %s: Status = %d, want %d", kind, w.Code, http.StatusOK)
				return
			}

			// Patch
			patchBody := types.PatchBody{
				Metadata: &types.PatchMetadata{
					Labels: map[string]string{"patched": "true"},
				},
			}
			w = httptest.NewRecorder()
			req = newRequestWithBody(http.MethodPatch, "/api/v1/"+kind+"/test-ns/"+createBody.Metadata.Name, patchBody)
			mux.ServeHTTP(w, req)
			if w.Code != http.StatusOK {
				t.Errorf("Patch %s: Status = %d, want %d", kind, w.Code, http.StatusOK)
				return
			}

			// Delete
			w = httptest.NewRecorder()
			req = httptest.NewRequest(http.MethodDelete, "/api/v1/"+kind+"/test-ns/"+createBody.Metadata.Name, nil)
			mux.ServeHTTP(w, req)
			if w.Code != http.StatusOK {
				t.Errorf("Delete %s: Status = %d, want %d", kind, w.Code, http.StatusOK)
				return
			}
		})
	}
}

// TestPlatformDependency_List tests listing all platform dependencies
func TestPlatformDependency_List(t *testing.T) {
	mockStore := newMockStore()
	mux := SetupRoutes(mockStore)

	platformDeps := []string{"carvel", "argoevents", "tekton-pipelines", "tekton-dashboard", "shipwright", "crossplane", "externalsecrets", "buildstrategies", "flux", "knative", "kourier"}

	for _, dep := range platformDeps {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/api/v1/"+dep, nil)
		mux.ServeHTTP(w, req)

		if w.Code != http.StatusOK {
			t.Errorf("List %s: Status = %d, want %d", dep, w.Code, http.StatusOK)
			continue
		}

		var resp types.ListResponse
		if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
			t.Fatalf("Unmarshal failed: %v", err)
		}
		if resp.Total != 1 {
			t.Errorf("List %s: Total = %d, want 1", dep, resp.Total)
		}
		if resp.Items[0].Kind != dep {
			t.Errorf("List %s: Kind = %q, want %s", dep, resp.Items[0].Kind, dep)
		}
	}
}

// TestMultipleNamespaces tests namespace isolation
func TestMultipleNamespaces(t *testing.T) {
	mockStore := newMockStore()
	mux := SetupRoutes(mockStore)

	// Create in ns1
	body1 := types.CreateBody{
		Metadata: types.CreateMetadata{Name: "build-1", Namespace: "ns1"},
		Spec:     json.RawMessage(`{}`),
	}
	w := httptest.NewRecorder()
	req := newRequestWithBody(http.MethodPost, "/api/v1/builds?namespace=ns1", body1)
	mux.ServeHTTP(w, req)
	if w.Code != http.StatusCreated {
		t.Fatalf("Create in ns1 failed: %d", w.Code)
	}

	// Create in ns2
	body2 := types.CreateBody{
		Metadata: types.CreateMetadata{Name: "build-2", Namespace: "ns2"},
		Spec:     json.RawMessage(`{}`),
	}
	w = httptest.NewRecorder()
	req = newRequestWithBody(http.MethodPost, "/api/v1/builds?namespace=ns2", body2)
	mux.ServeHTTP(w, req)
	if w.Code != http.StatusCreated {
		t.Fatalf("Create in ns2 failed: %d", w.Code)
	}

	// List ns1
	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/v1/builds?namespace=ns1", nil)
	mux.ServeHTTP(w, req)
	var resp types.ListResponse
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("List ns1 unmarshal failed: %v", err)
	}
	if resp.Total != 1 {
		t.Errorf("List ns1: Total = %d, want 1", resp.Total)
	}
	if resp.Items[0].Namespace != "ns1" {
		t.Errorf("List ns1: Namespace = %q, want ns1", resp.Items[0].Namespace)
	}

	// List ns2
	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/v1/builds?namespace=ns2", nil)
	mux.ServeHTTP(w, req)
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("List ns2 unmarshal failed: %v", err)
	}
	if resp.Total != 1 {
		t.Errorf("List ns2: Total = %d, want 1", resp.Total)
	}
	if resp.Items[0].Namespace != "ns2" {
		t.Errorf("List ns2: Namespace = %q, want ns2", resp.Items[0].Namespace)
	}

	// List all
	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/v1/builds", nil)
	mux.ServeHTTP(w, req)
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("List all unmarshal failed: %v", err)
	}
	if resp.Total != 2 {
		t.Errorf("List all: Total = %d, want 2", resp.Total)
	}
}

// TestStoreErrorHandling tests store error propagation
func TestStoreErrorHandling(t *testing.T) {
	mockStore := newMockStore()
	mux := SetupRoutes(mockStore)

	// Set an internal server error
	mockStore.setError("builds", "test-ns", "error-build", fmt.Errorf("internal error"))

	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/builds/test-ns/error-build", nil)
	mux.ServeHTTP(w, req)

	if w.Code != http.StatusInternalServerError {
		t.Errorf("Status = %d, want %d", w.Code, http.StatusInternalServerError)
	}
}

// TestBuildDebugInfo_PendingPhase tests debug info for pending phase
func TestBuildDebugInfo_PendingPhase(t *testing.T) {
	mockStore := newMockStore()
	mux := SetupRoutes(mockStore)

	item := types.CRStatus{
		Name:       "test-build",
		Namespace:  "test-ns",
		Kind:       "builds",
		Phase:      "Pending",
		Generation: 1,
	}
	mockStore.setItem("builds", "test-ns", "test-build", item)

	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/builds/test-ns/test-build/debug", nil)
	mux.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Status = %d, want %d", w.Code, http.StatusOK)
	}

	var resp types.DebugInfo
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("Pending debug unmarshal failed: %v", err)
	}
	if resp.QueueDepth != 1 {
		t.Errorf("QueueDepth = %d, want 1 for Pending", resp.QueueDepth)
	}
	if resp.WorkerSlot != 2 {
		t.Errorf("WorkerSlot = %d, want 2 for Pending", resp.WorkerSlot)
	}
	if resp.ReconcileAttempts != 1 {
		t.Errorf("ReconcileAttempts = %d, want 1 for Pending", resp.ReconcileAttempts)
	}
}

// TestBuildDebugInfo_UnknownPhase tests debug info for unknown phase
func TestBuildDebugInfo_UnknownPhase(t *testing.T) {
	mockStore := newMockStore()
	mux := SetupRoutes(mockStore)

	item := types.CRStatus{
		Name:       "test-build",
		Namespace:  "test-ns",
		Kind:       "builds",
		Phase:      "Unknown",
		Generation: 1,
	}
	mockStore.setItem("builds", "test-ns", "test-build", item)

	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/builds/test-ns/test-build/debug", nil)
	mux.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("Status = %d, want %d", w.Code, http.StatusOK)
	}

	var resp types.DebugInfo
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("Unknown debug unmarshal failed: %v", err)
	}
	if resp.QueueDepth != -1 {
		t.Errorf("QueueDepth = %d, want -1 for Unknown", resp.QueueDepth)
	}
	if resp.WorkerSlot != -1 {
		t.Errorf("WorkerSlot = %d, want -1 for Unknown", resp.WorkerSlot)
	}
	if resp.ReconcileAttempts != 1 {
		t.Errorf("ReconcileAttempts = %d, want 1 for Unknown", resp.ReconcileAttempts)
	}
}

// TestIsPlatformDependency tests the platform dependency check
func TestIsPlatformDependency(t *testing.T) {
	tests := []struct {
		kind     string
		expected bool
	}{
		{"carvel", true},
		{"argoevents", true},
		{"tekton-pipelines", true},
		{"tekton-dashboard", true},
		{"shipwright", true},
		{"crossplane", true},
		{"externalsecrets", true},
		{"buildstrategies", true},
		{"flux", true},
		{"knative", true},
		{"kourier", true},
		{"builds", false},
		{"deployments", false},
		{"gitrepositories", false},
		{"githubevents", false},
		{"packages", false},
		{"routes", false},
		{"domains", false},
		{"environments", false},
		{"serviceunits", false},
		{"unknown", false},
	}

	for _, tt := range tests {
		result := platform.IsPlatformDependency(tt.kind)
		if result != tt.expected {
			t.Errorf("IsPlatformDependency(%q) = %v, want %v", tt.kind, result, tt.expected)
		}
	}
}

// TestFilterPlatformDependencies tests filtering platform dependencies
func TestFilterPlatformDependencies(t *testing.T) {
	tests := []struct {
		kind     string
		expected int
	}{
		{"carvel", 1},
		{"crossplane", 1},
		{"builds", 0},
		{"unknown", 0},
	}

	for _, tt := range tests {
		result := platform.FilterPlatformDependencies(tt.kind)
		if len(result) != tt.expected {
			t.Errorf("FilterPlatformDependencies(%q) = %d items, want %d", tt.kind, len(result), tt.expected)
		}
		if tt.expected == 1 && result[0].Kind != tt.kind {
			t.Errorf("FilterPlatformDependencies(%q) = %q, want %q", tt.kind, result[0].Kind, tt.kind)
		}
	}
}

// TestGVKMap tests that all known kinds have GVK mappings
func TestGVKMap(t *testing.T) {
	expectedKinds := []string{
		"environments", "builds", "packages",
		"serviceunits", "deployments", "gitrepositories",
		"githubevents", "routes", "domains",
	}

	for _, kind := range expectedKinds {
		if _, ok := store.GVKMap[kind]; !ok {
			t.Errorf("GVKMap missing kind: %s", kind)
		}
	}
}

// TestKnownKinds tests that KnownKinds includes all expected kinds
func TestKnownKinds(t *testing.T) {
	expectedKinds := []string{
		"environments", "builds", "packages",
		"serviceunits", "deployments", "gitrepositories",
		"githubevents", "routes", "domains",
		// Platform dependencies
		"carvel", "argoevents", "tekton-pipelines", "tekton-dashboard",
		"shipwright", "crossplane", "externalsecrets", "buildstrategies",
		"flux", "knative", "kourier",
	}

	knownMap := make(map[string]bool)
	for _, k := range store.KnownKinds {
		knownMap[k] = true
	}

	for _, kind := range expectedKinds {
		if !knownMap[kind] {
			t.Errorf("KnownKinds missing kind: %s", kind)
		}
	}
}

// TestEnvironment_CRUD tests full lifecycle with Environment-like workflow
func TestEnvironment_Workflow(t *testing.T) {
	mockStore := newMockStore()
	mux := SetupRoutes(mockStore)

	// 1. Create Environment
	envBody := types.CreateBody{
		Metadata: types.CreateMetadata{
			Name:      "test-env",
			Namespace: "test-ns",
			Labels:    map[string]string{"type": "staging"},
		},
		Spec: json.RawMessage(`{"applicationName":"test-app","environmentType":"staging","version":"v1.0.0","secretStore":{"provider":"aws","storeName":"test-aws"}}`),
	}
	w := httptest.NewRecorder()
	req := newRequestWithBody(http.MethodPost, "/api/v1/environments?namespace=test-ns", envBody)
	mux.ServeHTTP(w, req)
	if w.Code != http.StatusCreated {
		t.Fatalf("Create Environment failed: %d", w.Code)
	}

	// 2. Create Build for the environment
	buildBody := types.CreateBody{
		Metadata: types.CreateMetadata{
			Name:      "test-build",
			Namespace: "test-ns",
			Labels:    map[string]string{"environment": "test-env"},
		},
		Spec: json.RawMessage(`{"image":"ghcr.io/test/app:v1","strategy":{"name":"kaniko"},"source":{"url":"git@github.com:test/repo.git"}}`),
	}
	w = httptest.NewRecorder()
	req = newRequestWithBody(http.MethodPost, "/api/v1/builds?namespace=test-ns", buildBody)
	mux.ServeHTTP(w, req)
	if w.Code != http.StatusCreated {
		t.Fatalf("Create Build failed: %d", w.Code)
	}

	// 3. Create GitRepository for the build source
	gitRepoBody := types.CreateBody{
		Metadata: types.CreateMetadata{
			Name:      "test-repo",
			Namespace: "test-ns",
			Labels:    map[string]string{"environment": "test-env"},
		},
		Spec: json.RawMessage(`{"provider":"github","repository":{"owner":"test","name":"repo"},"webhooks":[{"events":["push"]}]}`),
	}
	w = httptest.NewRecorder()
	req = newRequestWithBody(http.MethodPost, "/api/v1/gitrepositories?namespace=test-ns", gitRepoBody)
	mux.ServeHTTP(w, req)
	if w.Code != http.StatusCreated {
		t.Fatalf("Create GitRepository failed: %d", w.Code)
	}

	// 4. Create GitHubEvent for webhook
	eventBody := types.CreateBody{
		Metadata: types.CreateMetadata{
			Name:      "push-event",
			Namespace: "test-ns",
			Labels:    map[string]string{"environment": "test-env"},
		},
		Spec: json.RawMessage(`{"eventType":"push","repository":{"owner":"test","name":"repo"}}`),
	}
	w = httptest.NewRecorder()
	req = newRequestWithBody(http.MethodPost, "/api/v1/githubevents?namespace=test-ns", eventBody)
	mux.ServeHTTP(w, req)
	if w.Code != http.StatusCreated {
		t.Fatalf("Create GitHubEvent failed: %d", w.Code)
	}

	// 5. Create Package
	pkgBody := types.CreateBody{
		Metadata: types.CreateMetadata{
			Name:      "test-pkg",
			Namespace: "test-ns",
			Labels:    map[string]string{"environment": "test-env"},
		},
		Spec: json.RawMessage(`{"packageName":"test-package","version":"v1.0.0","enabled":true}`),
	}
	w = httptest.NewRecorder()
	req = newRequestWithBody(http.MethodPost, "/api/v1/packages?namespace=test-ns", pkgBody)
	mux.ServeHTTP(w, req)
	if w.Code != http.StatusCreated {
		t.Fatalf("Create Package failed: %d", w.Code)
	}

	// 6. Create Route
	routeBody := types.CreateBody{
		Metadata: types.CreateMetadata{
			Name:      "test-route",
			Namespace: "test-ns",
			Labels:    map[string]string{"environment": "test-env"},
		},
		Spec: json.RawMessage(`{"host":"test.example.com","path":"/","serviceUnit":"test-api","enabled":true}`),
	}
	w = httptest.NewRecorder()
	req = newRequestWithBody(http.MethodPost, "/api/v1/routes?namespace=test-ns", routeBody)
	mux.ServeHTTP(w, req)
	if w.Code != http.StatusCreated {
		t.Fatalf("Create Route failed: %d", w.Code)
	}

	// 7. Create Domain
	domainBody := types.CreateBody{
		Metadata: types.CreateMetadata{
			Name:      "test-domain",
			Namespace: "test-ns",
			Labels:    map[string]string{"environment": "test-env"},
		},
		Spec: json.RawMessage(`{"host":"test.example.com","strategy":"tls"}`),
	}
	w = httptest.NewRecorder()
	req = newRequestWithBody(http.MethodPost, "/api/v1/domains?namespace=test-ns", domainBody)
	mux.ServeHTTP(w, req)
	if w.Code != http.StatusCreated {
		t.Fatalf("Create Domain failed: %d", w.Code)
	}

	// 8. List all resources in namespace - should have 7 items
	w = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/v1/environments?namespace=test-ns", nil)
	mux.ServeHTTP(w, req)
	var resp types.ListResponse
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("Environments list unmarshal failed: %v", err)
	}
	if resp.Total != 1 {
		t.Errorf("Environments list: Total = %d, want 1", resp.Total)
	}

	// 9. Verify all resources can be retrieved
	allKinds := []string{"environments", "builds", "gitrepositories", "githubevents", "packages", "routes", "domains"}
	allNames := []string{"test-env", "test-build", "test-repo", "push-event", "test-pkg", "test-route", "test-domain"}

	for i, kind := range allKinds {
		w = httptest.NewRecorder()
		req = httptest.NewRequest(http.MethodGet, "/api/v1/"+kind+"/test-ns/"+allNames[i], nil)
		mux.ServeHTTP(w, req)
		if w.Code != http.StatusOK {
			t.Errorf("Get %s/%s: Status = %d, want %d", kind, allNames[i], w.Code, http.StatusOK)
		}
	}
}
