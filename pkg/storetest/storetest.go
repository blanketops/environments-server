// Package storetest provides a fake K8sStore backed by a fake dynamic client
// for use in handler and store tests. Import this package only from _test.go files.
package storetest

import (
	"context"

	"github.com/blanketops/environments-server/pkg/store"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	k8stypes "k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/dynamic/fake"
)

// Scheme registers all BlanketOps GVKs (singular + list) and events.k8s.io/v1
// so the fake dynamic client can handle List calls.
var Scheme = func() *runtime.Scheme {
	s := runtime.NewScheme()
	for _, gvk := range store.GVKMap {
		s.AddKnownTypes(gvk.GroupVersion(), &unstructured.Unstructured{})
		s.AddKnownTypeWithName(
			schema.GroupVersionKind{Group: gvk.Group, Version: gvk.Version, Kind: gvk.Kind + "List"},
			&unstructured.UnstructuredList{},
		)
	}
	eventsGV := schema.GroupVersion{Group: "events.k8s.io", Version: "v1"}
	s.AddKnownTypes(eventsGV, &unstructured.Unstructured{})
	s.AddKnownTypeWithName(
		schema.GroupVersionKind{Group: "events.k8s.io", Version: "v1", Kind: "EventList"},
		&unstructured.UnstructuredList{},
	)
	return s
}()

// Store wraps K8sStore with the underlying fake client for direct seeding.
type Store struct {
	*store.K8sStore
	Client *fake.FakeDynamicClient
}

// New returns a Store backed by a fresh fake dynamic client.
func New() *Store {
	c := fake.NewSimpleDynamicClient(Scheme)
	return &Store{
		K8sStore: store.NewWithClient(c),
		Client:   c,
	}
}

// SeedObj seeds a minimal unstructured object for the given kind.
func (s *Store) SeedObj(kind, namespace, name string) *unstructured.Unstructured {
	gvk := store.GVKMap[kind]
	gvr := store.GVR(kind)
	u := &unstructured.Unstructured{}
	u.SetKind(gvk.Kind)
	u.SetAPIVersion(gvk.GroupVersion().String())
	u.SetName(name)
	u.SetNamespace(namespace)
	u.SetUID(k8stypes.UID(name + "-uid"))
	_, _ = s.Client.Resource(gvr).Namespace(namespace).Create(
		context.Background(), u, metav1.CreateOptions{},
	)
	return u
}

// SeedObjWithStatus seeds an object with the given phase and condition message.
// Use this when tests need to observe phase-specific debug info.
func (s *Store) SeedObjWithStatus(kind, namespace, name, phase, condMessage string) *unstructured.Unstructured {
	u := s.SeedObj(kind, namespace, name)
	gvr := store.GVR(kind)
	// Re-fetch to get the stored copy, then update with status.
	stored, _ := s.Client.Resource(gvr).Namespace(namespace).Get(
		context.Background(), name, metav1.GetOptions{},
	)
	if stored == nil {
		return u
	}
	_ = unstructured.SetNestedField(stored.Object, phase, "status", "contract", "phase")
	if condMessage != "" {
		conds := []interface{}{
			map[string]interface{}{
				"type":               "Ready",
				"status":             "False",
				"reason":             phase,
				"message":            condMessage,
				"lastTransitionTime": "2026-01-01T00:00:00Z",
			},
		}
		_ = unstructured.SetNestedSlice(stored.Object, conds, "status", "conditions")
	}
	updated, _ := s.Client.Resource(gvr).Namespace(namespace).Update(
		context.Background(), stored, metav1.UpdateOptions{},
	)
	if updated != nil {
		return updated
	}
	return stored
}

// SeedEvent seeds a fake Kubernetes event referencing obj.
func (s *Store) SeedEvent(namespace, eventName string, obj *unstructured.Unstructured) {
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
	_ = unstructured.SetNestedField(e.Object, obj.GetName(), "involvedObject", "name")
	_ = unstructured.SetNestedField(e.Object, obj.GetNamespace(), "involvedObject", "namespace")
	_, _ = s.Client.Resource(store.EventsGVR).Namespace(namespace).Create(
		context.Background(), e, metav1.CreateOptions{},
	)
}
