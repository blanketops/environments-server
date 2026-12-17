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
	"net/http"

	"github.com/blanketops/environments-server/pkg/helpers"
	"github.com/blanketops/environments-server/pkg/platform"
	"github.com/blanketops/environments-server/pkg/store"
	"github.com/blanketops/environments-server/pkg/types"
)

func HandleList(s store.StoreInterface) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		kind := r.PathValue("kind")
		ns := r.URL.Query().Get("namespace")

		// Platform dependencies (not K8s CRs) - return static list
		if platform.IsPlatformDependency(kind) {
			items := platform.FilterPlatformDependencies(kind)
			if items != nil {
				helpers.WriteJSON(w, 200, types.ListResponse{Items: items, Total: len(items)})
				return
			}
		}

		items, err := s.List(kind, ns)
		if err != nil {
			helpers.WriteErr(w, 500, err.Error(), "InternalServerError")
			return
		}
		helpers.WriteJSON(w, 200, types.ListResponse{Items: items, Total: len(items)})
	}
}
