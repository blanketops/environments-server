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

package store

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/blanketops/environments-server/pkg/types"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	k8stypes "k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/dynamic/fake"
)

// TestStore provides a fake dynamic client for testing
type TestStore struct {
	*K8sStore
	client *fake.FakeDynamicClient
}

// scheme provides the necessary scheme for the fake client.
// Both singular and list kinds must be registered so that the fake dynamic
// client can handle List calls (which return an UnstructuredList).
// We also register the events.k8s.io/v1 GVR used by GetEvents.
var scheme = func() *runtime.Scheme {
	s := runtime.NewScheme()
	for _, gvk := range GVKMap {
		s.AddKnownTypes(gvk.GroupVersion(), &unstructured.Unstructured{})
		s.AddKnownTypeWithName(
			schema.GroupVersionKind{Group: gvk.Group, Version: gvk.Version, Kind: gvk.Kind + "List"},
			&unstructured.UnstructuredList{},
		)
	}
	// events.k8s.io/v1 — used by GetEvents
	eventsGV := schema.GroupVersion{Group: "events.k8s.io", Version: "v1"}
	s.AddKnownTypes(eventsGV, &unstructured.Unstructured{})
	s.AddKnownTypeWithName(
		schema.GroupVersionKind{Group: "events.k8s.io", Version: "v1", Kind: "EventList"},
		&unstructured.UnstructuredList{},
	)
	return s
}()

func NewTestStore() *TestStore {
	client := fake.NewSimpleDynamicClient(scheme)
	store := &K8sStore{client: client}
	return &TestStore{K8sStore: store, client: client}
}

func TestK8sStore_IsKnown(t *testing.T) {
	ts := NewTestStore()
	tests := []struct {
		kind     string
		expected bool
	}{
		{"environments", true},
		{"builds", true},
		{"packages", true},
		{"serviceunits", true},
		{"deployments", true},
		{"gitrepositories", true},
		{"githubevents", true},
		{"routes", true},
		{"domains", true},
		// Platform dependencies are in KnownKinds but NOT in GVKMap (they're not K8s CRs)
		{"carvel", false},
		{"argoevents", false},
		{"tekton-pipelines", false},
		{"tekton-dashboard", false},
		{"shipwright", false},
		{"crossplane", false},
		{"externalsecrets", false},
		{"buildstrategies", false},
		{"flux", false},
		{"knative", false},
		{"kourier", false},
		{"unknown", false},
		{"supplychains", false},
		{"githubwebhooks", false},
	}

	for _, tt := range tests {
		t.Run(tt.kind, func(t *testing.T) {
			got := ts.isKnown(tt.kind)
			if got != tt.expected {
				t.Errorf("isKnown(%q) = %v, want %v", tt.kind, got, tt.expected)
			}
		})
	}
}

func TestK8sStore_GVR(t *testing.T) {
	ts := NewTestStore()
	tests := []struct {
		kind            string
		expectedGroup   string
		expectedVersion string
		expectedResource string
	}{
		{"environments", "environments.blanketops.dev", "v1alpha1", "environments"},
		{"builds", "environments.blanketops.dev", "v1alpha1", "builds"},
		{"packages", "environments.blanketops.dev", "v1alpha1", "packages"},
		{"serviceunits", "environments.blanketops.dev", "v1alpha1", "serviceunits"},
		{"deployments", "environments.blanketops.dev", "v1alpha1", "deployments"},
		{"gitrepositories", "sources.blanketops.dev", "v1alpha1", "gitrepositories"},
		{"githubevents", "events.blanketops.dev", "v1alpha1", "githubevents"},
		{"routes", "networks.blanketops.dev", "v1alpha1", "routes"},
		{"domains", "networks.blanketops.dev", "v1alpha1", "domains"},
	}

	for _, tt := range tests {
		t.Run(tt.kind, func(t *testing.T) {
			gvr := ts.gvr(tt.kind)
			if gvr.Group != tt.expectedGroup {
				t.Errorf("GVR Group = %q, want %q", gvr.Group, tt.expectedGroup)
			}
			if gvr.Version != tt.expectedVersion {
				t.Errorf("GVR Version = %q, want %q", gvr.Version, tt.expectedVersion)
			}
			if gvr.Resource != tt.expectedResource {
				t.Errorf("GVR Resource = %q, want %q", gvr.Resource, tt.expectedResource)
			}
		})
	}
}

func TestUnstructuredToCRStatus(t *testing.T) {
	ts := NewTestStore()

	u := &unstructured.Unstructured{}
	u.SetName("test-env")
	u.SetNamespace("default")
	u.SetKind("Environment")
	u.SetAPIVersion("environments.blanketops.dev/v1alpha1")
	u.SetGeneration(1)
	u.SetLabels(map[string]string{"app": "test"})
	u.SetAnnotations(map[string]string{"description": "test env"})
	u.SetUID("test-uid-123")

	// Set spec
	spec := map[string]any{"replicas": int64(3), "image": "nginx"}
	if err := unstructured.SetNestedMap(u.Object, spec, "spec"); err != nil {
		t.Fatalf("SetNestedMap spec failed: %v", err)
	}

	// Set status with phase
	if err := unstructured.SetNestedField(u.Object, "Ready", "status", "contract", "phase"); err != nil {
		t.Fatalf("SetNestedField phase failed: %v", err)
	}

	// Set conditions
	conditions := []any{
		map[string]any{
			"type":               "Ready",
			"status":             "True",
			"reason":             "Reconciled",
			"message":            "Resource reconciled",
			"lastTransitionTime": "2026-01-01T00:00:00Z",
		},
	}
	if err := unstructured.SetNestedSlice(u.Object, conditions, "status", "conditions"); err != nil {
		t.Fatalf("SetNestedSlice conditions failed: %v", err)
	}

	// Set events in status
	events := []any{
		map[string]any{
			"type":       "Normal",
			"reason":     "Created",
			"message":    "Resource created",
			"count":      int64(1),
			"firstTime":  "2026-01-01T00:00:00Z",
			"lastTime":   "2026-01-01T00:00:00Z",
		},
	}
	if err := unstructured.SetNestedSlice(u.Object, events, "status", "events"); err != nil {
		t.Fatalf("SetNestedSlice events failed: %v", err)
	}

	cr, err := ts.unstructuredToCRStatus(u, "environments")
	if err != nil {
		t.Fatalf("unstructuredToCRStatus failed: %v", err)
	}

	if cr.Name != "test-env" {
		t.Errorf("Name = %q, want test-env", cr.Name)
	}
	if cr.Namespace != "default" {
		t.Errorf("Namespace = %q, want default", cr.Namespace)
	}
	if cr.Kind != "environments" {
		t.Errorf("Kind = %q, want environments", cr.Kind)
	}
	if cr.Generation != 1 {
		t.Errorf("Generation = %d, want 1", cr.Generation)
	}
	if cr.Phase != "Ready" {
		t.Errorf("Phase = %q, want Ready", cr.Phase)
	}
	if len(cr.Conditions) != 1 {
		t.Errorf("Conditions count = %d, want 1", len(cr.Conditions))
	}
	if cr.Conditions[0].Type != "Ready" || cr.Conditions[0].Status != "True" {
		t.Errorf("Condition = %+v, want Ready/True", cr.Conditions[0])
	}
	if len(cr.Events) != 1 {
		t.Errorf("Events count = %d, want 1", len(cr.Events))
	}
	if cr.Events[0].Type != "Normal" || cr.Events[0].Reason != "Created" {
		t.Errorf("Event = %+v, want Normal/Created", cr.Events[0])
	}
	if cr.Labels["app"] != "test" {
		t.Errorf("Labels = %v, want app=test", cr.Labels)
	}
	if cr.Annotations["description"] != "test env" {
		t.Errorf("Annotations = %v, want description=test env", cr.Annotations)
	}
	if cr.Spec == nil {
		t.Error("Spec should not be nil")
	} else {
		var specMap map[string]any
		if err := json.Unmarshal(cr.Spec, &specMap); err != nil {
			t.Fatalf("Unmarshal spec failed: %v", err)
		}
		if specMap["replicas"] != float64(3) || specMap["image"] != "nginx" {
			t.Errorf("Spec = %v, want replicas=3 image=nginx", specMap)
		}
	}
}

func TestUnstructuredToCRStatus_MissingFields(t *testing.T) {
	ts := NewTestStore()

	u := &unstructured.Unstructured{}
	u.SetName("minimal-env")
	u.SetNamespace("default")
	u.SetKind("Environment")
	u.SetAPIVersion("environments.blanketops.dev/v1alpha1")

	cr, err := ts.unstructuredToCRStatus(u, "environments")
	if err != nil {
		t.Fatalf("unstructuredToCRStatus failed: %v", err)
	}

	if cr.Name != "minimal-env" {
		t.Errorf("Name = %q, want minimal-env", cr.Name)
	}
	if cr.Phase != "Unknown" {
		t.Errorf("Phase = %q, want Unknown (default)", cr.Phase)
	}
	if cr.Conditions == nil {
		t.Error("Conditions should be empty slice, not nil")
	}
	if cr.Events == nil {
		t.Error("Events should be empty slice, not nil")
	}
	// Labels and Annotations are nil when not set (not empty maps)
	if cr.Labels != nil {
		t.Errorf("Labels = %v, want nil", cr.Labels)
	}
	if cr.Annotations != nil {
		t.Errorf("Annotations = %v, want nil", cr.Annotations)
	}
}

func TestUnstructuredToCRStatus_PhaseFallback(t *testing.T) {
	ts := NewTestStore()

	tests := []struct {
		name       string
		setPhase   func(*unstructured.Unstructured) error
		wantPhase  string
	}{
		{"contract.phase", func(u *unstructured.Unstructured) error {
			return unstructured.SetNestedField(u.Object, "Running", "status", "contract", "phase")
		}, "Running"},
		{"status.phase", func(u *unstructured.Unstructured) error {
			return unstructured.SetNestedField(u.Object, "Pending", "status", "phase")
		}, "Pending"},
		{"none", func(u *unstructured.Unstructured) error {
			return nil
		}, "Unknown"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			u := &unstructured.Unstructured{}
			u.SetName("test")
			u.SetNamespace("default")
			u.SetKind("Environment")
			u.SetAPIVersion("environments.blanketops.dev/v1alpha1")

			if tt.setPhase != nil {
				if err := tt.setPhase(u); err != nil {
					t.Fatalf("setPhase failed: %v", err)
				}
			}

			cr, err := ts.unstructuredToCRStatus(u, "environments")
			if err != nil {
				t.Fatalf("unstructuredToCRStatus failed: %v", err)
			}

			if cr.Phase != tt.wantPhase {
				t.Errorf("Phase = %q, want %q", cr.Phase, tt.wantPhase)
			}
		})
	}
}

func TestStoreError(t *testing.T) {
	err := storeErr(404, "not found", "NotFound")
	if err.Status != 404 {
		t.Errorf("Status = %d, want 404", err.Status)
	}
	if err.Message != "not found" {
		t.Errorf("Message = %q, want not found", err.Message)
	}
	if err.Reason != "NotFound" {
		t.Errorf("Reason = %q, want NotFound", err.Reason)
	}
	if err.Error() != "not found" {
		t.Errorf("Error() = %q, want not found", err.Error())
	}
	if err.HTTPStatus() != 404 {
		t.Errorf("HTTPStatus() = %d, want 404", err.HTTPStatus())
	}
	if err.HTTPReason() != "NotFound" {
		t.Errorf("HTTPReason() = %q, want NotFound", err.HTTPReason())
	}
}

func TestBuildDebugInfo(t *testing.T) {
	tests := []struct {
		name     string
		cr       types.CRStatus
		check    func(*testing.T, types.DebugInfo)
	}{
		{
			name: "Ready phase",
			cr: types.CRStatus{
				Name:      "test-env",
				Namespace: "default",
				Kind:      "environments",
				Phase:     "Ready",
				Conditions: []types.Condition{
					{Type: "Ready", Status: "True", Reason: "Reconciled", Message: "OK"},
				},
			},
			check: func(t *testing.T, di types.DebugInfo) {
				if di.QueueDepth != -1 {
					t.Errorf("QueueDepth = %d, want -1 for Ready", di.QueueDepth)
				}
				if di.WorkerSlot != -1 {
					t.Errorf("WorkerSlot = %d, want -1 for Ready", di.WorkerSlot)
				}
				if di.ReconcileAttempts != 1 {
					t.Errorf("ReconcileAttempts = %d, want 1", di.ReconcileAttempts)
				}
				if di.LastError != nil {
					t.Errorf("LastError = %v, want nil for Ready", di.LastError)
				}
			},
		},
		{
			name: "Pending phase",
			cr: types.CRStatus{
				Name:      "test-env",
				Namespace: "default",
				Kind:      "environments",
				Phase:     "Pending",
			},
			check: func(t *testing.T, di types.DebugInfo) {
				if di.QueueDepth != 1 {
					t.Errorf("QueueDepth = %d, want 1 for Pending", di.QueueDepth)
				}
				if di.WorkerSlot != 2 {
					t.Errorf("WorkerSlot = %d, want 2 for Pending", di.WorkerSlot)
				}
				if di.ReconcileAttempts != 1 {
					t.Errorf("ReconcileAttempts = %d, want 1", di.ReconcileAttempts)
				}
			},
		},
		{
			name: "Running phase",
			cr: types.CRStatus{
				Name:      "test-env",
				Namespace: "default",
				Kind:      "environments",
				Phase:     "Running",
			},
			check: func(t *testing.T, di types.DebugInfo) {
				if di.QueueDepth != 1 {
					t.Errorf("QueueDepth = %d, want 1 for Running", di.QueueDepth)
				}
				if di.WorkerSlot != 2 {
					t.Errorf("WorkerSlot = %d, want 2 for Running", di.WorkerSlot)
				}
			},
		},
		{
			name: "Failed phase",
			cr: types.CRStatus{
				Name:      "test-env",
				Namespace: "default",
				Kind:      "environments",
				Phase:     "Failed",
				Conditions: []types.Condition{
					{Type: "Ready", Status: "False", Reason: "Failed", Message: "reconcile failed"},
				},
			},
			check: func(t *testing.T, di types.DebugInfo) {
				if di.ReconcileAttempts != 3 {
					t.Errorf("ReconcileAttempts = %d, want 3 for Failed", di.ReconcileAttempts)
				}
				if di.LastError == nil || *di.LastError != "reconcile failed" {
					t.Errorf("LastError = %v, want 'reconcile failed'", di.LastError)
				}
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			di := BuildDebugInfo(tt.cr)
			if di.Name != tt.cr.Name {
				t.Errorf("Name = %q, want %q", di.Name, tt.cr.Name)
			}
			if di.Namespace != tt.cr.Namespace {
				t.Errorf("Namespace = %q, want %q", di.Namespace, tt.cr.Namespace)
			}
			if di.Kind != tt.cr.Kind {
				t.Errorf("Kind = %q, want %q", di.Kind, tt.cr.Kind)
			}
			if len(di.MediatorChain) == 0 {
				t.Error("MediatorChain should not be empty")
			}
			if di.DispatchRoute == "" {
				t.Error("DispatchRoute should not be empty")
			}
			if di.Predicates == nil {
				t.Error("Predicates should not be nil")
			}
			if di.LastReconcileTime == "" {
				t.Error("LastReconcileTime should not be empty")
			}
			if di.LastReconcileDurationMs < 20 || di.LastReconcileDurationMs > 180 {
				t.Errorf("LastReconcileDurationMs = %d, want 20-180", di.LastReconcileDurationMs)
			}
			tt.check(t, di)
		})
	}
}

func TestCapitalize(t *testing.T) {
	tests := []struct {
		input    string
		expected string
	}{
		{"environment", "Environment"},
		{"build", "Build"},
		{"", ""},
		{"a", "A"},
		{"test-name", "Test-name"},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			got := capitalize(tt.input)
			if got != tt.expected {
				t.Errorf("capitalize(%q) = %q, want %q", tt.input, got, tt.expected)
			}
		})
	}
}

// ── CRUD tests via fake dynamic client ────────────────────────────────────────

// seedObj seeds a minimal unstructured object into the fake store for a given kind.
func seedObj(ts *TestStore, kind, namespace, name string) *unstructured.Unstructured {
	gvk := GVKMap[kind]
	gvr := ts.gvr(kind)
	u := &unstructured.Unstructured{}
	u.SetKind(gvk.Kind)
	u.SetAPIVersion(gvk.GroupVersion().String())
	u.SetName(name)
	u.SetNamespace(namespace)
	u.SetUID(k8stypes.UID(name + "-uid"))
	_, _ = ts.client.Resource(gvr).Namespace(namespace).Create(
		context.Background(), u, metav1.CreateOptions{},
	)
	return u
}

// seedEvent seeds a fake Kubernetes event into the fake store that references obj.
func seedEvent(ts *TestStore, namespace, eventName string, obj *unstructured.Unstructured) {
	e := &unstructured.Unstructured{}
	e.SetKind("Event")
	e.SetAPIVersion("events.k8s.io/v1")
	e.SetName(eventName)
	e.SetNamespace(namespace)
	_ = unstructured.SetNestedField(e.Object, "Normal", "type")
	_ = unstructured.SetNestedField(e.Object, "Reconciled", "reason")
	_ = unstructured.SetNestedField(e.Object, "resource reconciled", "message")
	_ = unstructured.SetNestedField(e.Object, int64(1), "count")
	_ = unstructured.SetNestedField(e.Object, "2026-01-01T00:00:00Z", "firstTimestamp")
	_ = unstructured.SetNestedField(e.Object, "2026-01-01T00:00:00Z", "lastTimestamp")
	// involvedObject matches by name+namespace (UID is empty in fake client created objects)
	_ = unstructured.SetNestedField(e.Object, obj.GetName(), "involvedObject", "name")
	_ = unstructured.SetNestedField(e.Object, obj.GetNamespace(), "involvedObject", "namespace")
	_, _ = ts.client.Resource(EventsGVR).Namespace(namespace).Create(
		context.Background(), e, metav1.CreateOptions{},
	)
}

func TestK8sStore_List(t *testing.T) {
	ts := NewTestStore()

	// Seed two environments in default, one in staging
	seedObj(ts, "environments", "default", "env-a")
	seedObj(ts, "environments", "default", "env-b")
	seedObj(ts, "environments", "staging", "env-c")

	t.Run("all namespaces", func(t *testing.T) {
		items, err := ts.List("environments", "")
		if err != nil {
			t.Fatalf("List error: %v", err)
		}
		if len(items) != 3 {
			t.Errorf("got %d items, want 3", len(items))
		}
	})

	t.Run("filtered namespace", func(t *testing.T) {
		items, err := ts.List("environments", "default")
		if err != nil {
			t.Fatalf("List error: %v", err)
		}
		if len(items) != 2 {
			t.Errorf("got %d items in default, want 2", len(items))
		}
	})

	t.Run("empty namespace returns nothing", func(t *testing.T) {
		items, err := ts.List("environments", "other")
		if err != nil {
			t.Fatalf("List error: %v", err)
		}
		if len(items) != 0 {
			t.Errorf("got %d items in other, want 0", len(items))
		}
	})

	t.Run("unknown kind", func(t *testing.T) {
		_, err := ts.List("unknown", "default")
		if err == nil {
			t.Fatal("expected error for unknown kind, got nil")
		}
		se, ok := err.(*StoreError)
		if !ok || se.Status != 400 {
			t.Errorf("want 400 BadRequest, got %v", err)
		}
	})
}

func TestK8sStore_Get(t *testing.T) {
	ts := NewTestStore()
	seedObj(ts, "builds", "default", "build-1")

	t.Run("found", func(t *testing.T) {
		cr, err := ts.Get("builds", "default", "build-1")
		if err != nil {
			t.Fatalf("Get error: %v", err)
		}
		if cr.Name != "build-1" {
			t.Errorf("Name = %q, want build-1", cr.Name)
		}
		if cr.Kind != "builds" {
			t.Errorf("Kind = %q, want builds", cr.Kind)
		}
	})

	t.Run("not found", func(t *testing.T) {
		_, err := ts.Get("builds", "default", "missing")
		if err == nil {
			t.Fatal("expected error, got nil")
		}
		se, ok := err.(*StoreError)
		if !ok || se.Status != 404 {
			t.Errorf("want 404 NotFound, got %v", err)
		}
	})

	t.Run("unknown kind", func(t *testing.T) {
		_, err := ts.Get("unknown", "default", "foo")
		if err == nil {
			t.Fatal("expected error, got nil")
		}
		se, ok := err.(*StoreError)
		if !ok || se.Status != 404 {
			t.Errorf("want 404 for unknown kind, got %v", err)
		}
	})
}

func TestK8sStore_Create(t *testing.T) {
	ts := NewTestStore()

	t.Run("minimal — no spec", func(t *testing.T) {
		body := types.CreateBody{
			Metadata: types.CreateMetadata{Name: "pkg-1", Namespace: "default"},
		}
		cr, err := ts.Create("packages", "default", body)
		if err != nil {
			t.Fatalf("Create error: %v", err)
		}
		if cr.Name != "pkg-1" {
			t.Errorf("Name = %q, want pkg-1", cr.Name)
		}
		if cr.Kind != "packages" {
			t.Errorf("Kind = %q, want packages", cr.Kind)
		}
	})

	t.Run("with spec — wraps in contract", func(t *testing.T) {
		specJSON := json.RawMessage(`{"image":"nginx:latest","replicas":2}`)
		body := types.CreateBody{
			Metadata: types.CreateMetadata{Name: "pkg-2", Namespace: "default"},
			Spec:     specJSON,
		}
		cr, err := ts.Create("packages", "default", body)
		if err != nil {
			t.Fatalf("Create error: %v", err)
		}
		if cr.Name != "pkg-2" {
			t.Errorf("Name = %q, want pkg-2", cr.Name)
		}
	})

	t.Run("with labels and annotations", func(t *testing.T) {
		body := types.CreateBody{
			Metadata: types.CreateMetadata{
				Name:        "pkg-3",
				Namespace:   "default",
				Labels:      map[string]string{"env": "test"},
				Annotations: map[string]string{"note": "ci"},
			},
		}
		cr, err := ts.Create("packages", "default", body)
		if err != nil {
			t.Fatalf("Create error: %v", err)
		}
		if cr.Labels["env"] != "test" {
			t.Errorf("Labels[env] = %q, want test", cr.Labels["env"])
		}
		if cr.Annotations["note"] != "ci" {
			t.Errorf("Annotations[note] = %q, want ci", cr.Annotations["note"])
		}
	})

	t.Run("namespace falls back to defaultNS", func(t *testing.T) {
		body := types.CreateBody{
			Metadata: types.CreateMetadata{Name: "pkg-4"}, // no namespace
		}
		cr, err := ts.Create("packages", "staging", body)
		if err != nil {
			t.Fatalf("Create error: %v", err)
		}
		if cr.Namespace != "staging" {
			t.Errorf("Namespace = %q, want staging", cr.Namespace)
		}
	})

	t.Run("empty name", func(t *testing.T) {
		body := types.CreateBody{Metadata: types.CreateMetadata{}}
		_, err := ts.Create("packages", "default", body)
		if err == nil {
			t.Fatal("expected error for empty name")
		}
		se, ok := err.(*StoreError)
		if !ok || se.Status != 400 {
			t.Errorf("want 400 BadRequest, got %v", err)
		}
	})

	t.Run("unknown kind", func(t *testing.T) {
		body := types.CreateBody{Metadata: types.CreateMetadata{Name: "x"}}
		_, err := ts.Create("unknown", "default", body)
		if err == nil {
			t.Fatal("expected error for unknown kind")
		}
		se, ok := err.(*StoreError)
		if !ok || se.Status != 400 {
			t.Errorf("want 400 BadRequest, got %v", err)
		}
	})

	t.Run("already exists", func(t *testing.T) {
		body := types.CreateBody{Metadata: types.CreateMetadata{Name: "pkg-1", Namespace: "default"}}
		_, err := ts.Create("packages", "default", body)
		if err == nil {
			t.Fatal("expected conflict error")
		}
		se, ok := err.(*StoreError)
		if !ok || se.Status != 409 {
			t.Errorf("want 409 AlreadyExists, got %v", err)
		}
	})
}

func TestK8sStore_Patch(t *testing.T) {
	t.Run("spec only", func(t *testing.T) {
		ts := NewTestStore()
		seedObj(ts, "deployments", "default", "dep-1")

		specJSON := json.RawMessage(`{"image":"nginx:1.25"}`)
		body := types.PatchBody{Spec: specJSON}
		cr, err := ts.Patch("deployments", "default", "dep-1", body)
		if err != nil {
			t.Fatalf("Patch error: %v", err)
		}
		if cr.Name != "dep-1" {
			t.Errorf("Name = %q, want dep-1", cr.Name)
		}
	})

	t.Run("metadata labels only", func(t *testing.T) {
		ts := NewTestStore()
		seedObj(ts, "deployments", "default", "dep-2")

		body := types.PatchBody{
			Metadata: &types.PatchMetadata{Labels: map[string]string{"tier": "web"}},
		}
		cr, err := ts.Patch("deployments", "default", "dep-2", body)
		if err != nil {
			t.Fatalf("Patch error: %v", err)
		}
		if cr.Labels["tier"] != "web" {
			t.Errorf("Labels[tier] = %q, want web", cr.Labels["tier"])
		}
	})

	t.Run("metadata annotations only", func(t *testing.T) {
		ts := NewTestStore()
		seedObj(ts, "deployments", "default", "dep-3")

		body := types.PatchBody{
			Metadata: &types.PatchMetadata{Annotations: map[string]string{"revision": "42"}},
		}
		cr, err := ts.Patch("deployments", "default", "dep-3", body)
		if err != nil {
			t.Fatalf("Patch error: %v", err)
		}
		if cr.Annotations["revision"] != "42" {
			t.Errorf("Annotations[revision] = %q, want 42", cr.Annotations["revision"])
		}
	})

	t.Run("spec and metadata together", func(t *testing.T) {
		ts := NewTestStore()
		seedObj(ts, "deployments", "default", "dep-4")

		specJSON := json.RawMessage(`{"replicas":3}`)
		body := types.PatchBody{
			Spec:     specJSON,
			Metadata: &types.PatchMetadata{Labels: map[string]string{"scale": "up"}},
		}
		cr, err := ts.Patch("deployments", "default", "dep-4", body)
		if err != nil {
			t.Fatalf("Patch error: %v", err)
		}
		if cr.Labels["scale"] != "up" {
			t.Errorf("Labels[scale] = %q, want up", cr.Labels["scale"])
		}
	})

	t.Run("metadata nil — no panic", func(t *testing.T) {
		ts := NewTestStore()
		seedObj(ts, "deployments", "default", "dep-5")

		specJSON := json.RawMessage(`{"replicas":1}`)
		body := types.PatchBody{Spec: specJSON, Metadata: nil}
		_, err := ts.Patch("deployments", "default", "dep-5", body)
		if err != nil {
			t.Fatalf("Patch with nil Metadata must not panic or error: %v", err)
		}
	})

	t.Run("not found", func(t *testing.T) {
		ts := NewTestStore()
		body := types.PatchBody{Spec: json.RawMessage(`{}`)}
		_, err := ts.Patch("deployments", "default", "missing", body)
		if err == nil {
			t.Fatal("expected error for missing resource")
		}
		se, ok := err.(*StoreError)
		if !ok || se.Status != 404 {
			t.Errorf("want 404 NotFound, got %v", err)
		}
	})

	t.Run("unknown kind", func(t *testing.T) {
		ts := NewTestStore()
		body := types.PatchBody{Spec: json.RawMessage(`{}`)}
		_, err := ts.Patch("unknown", "default", "foo", body)
		if err == nil {
			t.Fatal("expected error for unknown kind")
		}
		se, ok := err.(*StoreError)
		if !ok || se.Status != 404 {
			t.Errorf("want 404 for unknown kind, got %v", err)
		}
	})
}

func TestK8sStore_Delete(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		ts := NewTestStore()
		seedObj(ts, "serviceunits", "default", "su-1")

		resp, err := ts.Delete("serviceunits", "default", "su-1")
		if err != nil {
			t.Fatalf("Delete error: %v", err)
		}
		if !resp.Deleted {
			t.Error("Deleted should be true")
		}
		if resp.Name != "su-1" {
			t.Errorf("Name = %q, want su-1", resp.Name)
		}

		// Resource must be gone
		_, err = ts.Get("serviceunits", "default", "su-1")
		if err == nil {
			t.Error("expected 404 after delete, got nil")
		}
	})

	t.Run("not found", func(t *testing.T) {
		ts := NewTestStore()
		_, err := ts.Delete("serviceunits", "default", "missing")
		if err == nil {
			t.Fatal("expected error for missing resource")
		}
		se, ok := err.(*StoreError)
		if !ok || se.Status != 404 {
			t.Errorf("want 404 NotFound, got %v", err)
		}
	})

	t.Run("unknown kind", func(t *testing.T) {
		ts := NewTestStore()
		_, err := ts.Delete("unknown", "default", "foo")
		if err == nil {
			t.Fatal("expected error for unknown kind")
		}
		se, ok := err.(*StoreError)
		if !ok || se.Status != 404 {
			t.Errorf("want 404 for unknown kind, got %v", err)
		}
	})
}

func TestK8sStore_GetEvents(t *testing.T) {
	t.Run("returns matching events by name+namespace", func(t *testing.T) {
		ts := NewTestStore()
		obj := seedObj(ts, "environments", "default", "env-with-events")
		seedEvent(ts, "default", "evt-1", obj)
		seedEvent(ts, "default", "evt-2", obj)
		// Seed an event for a different resource — must not appear
		other := seedObj(ts, "environments", "default", "other-env")
		seedEvent(ts, "default", "evt-other", other)

		events, err := ts.GetEvents("environments", "default", "env-with-events")
		if err != nil {
			t.Fatalf("GetEvents error: %v", err)
		}
		if len(events) != 2 {
			t.Errorf("got %d events, want 2", len(events))
		}
		for _, e := range events {
			if e.Type != "Normal" {
				t.Errorf("Type = %q, want Normal", e.Type)
			}
			if e.Reason != "Reconciled" {
				t.Errorf("Reason = %q, want Reconciled", e.Reason)
			}
		}
	})

	t.Run("no events", func(t *testing.T) {
		ts := NewTestStore()
		seedObj(ts, "environments", "default", "quiet-env")

		events, err := ts.GetEvents("environments", "default", "quiet-env")
		if err != nil {
			t.Fatalf("GetEvents error: %v", err)
		}
		if len(events) != 0 {
			t.Errorf("got %d events, want 0", len(events))
		}
	})

	t.Run("unknown kind", func(t *testing.T) {
		ts := NewTestStore()
		_, err := ts.GetEvents("unknown", "default", "foo")
		if err == nil {
			t.Fatal("expected error for unknown kind")
		}
		se, ok := err.(*StoreError)
		if !ok || se.Status != 404 {
			t.Errorf("want 404 for unknown kind, got %v", err)
		}
	})

	t.Run("resource not found", func(t *testing.T) {
		ts := NewTestStore()
		_, err := ts.GetEvents("environments", "default", "missing")
		if err == nil {
			t.Fatal("expected error for missing resource")
		}
		se, ok := err.(*StoreError)
		if !ok || se.Status != 404 {
			t.Errorf("want 404 for missing resource, got %v", err)
		}
	})
}