// SPDX-FileCopyrightText: © 2026 OpenCHAMI a Series of LF Projects, LLC
//
// SPDX-License-Identifier: MIT

package smd

// smd_test.go unit-tests representative SMDClient wrapper methods against an
// httptest.Server: single-resource GETs, list GETs with query strings, the
// iterative multi-item POST/PUT/DELETE helpers (which return one result per
// item), the bulk "*All" deletes, and path construction for sub-resources.
// Error-arm behavior is covered in smd_errors_test.go.

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/openchami/schemas/schemas/csm"
)

func newTestSMD(t *testing.T, h http.HandlerFunc) (*SMDClient, *httptest.Server) {
	t.Helper()
	srv := httptest.NewServer(h)
	sc, err := NewClient(srv.URL)
	if err != nil {
		srv.Close()
		t.Fatalf("NewClient: %v", err)
	}
	return sc, srv
}

// TestGetComponents_All verifies GET /State/Components.
func TestGetComponents_All(t *testing.T) {
	var gotMethod, gotPath string
	sc, srv := newTestSMD(t, func(w http.ResponseWriter, r *http.Request) {
		gotMethod, gotPath = r.Method, r.URL.Path
		w.Write([]byte(`{"Components":[]}`))
	})
	defer srv.Close()

	if _, err := sc.GetComponentsAll(context.Background()); err != nil {
		t.Fatalf("GetComponentsAll: %v", err)
	}
	if gotMethod != http.MethodGet || gotPath != "/State/Components" {
		t.Errorf("request = %s %s, want GET /State/Components", gotMethod, gotPath)
	}
}

// TestGetComponents_Xname verifies GET /State/Components/{xname} with the auth
// header set.
func TestGetComponents_Xname(t *testing.T) {
	var gotMethod, gotPath, gotAuth string
	sc, srv := newTestSMD(t, func(w http.ResponseWriter, r *http.Request) {
		gotMethod, gotPath, gotAuth = r.Method, r.URL.Path, r.Header.Get("Authorization")
		w.Write([]byte(`{}`))
	})
	defer srv.Close()

	if _, err := sc.GetComponentsXname(context.Background(), "x0c0s0b0n0", "tok"); err != nil {
		t.Fatalf("GetComponentsXname: %v", err)
	}
	if gotMethod != http.MethodGet || gotPath != "/State/Components/x0c0s0b0n0" {
		t.Errorf("request = %s %s, want GET /State/Components/x0c0s0b0n0", gotMethod, gotPath)
	}
	if gotAuth != "Bearer tok" {
		t.Errorf("auth = %q, want Bearer tok", gotAuth)
	}
}

// TestListGetters_WithQuery verifies that the SMD list getters request their
// collection path and forward the query string unchanged.
func TestListGetters_WithQuery(t *testing.T) {
	cases := []struct {
		name      string
		call      func(sc *SMDClient) error
		wantPath  string
		wantQuery string
	}{
		{"groups", func(sc *SMDClient) error { _, e := sc.GetGroups(context.Background(), "tag=foo", "tok"); return e }, "/groups", "tag=foo"},
		{"rfe", func(sc *SMDClient) error {
			_, e := sc.GetRedfishEndpoints(context.Background(), "id=x0", "tok")
			return e
		}, "/Inventory/RedfishEndpoints", "id=x0"},
		{"iface", func(sc *SMDClient) error {
			_, e := sc.GetEthernetInterfaces(context.Background(), "MACAddress=de")
			return e
		}, "/Inventory/EthernetInterfaces", "MACAddress=de"},
		{"compep", func(sc *SMDClient) error { _, e := sc.GetComponentEndpointsAll(context.Background(), "tok"); return e }, "/Inventory/ComponentEndpoints", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var gotPath, gotQuery string
			sc, srv := newTestSMD(t, func(w http.ResponseWriter, r *http.Request) {
				gotPath, gotQuery = r.URL.Path, r.URL.RawQuery
				w.Write([]byte(`{}`))
			})
			defer srv.Close()

			if err := tc.call(sc); err != nil {
				t.Fatalf("%s: %v", tc.name, err)
			}
			if gotPath != tc.wantPath {
				t.Errorf("path = %q, want %q", gotPath, tc.wantPath)
			}
			if gotQuery != tc.wantQuery {
				t.Errorf("query = %q, want %q", gotQuery, tc.wantQuery)
			}
		})
	}
}

// TestGetGroupMembers_Success verifies that GetGroupMembers requests the
// group's /groups/<label>/members path.
func TestGetGroupMembers_Success(t *testing.T) {
	var gotPath string
	sc, srv := newTestSMD(t, func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		w.Write([]byte(`[]`))
	})
	defer srv.Close()

	if _, err := sc.GetGroupMembers(context.Background(), "compute", "tok"); err != nil {
		t.Fatalf("GetGroupMembers: %v", err)
	}
	if gotPath != "/groups/compute/members" {
		t.Errorf("path = %q, want /groups/compute/members", gotPath)
	}
}

// TestPostComponents_Success verifies the POST /State/Components request path/method.
func TestPostComponents_Success(t *testing.T) {
	var gotMethod, gotPath string
	sc, srv := newTestSMD(t, func(w http.ResponseWriter, r *http.Request) {
		gotMethod, gotPath = r.Method, r.URL.Path
		w.WriteHeader(http.StatusCreated)
	})
	defer srv.Close()

	comps := ComponentSlice{Components: []Component{{ID: "x0c0s0b0n0"}}}
	if _, err := sc.PostComponents(context.Background(), comps, "tok"); err != nil {
		t.Fatalf("PostComponents: %v", err)
	}
	if gotMethod != http.MethodPost || gotPath != "/State/Components" {
		t.Errorf("request = %s %s, want POST /State/Components", gotMethod, gotPath)
	}
}

// TestDeleteComponents_Iterative verifies the iterative DeleteComponents helper
// issues one DELETE per xname and returns a nil per-item error on success.
func TestDeleteComponents_Iterative(t *testing.T) {
	var deletedPaths []string
	sc, srv := newTestSMD(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodDelete {
			deletedPaths = append(deletedPaths, r.URL.Path)
		}
		w.WriteHeader(http.StatusOK)
	})
	defer srv.Close()

	results := sc.DeleteComponents(context.Background(), "tok", "x0c0s0b0n0", "x0c0s0b0n1")
	if len(results) != 2 {
		t.Fatalf("results length = %d, want 2", len(results))
	}
	for i, result := range results {
		if result.Err != nil {
			t.Errorf("result[%d].Err = %v, want nil", i, result.Err)
		}
	}
	want := []string{"/State/Components/x0c0s0b0n0", "/State/Components/x0c0s0b0n1"}
	if len(deletedPaths) != 2 || deletedPaths[0] != want[0] || deletedPaths[1] != want[1] {
		t.Errorf("deleted paths = %v, want %v", deletedPaths, want)
	}
}

// TestGetStatus_Routes verifies GetStatus requests SMD's /service/ready or
// /service/values endpoint depending on the requested component.
func TestGetStatus_Routes(t *testing.T) {
	cases := []struct {
		name      string
		component string
		wantPath  string
	}{
		{"ready", "", "/service/ready"},
		{"all", "all", "/service/values"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var gotPath string
			sc, srv := newTestSMD(t, func(w http.ResponseWriter, r *http.Request) {
				gotPath = r.URL.Path
				w.Write([]byte(`{}`))
			})
			defer srv.Close()
			if _, err := sc.GetStatus(context.Background(), tc.component); err != nil {
				t.Fatalf("GetStatus(%q): %v", tc.component, err)
			}
			if gotPath != tc.wantPath {
				t.Errorf("path = %q, want %q", gotPath, tc.wantPath)
			}
		})
	}
}

// TestGetEthernetInterfaceByID verifies the by-ID getter routes to
// /Inventory/EthernetInterfaces/<id> (and appends /IPAddresses when requested).
func TestGetEthernetInterfaceByID(t *testing.T) {
	t.Run("plain", func(t *testing.T) {
		var gotPath string
		sc, srv := newTestSMD(t, func(w http.ResponseWriter, r *http.Request) {
			gotPath = r.URL.Path
			w.Write([]byte(`{}`))
		})
		defer srv.Close()
		if _, err := sc.GetEthernetInterfaceByID(context.Background(), "deadbeef", "tok", false); err != nil {
			t.Fatalf("GetEthernetInterfaceByID: %v", err)
		}
		if gotPath != "/Inventory/EthernetInterfaces/deadbeef" {
			t.Errorf("path = %q, want /Inventory/EthernetInterfaces/deadbeef", gotPath)
		}
	})
	t.Run("with-ips", func(t *testing.T) {
		var gotPath string
		sc, srv := newTestSMD(t, func(w http.ResponseWriter, r *http.Request) {
			gotPath = r.URL.Path
			w.Write([]byte(`{}`))
		})
		defer srv.Close()
		if _, err := sc.GetEthernetInterfaceByID(context.Background(), "deadbeef", "tok", true); err != nil {
			t.Fatalf("GetEthernetInterfaceByID: %v", err)
		}
		if gotPath != "/Inventory/EthernetInterfaces/deadbeef/IPAddresses" {
			t.Errorf("path = %q, want .../IPAddresses", gotPath)
		}
	})
}

// TestGetGroupMembership verifies GetGroupMembership routes to /memberships.
func TestGetGroupMembership(t *testing.T) {
	var gotPath string
	sc, srv := newTestSMD(t, func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		w.Write([]byte(`{}`))
	})
	defer srv.Close()
	if _, err := sc.GetGroupMembership(context.Background(), "id=x0", "tok"); err != nil {
		t.Fatalf("GetGroupMembership: %v", err)
	}
	if gotPath != "/memberships" {
		t.Errorf("path = %q, want /memberships", gotPath)
	}
}

// TestPutComponents_Success verifies PutComponents issues PUT /State/Components.
func TestPutComponents_Success(t *testing.T) {
	var gotMethod, gotPath string
	sc, srv := newTestSMD(t, func(w http.ResponseWriter, r *http.Request) {
		gotMethod, gotPath = r.Method, r.URL.Path
		w.WriteHeader(http.StatusOK)
	})
	defer srv.Close()
	results := sc.PutComponents(context.Background(), ComponentSlice{Components: []Component{{ID: "x0c0s0b0n0"}}}, "tok")
	if len(results) != 1 || results[0].Err != nil {
		t.Errorf("results = %v, want a single success", results)
	}
	if gotMethod != http.MethodPut || !strings.HasPrefix(gotPath, "/State/Components") {
		t.Errorf("request = %s %s, want PUT under /State/Components", gotMethod, gotPath)
	}
}

// TestPostEthernetInterfaces verifies the iterative POST helper issues POST
// /Inventory/EthernetInterfaces and returns a nil per-item error on success.
func TestPostEthernetInterfaces(t *testing.T) {
	var gotMethod, gotPath string
	sc, srv := newTestSMD(t, func(w http.ResponseWriter, r *http.Request) {
		gotMethod, gotPath = r.Method, r.URL.Path
		w.WriteHeader(http.StatusCreated)
	})
	defer srv.Close()
	eis := []EthernetInterface{{ComponentID: "x0c0s0b0n0", MACAddress: "de:ad:be:ef:00:00"}}
	results := sc.PostEthernetInterfaces(context.Background(), eis, "tok")
	if len(results) != 1 || results[0].Err != nil {
		t.Errorf("results = %v, want a single success", results)
	}
	if gotMethod != http.MethodPost || gotPath != "/Inventory/EthernetInterfaces" {
		t.Errorf("request = %s %s, want POST /Inventory/EthernetInterfaces", gotMethod, gotPath)
	}
}

// TestPostGroupMembers_Success verifies the iterative POST helper targets
// /groups/<group>/members.
func TestPostGroupMembers_Success(t *testing.T) {
	var gotMethod, gotPath string
	sc, srv := newTestSMD(t, func(w http.ResponseWriter, r *http.Request) {
		gotMethod, gotPath = r.Method, r.URL.Path
		w.WriteHeader(http.StatusCreated)
	})
	defer srv.Close()
	results, err := sc.PostGroupMembers(context.Background(), "tok", "compute", "x0c0s0b0n0")
	if err != nil {
		t.Fatalf("PostGroupMembers: %v", err)
	}
	if len(results) != 1 || results[0].Err != nil {
		t.Errorf("results = %v, want a single success", results)
	}
	if gotMethod != http.MethodPost || gotPath != "/groups/compute/members" {
		t.Errorf("request = %s %s, want POST /groups/compute/members", gotMethod, gotPath)
	}
}

// TestPutGroupMembers_Success verifies PutGroupMembers issues PUT
// /groups/<group>/members.
func TestPutGroupMembers_Success(t *testing.T) {
	var gotMethod, gotPath string
	sc, srv := newTestSMD(t, func(w http.ResponseWriter, r *http.Request) {
		gotMethod, gotPath = r.Method, r.URL.Path
		w.WriteHeader(http.StatusOK)
	})
	defer srv.Close()
	if _, err := sc.PutGroupMembers(context.Background(), "tok", "compute", "x0c0s0b0n0"); err != nil {
		t.Fatalf("PutGroupMembers: %v", err)
	}
	if gotMethod != http.MethodPut || gotPath != "/groups/compute/members" {
		t.Errorf("request = %s %s, want PUT /groups/compute/members", gotMethod, gotPath)
	}
}

// TestPatchGroupFields_Body verifies PatchGroupFields sends only the fields
// that are set: a nil field is left out, so SMD leaves it unchanged, and an
// empty one is sent, so SMD clears it.
func TestPatchGroupFields_Body(t *testing.T) {
	empty, desc := "", "new"
	cases := []struct {
		name     string
		patch    GroupPatch
		wantBody string
	}{
		{"description only", GroupPatch{Label: "compute", Description: &desc}, `{"description":"new"}`},
		{"tags only", GroupPatch{Label: "compute", Tags: &[]string{"t1"}}, `{"tags":["t1"]}`},
		{"cleared", GroupPatch{Label: "compute", Description: &empty, Tags: &[]string{}}, `{"description":"","tags":[]}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var gotBody []byte
			sc, srv := newTestSMD(t, func(w http.ResponseWriter, r *http.Request) {
				var err error
				if gotBody, err = io.ReadAll(r.Body); err != nil {
					t.Errorf("read request body: %v", err)
				}
				w.WriteHeader(http.StatusOK)
			})
			defer srv.Close()
			if err := sc.PatchGroupFields(context.Background(), []GroupPatch{tc.patch}, "tok")[0].Err; err != nil {
				t.Fatalf("PatchGroupFields: %v", err)
			}
			if string(gotBody) != tc.wantBody {
				t.Errorf("body = %s, want %s", gotBody, tc.wantBody)
			}
		})
	}
}

// TestPatchGroups_Body_ExcludesMembers verifies PatchGroups sends description
// and tags in the PATCH body but excludes members, and calls PostGroupMembers
// for missing members after querying existing members.
func TestPatchGroups_Body_ExcludesMembers(t *testing.T) {
	var (
		patchMethod, patchPath string
		patchBody              []byte
		postMethod, postPath   string
		postBody               []byte
	)
	sc, srv := newTestSMD(t, func(w http.ResponseWriter, r *http.Request) {
		var err error
		switch r.Method {
		case http.MethodPatch:
			patchMethod, patchPath = r.Method, r.URL.Path
			patchBody, err = io.ReadAll(r.Body)
			w.WriteHeader(http.StatusOK)
		case http.MethodGet:
			// Return empty members list for GET /groups/<label>/members
			w.Write([]byte(`{"ids":[]}`))
		case http.MethodPost:
			postMethod, postPath = r.Method, r.URL.Path
			postBody, err = io.ReadAll(r.Body)
			w.WriteHeader(http.StatusCreated)
		}
		if err != nil {
			t.Errorf("read request body: %v", err)
		}
	})
	defer srv.Close()

	group := Group{
		Label:       "compute",
		Description: "Compute nodes",
		Tags:        []string{"prod", "x86"},
	}
	group.Members.IDs = []string{"x0c0s0b0n0", "x0c0s0b0n1"}

	results := sc.PatchGroups(context.Background(), []Group{group}, "tok")
	if len(results) != 1 || results[0].Err != nil {
		t.Fatalf("PatchGroups = %v, want success", results)
	}

	// Verify PATCH request
	if patchMethod != http.MethodPatch || patchPath != "/groups/compute" {
		t.Errorf("PATCH = %s %s, want PATCH /groups/compute", patchMethod, patchPath)
	}
	// PATCH body should not contain members
	var patchJSON map[string]any
	if err := json.Unmarshal(patchBody, &patchJSON); err != nil {
		t.Fatalf("unmarshal PATCH body: %v", err)
	}
	if desc, ok := patchJSON["description"].(string); !ok || desc != "Compute nodes" {
		t.Errorf("PATCH body description = %v, want \"Compute nodes\"", patchJSON["description"])
	}
	if tags, ok := patchJSON["tags"].([]any); !ok || len(tags) != 2 {
		t.Errorf("PATCH body tags = %v, want 2 tags", patchJSON["tags"])
	}
	if _, hasMembers := patchJSON["members"]; hasMembers {
		t.Errorf("PATCH body should not contain \"members\" field, got %v", patchJSON["members"])
	}

	// Verify POST request to /members endpoint for missing members
	if postMethod != http.MethodPost || postPath != "/groups/compute/members" {
		t.Errorf("POST = %s %s, want POST /groups/compute/members", postMethod, postPath)
	}
	var postJSON map[string]any
	if err := json.Unmarshal(postBody, &postJSON); err != nil {
		t.Fatalf("unmarshal POST body: %v", err)
	}
	if id, ok := postJSON["id"].(string); !ok || (id != "x0c0s0b0n0" && id != "x0c0s0b0n1") {
		t.Errorf("POST body id = %v, want one of the missing member ids", postJSON["id"])
	}
}

// TestPatchGroups_NoMembersSkipsPOST verifies PatchGroups skips the POST to
// /members when the group has no configured members.
func TestPatchGroups_NoMembersSkipsPOST(t *testing.T) {
	var patchCount, postCount int
	sc, srv := newTestSMD(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodPatch:
			patchCount++
			w.WriteHeader(http.StatusOK)
		case http.MethodGet:
			// Return empty members list for GET /groups/<label>/members
			w.Write([]byte(`{"ids":[]}`))
		case http.MethodPost:
			postCount++
			w.WriteHeader(http.StatusCreated)
		}
	})
	defer srv.Close()

	group := Group{
		Label:       "compute",
		Description: "Compute nodes",
		Tags:        []string{"prod"},
	}
	// No members set

	results := sc.PatchGroups(context.Background(), []Group{group}, "tok")
	if len(results) != 1 || results[0].Err != nil {
		t.Fatalf("PatchGroups = %v, want success", results)
	}
	if patchCount != 1 {
		t.Errorf("PATCH count = %d, want 1", patchCount)
	}
	if postCount != 0 {
		t.Errorf("POST count = %d, want 0 (no missing members to POST)", postCount)
	}
}

// TestBulkDeletes verifies the "*All" delete helpers issue DELETE to their
// respective collection endpoints.
func TestBulkDeletes(t *testing.T) {
	cases := []struct {
		name     string
		call     func(sc *SMDClient) error
		wantPath string
	}{
		{"components", func(sc *SMDClient) error { _, e := sc.DeleteComponentsAll(context.Background(), "tok"); return e }, "/State/Components"},
		{"rfe", func(sc *SMDClient) error { _, e := sc.DeleteRedfishEndpointsAll(context.Background(), "tok"); return e }, "/Inventory/RedfishEndpoints"},
		{"iface", func(sc *SMDClient) error {
			_, e := sc.DeleteEthernetInterfacesAll(context.Background(), "tok")
			return e
		}, "/Inventory/EthernetInterfaces"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var gotMethod, gotPath string
			sc, srv := newTestSMD(t, func(w http.ResponseWriter, r *http.Request) {
				gotMethod, gotPath = r.Method, r.URL.Path
				w.WriteHeader(http.StatusOK)
			})
			defer srv.Close()
			if err := tc.call(sc); err != nil {
				t.Fatalf("%s: %v", tc.name, err)
			}
			if gotMethod != http.MethodDelete || !strings.HasPrefix(gotPath, tc.wantPath) {
				t.Errorf("request = %s %s, want DELETE %s", gotMethod, gotPath, tc.wantPath)
			}
		})
	}
}

// TestDeleteGroupMembers_Iterative verifies the iterative group-member delete
// issues one DELETE per member under /groups/<group>/members.
func TestDeleteGroupMembers_Iterative(t *testing.T) {
	var paths []string
	sc, srv := newTestSMD(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodDelete {
			paths = append(paths, r.URL.Path)
		}
		w.WriteHeader(http.StatusOK)
	})
	defer srv.Close()
	results, err := sc.DeleteGroupMembers(context.Background(), "tok", "compute", "x0c0s0b0n0", "x0c0s0b0n1")
	if err != nil {
		t.Fatalf("DeleteGroupMembers: %v", err)
	}
	if len(results) != 2 {
		t.Fatalf("results length = %d, want 2", len(results))
	}
	for _, p := range paths {
		if !strings.HasPrefix(p, "/groups/compute/members") {
			t.Errorf("delete path = %q, want under /groups/compute/members", p)
		}
	}
}

// TestSMDClient_SingleResourceAndBulkDeletePaths verifies routing for
// single-resource and bulk-delete SMDClient methods.
func TestSMDClient_SingleResourceAndBulkDeletePaths(t *testing.T) {
	tests := []struct {
		name       string
		call       func(*SMDClient) error
		wantMethod string
		wantPath   string
	}{
		{"component by NID", func(c *SMDClient) error { _, err := c.GetComponentsNid(context.Background(), 42, "tok"); return err }, http.MethodGet, "/State/Components/ByNID/42"},
		{"component endpoint", func(c *SMDClient) error { return c.GetComponentEndpoints(context.Background(), "tok", "x0")[0].Err }, http.MethodGet, "/Inventory/ComponentEndpoints/x0"},
		{"put redfish endpoint", func(c *SMDClient) error {
			return c.PutRedfishEndpoints(context.Background(), RedfishEndpointSlice{RedfishEndpoints: []csm.RedfishEndpoint{{ID: "x0"}}}, "tok")[0].Err
		}, http.MethodPut, "/Inventory/RedfishEndpoints/x0"},
		{"put redfish endpoint v2", func(c *SMDClient) error {
			return c.PutRedfishEndpointsV2(context.Background(), RedfishEndpointSliceV2{RedfishEndpoints: []RedfishEndpointV2{{RedfishEndpoint: csm.RedfishEndpoint{ID: "x0"}}}}, "tok")[0].Err
		}, http.MethodPut, "/Inventory/RedfishEndpoints/x0"},
		{"patch interface", func(c *SMDClient) error {
			return c.PatchEthernetInterfaces(context.Background(), []EthernetInterface{{ID: "eth0"}}, "tok")[0].Err
		}, http.MethodPatch, "/Inventory/EthernetInterfaces/eth0"},
		{"patch group", func(c *SMDClient) error {
			return c.PatchGroups(context.Background(), []Group{{Label: "compute"}}, "tok")[0].Err
		}, "PATCH-or-GET", "/groups/compute"},
		{"patch group fields", func(c *SMDClient) error {
			return c.PatchGroupFields(context.Background(), []GroupPatch{{Label: "compute"}}, "tok")[0].Err
		}, http.MethodPatch, "/groups/compute"},
		{"delete all component endpoints", func(c *SMDClient) error {
			_, err := c.DeleteComponentEndpointsAll(context.Background(), "tok")
			return err
		}, http.MethodDelete, "/Inventory/ComponentEndpoints"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var gotMethod, gotPath, gotAuth string
			c, srv := newTestSMD(t, func(w http.ResponseWriter, r *http.Request) {
				// PatchGroups does GET /groups/<label>/members first - skip capturing for GET
				if tc.name == "patch group" && r.Method == http.MethodGet && r.URL.Path == "/groups/compute/members" {
					w.Header().Set("Content-Type", "application/json")
					w.Write([]byte(`{"ids":[]}`))
					return
				}
				gotMethod, gotPath, gotAuth = r.Method, r.URL.Path, r.Header.Get("Authorization")
				w.WriteHeader(http.StatusOK)
			})
			defer srv.Close()
			if err := tc.call(c); err != nil {
				t.Fatalf("call: %v", err)
			}
			// PatchGroups does GET + PATCH, check PATCH request
			if tc.name == "patch group" {
				if gotMethod != http.MethodPatch || gotPath != tc.wantPath {
					t.Errorf("PATCH request = %s %s, want %s %s", gotMethod, gotPath, http.MethodPatch, tc.wantPath)
				}
			} else if gotMethod != tc.wantMethod || gotPath != tc.wantPath {
				t.Errorf("request = %s %s, want %s %s", gotMethod, gotPath, tc.wantMethod, tc.wantPath)
			}
			if gotAuth != "Bearer tok" {
				t.Errorf("Authorization = %q", gotAuth)
			}
		})
	}
}
