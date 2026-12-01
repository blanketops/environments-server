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
	"encoding/json"
	"testing"

	"github.com/blanketops/environments-server/pkg/types"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/dynamic/fake"
)

// TestStore provides a fake dynamic client for testing
type TestStore struct {
	*K8sStore
	client *fake.FakeDynamicClient
}

// scheme provides the necessary scheme for the fake client
// We need to register our CRD types
var scheme = func() *runtime.Scheme {
	s := runtime.NewScheme()
	// Add the known kinds to the scheme
	for _, gvk := range GVKMap {
		s.AddKnownTypes(gvk.GroupVersion(), &unstructured.Unstructured{})
	}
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
		{"gitrepositories", "sources.blanketops.dev", "v1alpha1", "gitrepositorys"},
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