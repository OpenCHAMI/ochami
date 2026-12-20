// SPDX-FileCopyrightText: © 2026 OpenCHAMI a Series of LF Projects, LLC
//
// SPDX-License-Identifier: MIT

package cmd

// discover_test.go exercises "ochami discover static", which reads a
// discovery payload and populates SMD, against an httptest.Server standing in
// for SMD: the default path, the --overwrite 409-then-fallback loops (redfish
// PUT, group PATCH), the discovery-version v1 ethernet-interface POST path,
// the v2 PATCH-first (POST-on-404 fallback) ethernet-interface path, stdin
// input, the deprecated discovery format, and that flag state stays local to
// each command instance. Error-arm cases live in discover_errors_test.go.

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	discover_static "github.com/openchami/ochami/cmd/discover/static"
	"github.com/openchami/ochami/internal/cli"
)

// discoveryPayload is a minimal valid static-discovery payload with one BMC and
// one node (member of one group and with one ethernet interface).
const discoveryPayload = `{
  "bmcs": [
    {"xname": "x1000c1s7b0", "mac": "de:ca:fc:0f:ee:ee", "ip": "172.16.0.101"}
  ],
  "nodes": [
    {
      "name": "node01",
      "nid": 1,
      "xname": "x1000c1s7b0n0",
      "bmc": "x1000c1s7b0",
      "groups": ["compute"],
      "interfaces": [
        {"mac_addr": "de:ad:be:ee:ee:f1", "ip_addrs": [{"name": "internal", "ip_addr": "172.16.0.1"}]}
      ]
    }
  ]
}`

const discoveryDualStackPayload = `{
  "bmcs": [
    {"xname": "x1000c1s7b0", "mac": "de:ca:fc:0f:ee:ee", "ip": "172.16.0.101"}
  ],
  "nodes": [
    {
      "name": "node01",
      "nid": 1,
      "xname": "x1000c1s7b0n0",
      "bmc": "x1000c1s7b0",
      "groups": ["compute"],
      "interfaces": [
        {"mac_addr": "de:ad:be:ee:ee:f1", "ip_addrs": [
          {"name": "management", "ip_addr": "172.16.0.1"},
          {"name": "admin_ipv6", "ip_addr": "fd00::1"}
        ]}
      ]
    }
  ]
}`

type v2InterfaceRecorder struct {
	mu           sync.Mutex
	rfePosts     int
	rfePuts      int
	ifacePatches int
	ifacePosts   int
	ifaceBodies  [][]byte
	ifacePaths   []string
}

// v2InterfaceServer emulates the relevant state transitions in SMD: successful
// RFE requests create the interface, which ochami must enrich with PATCH.
func v2InterfaceServer(t *testing.T, rec *v2InterfaceRecorder, rfePostStatus int, patchStatuses, postStatuses []int) *httptest.Server {
	t.Helper()
	patchIndex, postIndex := 0, 0
	status := func(w http.ResponseWriter, code int) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(code)
		_, _ = w.Write([]byte(`[]`))
	}
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.Contains(r.URL.Path, "RedfishEndpoints"):
			rec.mu.Lock()
			switch r.Method {
			case http.MethodPost:
				rec.rfePosts++
			case http.MethodPut:
				rec.rfePuts++
			}
			rec.mu.Unlock()
			if r.Method == http.MethodPost {
				status(w, rfePostStatus)
				return
			}
			status(w, http.StatusOK)
		case strings.Contains(r.URL.Path, "EthernetInterfaces"):
			body, err := io.ReadAll(r.Body)
			if err != nil {
				status(w, http.StatusInternalServerError)
				return
			}
			rec.mu.Lock()
			if r.Method == http.MethodPatch {
				rec.ifacePatches++
				rec.ifaceBodies = append(rec.ifaceBodies, body)
				rec.ifacePaths = append(rec.ifacePaths, r.URL.Path)
				code := http.StatusInternalServerError
				if patchIndex < len(patchStatuses) {
					code = patchStatuses[patchIndex]
				}
				patchIndex++
				rec.mu.Unlock()
				status(w, code)
				return
			}
			rec.ifacePosts++
			code := http.StatusInternalServerError
			if postIndex < len(postStatuses) {
				code = postStatuses[postIndex]
			}
			postIndex++
			rec.mu.Unlock()
			status(w, code)
		default:
			status(w, http.StatusCreated)
		}
	}))
}

// TestDiscoverStatic_Success verifies "discover static -d <payload>" populates SMD,
// issuing POST requests for the discovered structures, and exits successfully
// when the server accepts them.
func TestDiscoverStatic_Success(t *testing.T) {
	t.Parallel()

	sawPost := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			sawPost = true
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		w.Write([]byte(`[]`))
	}))
	defer srv.Close()

	res := runOchamiWithRuntime(t, "discover", "static", "-d", discoveryPayload,
		"--ignore-config", "--uri", srv.URL, "--token", "t")
	if res.err != nil {
		t.Fatalf("unexpected error: %v (exit %d)", res.err, res.exitCode)
	}
	if !sawPost {
		t.Error("expected at least one POST to SMD, got none")
	}
}

// TestDiscoverStatic_Overwrite verifies that "discover static --overwrite"
// succeeds against a service that accepts every request.
func TestDiscoverStatic_Overwrite(t *testing.T) {
	t.Parallel()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`[]`))
	}))
	defer srv.Close()

	res := runOchamiWithRuntime(t, "discover", "static", "-d", discoveryPayload, "--overwrite",
		"--ignore-config", "--uri", srv.URL, "--token", "t")
	if res.err != nil {
		t.Fatalf("unexpected error: %v (exit %d)", res.err, res.exitCode)
	}
	if res.exitCode != cli.CodeSuccess {
		t.Errorf("exit code = %d, want %d (%s)", res.exitCode, cli.CodeSuccess, cli.CodeName(cli.CodeSuccess))
	}
}

// TestDiscoverStatic_OverwriteFalse verifies that "discover static
// --overwrite=false" does not use PUT (the overwrite verb for redfish
// endpoints). V2 always PATCHes EthernetInterfaces (this is normal, not an
// overwrite — it enriches auto-created records), so only PUTs are disallowed.
func TestDiscoverStatic_OverwriteFalse(t *testing.T) {
	t.Parallel()

	var mu sync.Mutex
	var puts []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPut {
			mu.Lock()
			puts = append(puts, r.Method+" "+r.URL.Path)
			mu.Unlock()
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(`[]`))
	}))
	defer srv.Close()

	res := runOchamiWithRuntime(t, "discover", "static", "-d", discoveryPayload, "--overwrite=false",
		"--ignore-config", "--uri", srv.URL, "--token", "t")
	if res.err != nil {
		t.Fatalf("unexpected error: %v (exit %d)", res.err, res.exitCode)
	}
	if len(puts) != 0 {
		t.Errorf("PUT requests = %v, want none", puts)
	}
	if strings.Contains(res.stdout, "overwriting any existing data") {
		t.Errorf("output = %q, want no overwrite warning", res.stdout)
	}
}

// smdOverwriteRecorder records which overwrite fallbacks smdOverwriteServer
// served.
type smdOverwriteRecorder struct {
	mu         sync.Mutex
	rfePut     bool
	ifacePatch bool
	groupPatch bool
	// memberPosts holds the IDs POSTed to a group's members endpoint.
	memberPosts []string
}

// smdOverwriteServer returns an httptest.Server that emulates SMD's overwrite
// semantics: it returns 409 Conflict for the first POST to redfish, ethernet,
// and group endpoints (so the command falls back to PUT/PATCH), and 200 for the
// subsequent PUT/PATCH. Components always succeed. It records which fallback
// verbs were seen so tests can assert the fallback path was exercised.
func smdOverwriteServer(t *testing.T, rec *smdOverwriteRecorder) *httptest.Server {
	t.Helper()
	postSeen := map[string]bool{}
	var mu sync.Mutex
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		path := r.URL.Path
		switch {
		case strings.Contains(path, "RedfishEndpoints"):
			if r.Method == http.MethodPost {
				mu.Lock()
				postSeen["rfe"] = true
				mu.Unlock()
				w.WriteHeader(http.StatusConflict)
				w.Write([]byte(`{"type":"about:blank","detail":"exists"}`))
				return
			}
			if r.Method == http.MethodPut {
				rec.mu.Lock()
				rec.rfePut = true
				rec.mu.Unlock()
			}
			w.Write([]byte(`[]`))
		case strings.Contains(path, "EthernetInterfaces"):
			if r.Method == http.MethodPost {
				w.WriteHeader(http.StatusConflict)
				w.Write([]byte(`{"detail":"exists"}`))
				return
			}
			if r.Method == http.MethodPatch {
				rec.mu.Lock()
				rec.ifacePatch = true
				rec.mu.Unlock()
			}
			w.Write([]byte(`[]`))
		case strings.Contains(path, "groups") && strings.HasSuffix(path, "/members"):
			// SMD's group PATCH ignores members, so they are added here.
			if r.Method == http.MethodPost {
				var m struct {
					ID string `json:"id"`
				}
				if err := json.NewDecoder(r.Body).Decode(&m); err == nil {
					rec.mu.Lock()
					rec.memberPosts = append(rec.memberPosts, m.ID)
					rec.mu.Unlock()
				}
				w.WriteHeader(http.StatusCreated)
				return
			}
			w.Write([]byte(`{"ids":[]}`))
		case strings.Contains(path, "groups"):
			if r.Method == http.MethodPost {
				w.WriteHeader(http.StatusConflict)
				w.Write([]byte(`{"detail":"exists"}`))
				return
			}
			if r.Method == http.MethodPatch {
				rec.mu.Lock()
				rec.groupPatch = true
				rec.mu.Unlock()
			}
			w.Write([]byte(`[]`))
		default:
			// Components and everything else succeed.
			w.WriteHeader(http.StatusOK)
			w.Write([]byte(`[]`))
		}
	}))
}

// TestDiscoverStatic_OverwriteFallback verifies that, with --overwrite,
// "discover static" falls back to a PUT for a Redfish endpoint and a PATCH for
// a group when SMD answers their POSTs with 409 Conflict.
func TestDiscoverStatic_OverwriteFallback(t *testing.T) {
	t.Parallel()

	rec := &smdOverwriteRecorder{}
	srv := smdOverwriteServer(t, rec)
	defer srv.Close()

	res := runOchamiWithRuntime(t, "discover", "static", "-d", discoveryPayload, "--overwrite",
		"--ignore-config", "--uri", srv.URL, "--token", "t")
	if res.err != nil {
		t.Fatalf("unexpected error: %v (exit %d)", res.err, res.exitCode)
	}
	rec.mu.Lock()
	defer rec.mu.Unlock()
	if !rec.rfePut {
		t.Error("expected a redfish PUT fallback after 409, got none")
	}
	if !rec.groupPatch {
		t.Error("expected a group PATCH fallback after 409, got none")
	}
	// The existing group has no members, so the node is added to it (#257).
	if len(rec.memberPosts) != 1 {
		t.Errorf("expected the node to be added to the existing group, got member POSTs %v", rec.memberPosts)
	}
}

// TestDiscoverStatic_V1Overwrite verifies that, with --overwrite and
// --discovery-version 1, "discover static" falls back to a PATCH for an
// ethernet interface when SMD answers its POST with 409 Conflict.
func TestDiscoverStatic_V1Overwrite(t *testing.T) {
	t.Parallel()

	rec := &smdOverwriteRecorder{}
	srv := smdOverwriteServer(t, rec)
	defer srv.Close()

	res := runOchamiWithRuntime(t, "discover", "static", "-d", discoveryPayload, "--overwrite",
		"--discovery-version", "1",
		"--ignore-config", "--uri", srv.URL, "--token", "t")
	if res.err != nil {
		t.Fatalf("unexpected error: %v (exit %d)", res.err, res.exitCode)
	}
	rec.mu.Lock()
	defer rec.mu.Unlock()
	if !rec.ifacePatch {
		t.Error("expected an ethernet-interface PATCH fallback after 409, got none")
	}
}

// TestDiscoverStatic_V1 verifies the discovery-version v1 path (non-overwrite)
// POSTs ethernet interfaces.
func TestDiscoverStatic_V1(t *testing.T) {
	t.Parallel()

	var sawIfacePost bool
	var mu sync.Mutex
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost && strings.Contains(r.URL.Path, "EthernetInterfaces") {
			mu.Lock()
			sawIfacePost = true
			mu.Unlock()
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		w.Write([]byte(`[]`))
	}))
	defer srv.Close()

	res := runOchamiWithRuntime(t, "discover", "static", "-d", discoveryPayload,
		"--discovery-version", "1",
		"--ignore-config", "--uri", srv.URL, "--token", "t")
	if res.err != nil {
		t.Fatalf("unexpected error: %v (exit %d)", res.err, res.exitCode)
	}
	mu.Lock()
	defer mu.Unlock()
	if !sawIfacePost {
		t.Error("expected an ethernet-interface POST for discovery-version v1, got none")
	}
}

// TestDiscoverStatic_V2PatchesEthernetInterfaces verifies V2 enriches the
// interface SMD creates from the RedfishEndpoint instead of POSTing a duplicate.
func TestDiscoverStatic_V2PatchesEthernetInterfaces(t *testing.T) {
	t.Parallel()

	rec := &v2InterfaceRecorder{}
	srv := v2InterfaceServer(t, rec, http.StatusCreated, []int{http.StatusOK}, nil)
	defer srv.Close()

	res := runOchamiWithRuntime(t, "discover", "static", "-d", discoveryDualStackPayload,
		"--discovery-version", "2", "--ignore-config", "--uri", srv.URL, "--token", "t")
	if res.err != nil {
		t.Fatalf("unexpected error: %v (exit %d)", res.err, res.exitCode)
	}

	rec.mu.Lock()
	defer rec.mu.Unlock()
	if rec.rfePosts != 1 || rec.ifacePatches != 1 || rec.ifacePosts != 0 {
		t.Fatalf("requests = RFE POST %d, interface PATCH %d, interface POST %d; want 1, 1, 0", rec.rfePosts, rec.ifacePatches, rec.ifacePosts)
	}
	wantPath := "/Inventory/EthernetInterfaces/" + strings.NewReplacer(":", "", "-", "", "_", "").Replace("de:ad:be:ee:ee:f1")
	if len(rec.ifacePaths) != 1 || rec.ifacePaths[0] != wantPath {
		t.Errorf("interface PATCH paths = %v, want [%q]", rec.ifacePaths, wantPath)
	}
	var payload struct {
		IPAddresses []struct {
			IPAddress string
			Network   string
		}
	}
	if err := json.Unmarshal(rec.ifaceBodies[0], &payload); err != nil {
		t.Fatalf("unmarshal interface PATCH = %v", err)
	}
	if len(payload.IPAddresses) != 2 ||
		payload.IPAddresses[0].IPAddress != "172.16.0.1" || payload.IPAddresses[0].Network != "management" ||
		payload.IPAddresses[1].IPAddress != "fd00::1" || payload.IPAddresses[1].Network != "admin_ipv6" {
		t.Errorf("PATCH IPAddresses = %+v, want management IPv4 and admin_ipv6 IPv6", payload.IPAddresses)
	}
}

// TestDiscoverStatic_V2InterfaceCompatibilityFallback verifies V2 POSTs only
// after an interface PATCH returns 404, and retries PATCH after a POST conflict.
func TestDiscoverStatic_V2InterfaceCompatibilityFallback(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name          string
		patchStatuses []int
		postStatuses  []int
		wantPatches   int
		wantPosts     int
	}{
		{
			name:          "post on interface not found",
			patchStatuses: []int{http.StatusNotFound},
			postStatuses:  []int{http.StatusCreated},
			wantPatches:   1,
			wantPosts:     1,
		},
		{
			name:          "retry patch when compatibility post races",
			patchStatuses: []int{http.StatusNotFound, http.StatusOK},
			postStatuses:  []int{http.StatusConflict},
			wantPatches:   2,
			wantPosts:     1,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			rec := &v2InterfaceRecorder{}
			srv := v2InterfaceServer(t, rec, http.StatusCreated, tc.patchStatuses, tc.postStatuses)
			defer srv.Close()

			res := runOchamiWithRuntime(t, "discover", "static", "-d", discoveryDualStackPayload,
				"--discovery-version", "2", "--ignore-config", "--uri", srv.URL, "--token", "t")
			if res.err != nil {
				t.Fatalf("unexpected error: %v (exit %d)", res.err, res.exitCode)
			}
			rec.mu.Lock()
			defer rec.mu.Unlock()
			if rec.ifacePatches != tc.wantPatches || rec.ifacePosts != tc.wantPosts {
				t.Errorf("interface requests = PATCH %d, POST %d; want PATCH %d, POST %d", rec.ifacePatches, rec.ifacePosts, tc.wantPatches, tc.wantPosts)
			}
		})
	}
}

// TestDiscoverStatic_V2DoesNotFallbackAfterOtherPatchFailure verifies V2 does
// not POST an interface after a PATCH failure other than HTTP 404.
func TestDiscoverStatic_V2DoesNotFallbackAfterOtherPatchFailure(t *testing.T) {
	t.Parallel()

	rec := &v2InterfaceRecorder{}
	srv := v2InterfaceServer(t, rec, http.StatusCreated, []int{http.StatusInternalServerError}, nil)
	defer srv.Close()

	res := runOchamiWithRuntime(t, "discover", "static", "-d", discoveryDualStackPayload,
		"--discovery-version", "2", "--ignore-config", "--uri", srv.URL, "--token", "t")
	if res.err == nil {
		t.Fatal("expected interface PATCH failure")
	}
	rec.mu.Lock()
	defer rec.mu.Unlock()
	if rec.ifacePatches != 1 || rec.ifacePosts != 0 {
		t.Errorf("interface requests = PATCH %d, POST %d; want PATCH 1, POST 0", rec.ifacePatches, rec.ifacePosts)
	}
}

// TestDiscoverStatic_V2SkipsInterfacesForFailedRFE verifies V2 does not alter
// interfaces belonging to a RedfishEndpoint request that failed.
func TestDiscoverStatic_V2SkipsInterfacesForFailedRFE(t *testing.T) {
	t.Parallel()

	rec := &v2InterfaceRecorder{}
	srv := v2InterfaceServer(t, rec, http.StatusInternalServerError, nil, nil)
	defer srv.Close()

	res := runOchamiWithRuntime(t, "discover", "static", "-d", discoveryDualStackPayload,
		"--discovery-version", "2", "--ignore-config", "--uri", srv.URL, "--token", "t")
	if res.err == nil {
		t.Fatal("expected redfish endpoint failure")
	}
	rec.mu.Lock()
	defer rec.mu.Unlock()
	if rec.ifacePatches != 0 || rec.ifacePosts != 0 {
		t.Errorf("interface requests = PATCH %d, POST %d; want none after failed RFE", rec.ifacePatches, rec.ifacePosts)
	}
}

// TestDiscoverStatic_V2SkipsInterfacesForRFE409 verifies that a 409 Conflict
// on the RedfishEndpoint POST (MAC already exists) without --overwrite produces
// no interface PATCH or fallback POST. A non-overwrite discovery that reports
// an endpoint conflict must not modify the existing interface.
func TestDiscoverStatic_V2SkipsInterfacesForRFE409(t *testing.T) {
	t.Parallel()

	rec := &v2InterfaceRecorder{}
	srv := v2InterfaceServer(t, rec, http.StatusConflict, nil, nil)
	defer srv.Close()

	res := runOchamiWithRuntime(t, "discover", "static", "-d", discoveryDualStackPayload,
		"--discovery-version", "2", "--ignore-config", "--uri", srv.URL, "--token", "t")
	if res.err == nil {
		t.Fatal("expected redfish endpoint 409 conflict failure")
	}
	rec.mu.Lock()
	defer rec.mu.Unlock()
	if rec.ifacePatches != 0 || rec.ifacePosts != 0 {
		t.Errorf("interface requests = PATCH %d, POST %d; want none after RFE 409", rec.ifacePatches, rec.ifacePosts)
	}
}

// TestDiscoverStatic_V2OverwritePatchesEthernetInterfaces verifies V2 uses
// PATCH for enrichment after its RedfishEndpoint overwrite fallback succeeds.
func TestDiscoverStatic_V2OverwritePatchesEthernetInterfaces(t *testing.T) {
	t.Parallel()

	rec := &v2InterfaceRecorder{}
	srv := v2InterfaceServer(t, rec, http.StatusConflict, []int{http.StatusOK}, nil)
	defer srv.Close()

	res := runOchamiWithRuntime(t, "discover", "static", "-d", discoveryDualStackPayload,
		"--discovery-version", "2", "--overwrite", "--ignore-config", "--uri", srv.URL, "--token", "t")
	if res.err != nil {
		t.Fatalf("unexpected error: %v (exit %d)", res.err, res.exitCode)
	}
	rec.mu.Lock()
	defer rec.mu.Unlock()
	if rec.rfePosts != 1 || rec.rfePuts != 1 || rec.ifacePatches != 1 || rec.ifacePosts != 0 {
		t.Errorf("requests = RFE POST %d, RFE PUT %d, interface PATCH %d, interface POST %d; want 1, 1, 1, 0", rec.rfePosts, rec.rfePuts, rec.ifacePatches, rec.ifacePosts)
	}
}

// TestDiscoverStatic_Stdin verifies the command reads the discovery payload from
// stdin when -d is not passed.
func TestDiscoverStatic_Stdin(t *testing.T) {
	t.Parallel()

	var sawPost bool
	var mu sync.Mutex
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			mu.Lock()
			sawPost = true
			mu.Unlock()
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		w.Write([]byte(`[]`))
	}))
	defer srv.Close()

	res := runOchamiWithInputAndRuntime(t, discoveryPayload,
		"discover", "static", "--ignore-config", "--uri", srv.URL, "--token", "t")
	if res.err != nil {
		t.Fatalf("unexpected error: %v (exit %d)", res.err, res.exitCode)
	}
	mu.Lock()
	defer mu.Unlock()
	if !sawPost {
		t.Error("expected a POST from stdin-provided payload, got none")
	}
}

// TestDiscoverStatic_DeprecatedFormat verifies that "discover static" accepts
// the deprecated discovery format (detected by the bmc_mac node key) and sends
// its data to SMD.
func TestDiscoverStatic_DeprecatedFormat(t *testing.T) {
	t.Parallel()

	const deprecatedPayload = `{
  "nodes": [
    {
      "name": "node01",
      "nid": 1,
      "xname": "x1000c1s7b0n0",
      "bmc_mac": "de:ca:fc:0f:ee:ee",
      "bmc_ip": "172.16.0.101",
      "group": "compute",
      "interfaces": [
        {"mac_addr": "de:ad:be:ee:ee:f1", "ip_addrs": [{"name": "internal", "ip_addr": "172.16.0.1"}]}
      ]
    }
  ]
}`
	var sawPost bool
	var mu sync.Mutex
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			mu.Lock()
			sawPost = true
			mu.Unlock()
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		w.Write([]byte(`[]`))
	}))
	defer srv.Close()

	res := runOchamiWithRuntime(t, "discover", "static", "-d", deprecatedPayload,
		"--ignore-config", "--uri", srv.URL, "--token", "t")
	if res.err != nil {
		t.Fatalf("unexpected error: %v (exit %d)", res.err, res.exitCode)
	}
	mu.Lock()
	defer mu.Unlock()
	if !sawPost {
		t.Error("expected a POST for deprecated-format discovery, got none")
	}
}

// TestDiscoverStatic_Help verifies "discover static --help" succeeds and
// documents the command without requiring a payload or base URI.
func TestDiscoverStatic_Help(t *testing.T) {
	t.Parallel()

	res := runOchamiWithRuntime(t, "--ignore-config", "discover", "static", "--help")
	if res.err != nil {
		t.Fatalf("unexpected error: %v (exit %d)", res.err, res.exitCode)
	}
	if !strings.Contains(res.stdout, "Populate SMD") {
		t.Errorf("expected help to describe the command, got: %s", res.stdout)
	}
}

// TestDiscoverStatic_FlagStateIsLocal verifies one command invocation cannot
// change the default discovery version of a subsequently constructed command.
func TestDiscoverStatic_FlagStateIsLocal(t *testing.T) {
	t.Parallel()

	first := discover_static.NewCmd()
	if err := first.Flags().Set("discovery-version", "1"); err != nil {
		t.Fatalf("set first discovery version: %v", err)
	}

	second := discover_static.NewCmd()
	if got := second.Flags().Lookup("discovery-version").Value.String(); got != "2" {
		t.Errorf("second command discovery version = %q, want default 2", got)
	}
}
