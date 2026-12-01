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

package types

import (
	"encoding/json"
	"testing"
)

func TestPhaseConstants(t *testing.T) {
	tests := []struct {
		name  string
		phase Phase
		want  string
	}{
		{"Ready", PhaseReady, "Ready"},
		{"Running", PhaseRunning, "Running"},
		{"Pending", PhasePending, "Pending"},
		{"Failed", PhaseFailed, "Failed"},
		{"Unknown", PhaseUnknown, "Unknown"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if string(tt.phase) != tt.want {
				t.Errorf("Phase %q = %q, want %q", tt.name, tt.phase, tt.want)
			}
		})
	}
}

func TestCondition_JSON(t *testing.T) {
	c := Condition{
		Type:               "Ready",
		Status:             "True",
		Reason:             "Reconciled",
		Message:            "Resource reconciled successfully",
		LastTransitionTime: "2026-01-01T00:00:00Z",
		ObservedGeneration: func() *int64 { v := int64(5); return &v }(),
	}

	data, err := json.Marshal(c)
	if err != nil {
		t.Fatalf("Marshal failed: %v", err)
	}

	var got Condition
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatalf("Unmarshal failed: %v", err)
	}

	if got.Type != c.Type || got.Status != c.Status || got.Reason != c.Reason || got.Message != c.Message || got.LastTransitionTime != c.LastTransitionTime || *got.ObservedGeneration != *c.ObservedGeneration {
		t.Errorf("Round-trip mismatch: got %+v, want %+v", got, c)
	}
}

func TestCREvent_JSON(t *testing.T) {
	e := CREvent{
		Type:      "Normal",
		Reason:    "Created",
		Message:   "Resource created",
		Count:     1,
		FirstTime: "2026-01-01T00:00:00Z",
		LastTime:  "2026-01-01T00:00:00Z",
	}

	data, err := json.Marshal(e)
	if err != nil {
		t.Fatalf("Marshal failed: %v", err)
	}

	var got CREvent
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatalf("Unmarshal failed: %v", err)
	}

	if got != e {
		t.Errorf("Round-trip mismatch: got %+v, want %+v", got, e)
	}
}

func TestCRStatus_JSON(t *testing.T) {
	cr := CRStatus{
		Name:      "test-env",
		Namespace: "default",
		Kind:      "environments",
		Phase:     "Ready",
		Generation: 1,
		Conditions: []Condition{
			{Type: "Ready", Status: "True", Reason: "Reconciled", Message: "OK", LastTransitionTime: "2026-01-01T00:00:00Z"},
		},
		Events: []CREvent{
			{Type: "Normal", Reason: "Created", Message: "Created", Count: 1, FirstTime: "2026-01-01T00:00:00Z", LastTime: "2026-01-01T00:00:00Z"},
		},
		Labels:      map[string]string{"app": "test"},
		Annotations: map[string]string{"description": "test env"},
		Spec:        json.RawMessage(`{"replicas": 3}`),
	}

	data, err := json.Marshal(cr)
	if err != nil {
		t.Fatalf("Marshal failed: %v", err)
	}

	var got CRStatus
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatalf("Unmarshal failed: %v", err)
	}

	if got.Name != cr.Name || got.Namespace != cr.Namespace || got.Kind != cr.Kind || got.Phase != cr.Phase || got.Generation != cr.Generation || len(got.Conditions) != len(cr.Conditions) || len(got.Events) != len(cr.Events) {
		t.Errorf("Round-trip mismatch: got %+v, want %+v", got, cr)
	}
}

func TestListResponse_JSON(t *testing.T) {
	lr := ListResponse{
		Items: []CRStatus{
			{Name: "env1", Namespace: "default", Kind: "environments", Phase: "Ready"},
			{Name: "env2", Namespace: "default", Kind: "environments", Phase: "Pending"},
		},
		ResourceVersion: "12345",
		Continue:        "continue-token",
		Total:           2,
	}

	data, err := json.Marshal(lr)
	if err != nil {
		t.Fatalf("Marshal failed: %v", err)
	}

	var got ListResponse
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatalf("Unmarshal failed: %v", err)
	}

	if got.Total != lr.Total || got.ResourceVersion != lr.ResourceVersion || got.Continue != lr.Continue || len(got.Items) != len(lr.Items) {
		t.Errorf("Round-trip mismatch: got %+v, want %+v", got, lr)
	}
}

func TestDeleteResponse_JSON(t *testing.T) {
	dr := DeleteResponse{
		Name:      "test-env",
		Namespace: "default",
		Kind:      "environments",
		Deleted:   true,
	}

	data, err := json.Marshal(dr)
	if err != nil {
		t.Fatalf("Marshal failed: %v", err)
	}

	var got DeleteResponse
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatalf("Unmarshal failed: %v", err)
	}

	if got != dr {
		t.Errorf("Round-trip mismatch: got %+v, want %+v", got, dr)
	}
}

func TestAPIError_JSON(t *testing.T) {
	ae := APIError{
		Message: "not found",
		Reason:  "NotFound",
		Code:    404,
	}

	data, err := json.Marshal(ae)
	if err != nil {
		t.Fatalf("Marshal failed: %v", err)
	}

	var got APIError
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatalf("Unmarshal failed: %v", err)
	}

	if got != ae {
		t.Errorf("Round-trip mismatch: got %+v, want %+v", got, ae)
	}
}

func TestCreateBody_JSON(t *testing.T) {
	cb := CreateBody{
		Metadata: CreateMetadata{
			Name:        "new-env",
			Namespace:   "default",
			Labels:      map[string]string{"env": "test"},
			Annotations: map[string]string{"owner": "team-a"},
		},
		Spec: json.RawMessage(`{"replicas": 3, "image": "nginx"}`),
	}

	data, err := json.Marshal(cb)
	if err != nil {
		t.Fatalf("Marshal failed: %v", err)
	}

	var got CreateBody
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatalf("Unmarshal failed: %v", err)
	}

	if got.Metadata.Name != cb.Metadata.Name || got.Metadata.Namespace != cb.Metadata.Namespace {
		t.Errorf("Round-trip mismatch: got %+v, want %+v", got, cb)
	}
	// Compare spec semantically (JSON whitespace may differ)
	var gotSpec, wantSpec map[string]any
	if err := json.Unmarshal(got.Spec, &gotSpec); err != nil {
		t.Fatalf("Unmarshal got spec failed: %v", err)
	}
	if err := json.Unmarshal(cb.Spec, &wantSpec); err != nil {
		t.Fatalf("Unmarshal want spec failed: %v", err)
	}
	if gotSpec["replicas"] != wantSpec["replicas"] || gotSpec["image"] != wantSpec["image"] {
		t.Errorf("Spec mismatch: got %v, want %v", gotSpec, wantSpec)
	}
}

func TestPatchBody_JSON(t *testing.T) {
	pb := PatchBody{
		Metadata: &PatchMetadata{
			Labels:      map[string]string{"env": "prod"},
			Annotations: map[string]string{"updated": "true"},
		},
		Spec: json.RawMessage(`{"replicas": 5}`),
	}

	data, err := json.Marshal(pb)
	if err != nil {
		t.Fatalf("Marshal failed: %v", err)
	}

	var got PatchBody
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatalf("Unmarshal failed: %v", err)
	}

	if got.Metadata == nil || got.Metadata.Labels["env"] != "prod" {
		t.Errorf("Round-trip mismatch: got %+v, want %+v", got, pb)
	}
	// Compare spec semantically (JSON whitespace may differ)
	var gotSpec, wantSpec map[string]any
	if err := json.Unmarshal(got.Spec, &gotSpec); err != nil {
		t.Fatalf("Unmarshal got spec failed: %v", err)
	}
	if err := json.Unmarshal(pb.Spec, &wantSpec); err != nil {
		t.Fatalf("Unmarshal want spec failed: %v", err)
	}
	if gotSpec["replicas"] != wantSpec["replicas"] {
		t.Errorf("Spec mismatch: got %v, want %v", gotSpec, wantSpec)
	}
}

func TestDebugInfo_JSON(t *testing.T) {
	di := DebugInfo{
		Name:                    "test-env",
		Namespace:               "default",
		Kind:                    "environments",
		QueueDepth:              1,
		ReconcileAttempts:       2,
		LastReconcileDurationMs: 150,
		LastReconcileTime:       "2026-01-01T00:00:00Z",
		DispatchRoute:           "environments.blanketops.dev/v1alpha1 → GVKRouter → EnvironmentReconciler",
		MediatorChain:           []string{"EnsurePrerequisites", "ReconcileSpec", "UpdateStatus", "EmitEvent"},
		WorkerSlot:              2,
		LastError:               func() *string { s := "reconcile failed"; return &s }(),
		Predicates:              map[string]bool{"GenerationChanged": true, "LabelMatch": true, "NotDeleting": true},
	}

	data, err := json.Marshal(di)
	if err != nil {
		t.Fatalf("Marshal failed: %v", err)
	}

	var got DebugInfo
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatalf("Unmarshal failed: %v", err)
	}

	if got.Name != di.Name || got.QueueDepth != di.QueueDepth || got.ReconcileAttempts != di.ReconcileAttempts || got.WorkerSlot != di.WorkerSlot {
		t.Errorf("Round-trip mismatch: got %+v, want %+v", got, di)
	}
}