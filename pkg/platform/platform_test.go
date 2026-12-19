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

package platform

import (
	"encoding/json"
	"testing"

	"github.com/blanketops/environments-server/pkg/types"
)

func TestIsPlatformDependency(t *testing.T) {
	tests := []struct {
		name     string
		kind     string
		expected bool
	}{
		{"carvel", "carvel", true},
		{"argoevents", "argoevents", true},
		{"tekton-pipelines", "tekton-pipelines", true},
		{"tekton-dashboard", "tekton-dashboard", true},
		{"shipwright", "shipwright", true},
		{"crossplane", "crossplane", true},
		{"externalsecrets", "externalsecrets", true},
		{"buildstrategies", "buildstrategies", true},
		{"flux", "flux", true},
		{"knative", "knative", true},
		{"kourier", "kourier", true},
		{"environments", "environments", false},
		{"builds", "builds", false},
		{"packages", "packages", false},
		{"serviceunits", "serviceunits", false},
		{"deployments", "deployments", false},
		{"gitrepositories", "gitrepositories", false},
		{"githubevents", "githubevents", false},
		{"routes", "routes", false},
		{"domains", "domains", false},
		{"unknown-kind", "unknown-kind", false},
		{"", "", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := IsPlatformDependency(tt.kind)
			if got != tt.expected {
				t.Errorf("IsPlatformDependency(%q) = %v, want %v", tt.kind, got, tt.expected)
			}
		})
	}
}

func TestFilterPlatformDependencies(t *testing.T) {
	tests := []struct {
		name     string
		kind     string
		expected int // expected number of items
	}{
		{"carvel", "carvel", 1},
		{"argoevents", "argoevents", 1},
		{"tekton-pipelines", "tekton-pipelines", 1},
		{"tekton-dashboard", "tekton-dashboard", 1},
		{"shipwright", "shipwright", 1},
		{"crossplane", "crossplane", 1},
		{"externalsecrets", "externalsecrets", 1},
		{"buildstrategies", "buildstrategies", 1},
		{"flux", "flux", 1},
		{"knative", "knative", 1},
		{"kourier", "kourier", 1},
		{"environments", "environments", 0},
		{"unknown", "unknown", 0},
		{"", "", 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := FilterPlatformDependencies(tt.kind)
			if len(got) != tt.expected {
				t.Errorf("FilterPlatformDependencies(%q) returned %d items, want %d", tt.kind, len(got), tt.expected)
			}
			if tt.expected == 1 {
				if got[0].Kind != tt.kind {
					t.Errorf("Returned kind = %q, want %q", got[0].Kind, tt.kind)
				}
				if got[0].Phase != "Ready" {
					t.Errorf("Returned phase = %q, want Ready", got[0].Phase)
				}
			}
		})
	}
}

func TestPlatformDependencies_Content(t *testing.T) {
	// Verify the platform dependencies list has expected content
	expectedKinds := map[string]struct {
		namespace string
		provider  string
	}{
		"carvel":            {namespace: "kapp-controller", provider: "carvel"},
		"argoevents":        {namespace: "argo-events", provider: "argoevents"},
		"tekton-pipelines":  {namespace: "tekton-pipelines", provider: "tekton"},
		"tekton-dashboard":  {namespace: "tekton-pipelines", provider: "tekton"},
		"shipwright":        {namespace: "shipwright-build", provider: "shipwright"},
		"crossplane":        {namespace: "crossplane-system", provider: "crossplane"},
		"externalsecrets":   {namespace: "external-secrets", provider: "externalsecrets"},
		"buildstrategies":   {namespace: "shipwright-build", provider: "shipwright"},
		"flux":              {namespace: "flux-system", provider: "flux"},
		"knative":           {namespace: "knative-serving", provider: "knative"},
		"kourier":           {namespace: "kourier-system", provider: "kourier"},
	}

	for _, dep := range PlatformDependencies {
		exp, ok := expectedKinds[dep.Kind]
		if !ok {
			t.Errorf("Unexpected platform dependency kind: %s", dep.Kind)
			continue
		}
		if dep.Namespace != exp.namespace {
			t.Errorf("Dependency %s: namespace = %q, want %q", dep.Kind, dep.Namespace, exp.namespace)
		}
		if dep.Labels["provider"] != exp.provider {
			t.Errorf("Dependency %s: provider label = %q, want %q", dep.Kind, dep.Labels["provider"], exp.provider)
		}
		if dep.Annotations["description"] == "" {
			t.Errorf("Dependency %s: missing description annotation", dep.Kind)
		}
		if dep.Phase != "Ready" {
			t.Errorf("Dependency %s: phase = %q, want Ready", dep.Kind, dep.Phase)
		}
	}

	// Ensure all expected kinds are present
	if len(PlatformDependencies) != len(expectedKinds) {
		t.Errorf("PlatformDependencies count = %d, want %d", len(PlatformDependencies), len(expectedKinds))
	}
}

func TestPlatformDependencies_CRStatusFields(t *testing.T) {
	for _, dep := range PlatformDependencies {
		if dep.Name == "" {
			t.Errorf("Dependency %s: missing Name", dep.Kind)
		}
		if dep.Namespace == "" {
			t.Errorf("Dependency %s: missing Namespace", dep.Kind)
		}
		if dep.Kind == "" {
			t.Errorf("Dependency: missing Kind")
		}
		if dep.Labels == nil {
			t.Errorf("Dependency %s: nil Labels", dep.Kind)
		}
		if dep.Annotations == nil {
			t.Errorf("Dependency %s: nil Annotations", dep.Kind)
		}
		if dep.Labels["provider"] == "" {
			t.Errorf("Dependency %s: missing provider label", dep.Kind)
		}
		if dep.Annotations["description"] == "" {
			t.Errorf("Dependency %s: missing description annotation", dep.Kind)
		}
	}
}

func TestPlatformDependencies_JSONRoundTrip(t *testing.T) {
	for _, dep := range PlatformDependencies {
		data, err := json.Marshal(dep)
		if err != nil {
			t.Fatalf("Marshal failed for %s: %v", dep.Kind, err)
		}

		var got types.CRStatus
		if err := json.Unmarshal(data, &got); err != nil {
			t.Fatalf("Unmarshal failed for %s: %v", dep.Kind, err)
		}

		if got.Kind != dep.Kind || got.Name != dep.Name || got.Namespace != dep.Namespace {
			t.Errorf("Round-trip mismatch for %s: got %+v, want %+v", dep.Kind, got, dep)
		}
	}
}