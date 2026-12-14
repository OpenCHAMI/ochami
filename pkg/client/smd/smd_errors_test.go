// SPDX-FileCopyrightText: © 2026 OpenCHAMI a Series of LF Projects, LLC
//
// SPDX-License-Identifier: MIT

package smd

// smd_errors_test.go unit-tests the SMDClient wrapper methods' error arms:
// input rejected before a request is made, blank-ID/MAC edge cases and per-item
// HTTP failures for the iterative POST/PUT/PATCH/DELETE helpers,
// single-envelope HTTP failures, batch semantics under cancellation (order,
// cardinality, and alignment), and the rejection of an ID or label that would
// make a malformed URL.

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/openchami/schemas/schemas/csm"

	"github.com/openchami/ochami/pkg/client"
)

// TestGetGroupMembers_EmptyLabel verifies GetGroupMembers rejects an empty label
// without making a request.
func TestGetGroupMembers_EmptyLabel(t *testing.T) {
	requestMade := false
	sc, srv := newTestSMD(t, func(w http.ResponseWriter, r *http.Request) { requestMade = true })
	defer srv.Close()

	if _, err := sc.GetGroupMembers(context.Background(), "", "tok"); err == nil {
		t.Fatal("expected an error for empty group label, got nil")
	}
	if requestMade {
		t.Error("a request was made despite the empty group label")
	}
}

// TestGetComponentsAll_UnsuccessfulHTTP verifies a non-2XX response from a
// single-shot getter surfaces as an UnsuccessfulHTTPError.
func TestGetComponentsAll_UnsuccessfulHTTP(t *testing.T) {
	sc, srv := newTestSMD(t, func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "boom", http.StatusInternalServerError)
	})
	defer srv.Close()

	_, err := sc.GetComponentsAll(context.Background())
	if err == nil {
		t.Fatal("expected an error, got nil")
	}
	if !errors.Is(err, client.UnsuccessfulHTTPError) {
		t.Errorf("error = %v, want it to wrap client.UnsuccessfulHTTPError", err)
	}
}

// TestPutComponents_BlankID verifies component updates reject missing
// identifiers.
func TestPutComponents_BlankID(t *testing.T) {
	sc, srv := newTestSMD(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	defer srv.Close()

	results := sc.PutComponents(context.Background(), ComponentSlice{Components: []Component{{ID: ""}}}, "tok")
	if len(results) != 1 || !errors.Is(results[0].Err, client.InvalidArgumentError) {
		t.Errorf("results = %v, want a single client.InvalidArgumentError for blank ID", results)
	}
}

// TestPutComponents_HTTPError verifies component update HTTP failures are
// retained per item.
func TestPutComponents_HTTPError(t *testing.T) {
	sc, srv := newTestSMD(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	})
	defer srv.Close()

	results := sc.PutComponents(context.Background(), ComponentSlice{Components: []Component{{ID: "x0c0s0b0n0"}}}, "tok")
	if len(results) != 1 || results[0].Err == nil {
		t.Errorf("results = %v, want a single non-nil error for HTTP failure", results)
	}
}

// TestPatchEthernetInterfaces_EdgeCases verifies that PatchEthernetInterfaces
// derives a missing ID from the MAC address and reports an interface with
// neither, or an unsuccessful response, as that item's error.
func TestPatchEthernetInterfaces_EdgeCases(t *testing.T) {
	tests := []struct {
		name       string
		eis        []EthernetInterface
		status     int
		wantErrIdx []bool // true = expect non-nil per-item error
	}{
		{
			name:       "blank ID and blank MAC",
			eis:        []EthernetInterface{{}},
			status:     http.StatusOK,
			wantErrIdx: []bool{true},
		},
		{
			name:       "blank ID adapts from MAC",
			eis:        []EthernetInterface{{MACAddress: "de:ad:be:ef:00:00"}},
			status:     http.StatusOK,
			wantErrIdx: []bool{false},
		},
		{
			name:       "http error",
			eis:        []EthernetInterface{{ID: "deadbeef0000"}},
			status:     http.StatusInternalServerError,
			wantErrIdx: []bool{true},
		},
	}

	for _, tt := range tests {
		tc := tt
		t.Run(tc.name, func(t *testing.T) {
			sc, srv := newTestSMD(t, func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(tc.status)
			})
			defer srv.Close()

			results := sc.PatchEthernetInterfaces(context.Background(), tc.eis, "tok")
			if len(results) != len(tc.wantErrIdx) {
				t.Fatalf("results length = %d, want %d", len(results), len(tc.wantErrIdx))
			}
			for i, wantErr := range tc.wantErrIdx {
				if (results[i].Err != nil) != wantErr {
					t.Errorf("result[%d].Err = %v, wantErr %v", i, results[i].Err, wantErr)
				}
			}
		})
	}
}

// TestPatchComponentsNID_HTTPError verifies NID patch failures are propagated.
func TestPatchComponentsNID_HTTPError(t *testing.T) {
	sc, srv := newTestSMD(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	})
	defer srv.Close()

	_, err := sc.PatchComponentsNID(context.Background(), ComponentSlice{Components: []Component{{ID: "x0c0s0b0n0", NID: 1}}}, "tok")
	if err == nil {
		t.Fatal("PatchComponentsNID: expected error on HTTP failure, got nil")
	}
}

// TestIterativeWrites_PreserveMixedResultAlignment verifies every iterative
// writer returns one result per input item, in order, when one request
// succeeds and the next receives an unsuccessful HTTP response.
func TestIterativeWrites_PreserveMixedResultAlignment(t *testing.T) {
	cases := []struct {
		name       string
		wantMethod string
		call       func(sc *SMDClient) (client.BatchResult[client.HTTPEnvelope], error)
	}{
		{"PostRedfishEndpoints", http.MethodPost, func(sc *SMDClient) (client.BatchResult[client.HTTPEnvelope], error) {
			return sc.PostRedfishEndpoints(context.Background(), RedfishEndpointSlice{RedfishEndpoints: []csm.RedfishEndpoint{{ID: "x0c0s0b0"}, {ID: "x0c0s0b1"}}}, "tok"), nil
		}},
		{"PostRedfishEndpointsV2", http.MethodPost, func(sc *SMDClient) (client.BatchResult[client.HTTPEnvelope], error) {
			return sc.PostRedfishEndpointsV2(context.Background(), RedfishEndpointSliceV2{RedfishEndpoints: []RedfishEndpointV2{{RedfishEndpoint: csm.RedfishEndpoint{ID: "x0c0s0b0"}}, {RedfishEndpoint: csm.RedfishEndpoint{ID: "x0c0s0b1"}}}}, "tok"), nil
		}},
		{"PostEthernetInterfaces", http.MethodPost, func(sc *SMDClient) (client.BatchResult[client.HTTPEnvelope], error) {
			return sc.PostEthernetInterfaces(context.Background(), []EthernetInterface{{ComponentID: "x0c0s0b0n0", MACAddress: "de:ad:be:ef:00:00"}, {ComponentID: "x0c0s0b0n1", MACAddress: "de:ad:be:ef:00:01"}}, "tok"), nil
		}},
		{"PostGroups", http.MethodPost, func(sc *SMDClient) (client.BatchResult[client.HTTPEnvelope], error) {
			return sc.PostGroups(context.Background(), []Group{{Label: "compute"}, {Label: "storage"}}, "tok"), nil
		}},
		{"PostGroupMembers", http.MethodPost, func(sc *SMDClient) (client.BatchResult[client.HTTPEnvelope], error) {
			return sc.PostGroupMembers(context.Background(), "tok", "compute", "x0c0s0b0n0", "x0c0s0b0n1")
		}},
		{"PutComponents", http.MethodPut, func(sc *SMDClient) (client.BatchResult[client.HTTPEnvelope], error) {
			return sc.PutComponents(context.Background(), ComponentSlice{Components: []Component{{ID: "x0c0s0b0n0"}, {ID: "x0c0s0b0n1"}}}, "tok"), nil
		}},
		{"PutRedfishEndpoints", http.MethodPut, func(sc *SMDClient) (client.BatchResult[client.HTTPEnvelope], error) {
			return sc.PutRedfishEndpoints(context.Background(), RedfishEndpointSlice{RedfishEndpoints: []csm.RedfishEndpoint{{ID: "x0c0s0b0"}, {ID: "x0c0s0b1"}}}, "tok"), nil
		}},
		{"PutRedfishEndpointsV2", http.MethodPut, func(sc *SMDClient) (client.BatchResult[client.HTTPEnvelope], error) {
			return sc.PutRedfishEndpointsV2(context.Background(), RedfishEndpointSliceV2{RedfishEndpoints: []RedfishEndpointV2{{RedfishEndpoint: csm.RedfishEndpoint{ID: "x0c0s0b0"}}, {RedfishEndpoint: csm.RedfishEndpoint{ID: "x0c0s0b1"}}}}, "tok"), nil
		}},
		{"PatchEthernetInterfaces", http.MethodPatch, func(sc *SMDClient) (client.BatchResult[client.HTTPEnvelope], error) {
			return sc.PatchEthernetInterfaces(context.Background(), []EthernetInterface{{ID: "deadbeef0000"}, {ID: "deadbeef0001"}}, "tok"), nil
		}},
		{"PatchGroups", "PATCH-or-GET", func(sc *SMDClient) (client.BatchResult[client.HTTPEnvelope], error) {
			return sc.PatchGroups(context.Background(), []Group{{Label: "compute"}, {Label: "storage"}}, "tok"), nil
		}},
		{"PatchGroupFields", http.MethodPatch, func(sc *SMDClient) (client.BatchResult[client.HTTPEnvelope], error) {
			return sc.PatchGroupFields(context.Background(), []GroupPatch{{Label: "compute"}, {Label: "storage"}}, "tok"), nil
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			requests := 0
			sc, srv := newTestSMD(t, func(w http.ResponseWriter, r *http.Request) {
				requests++
				// Special handling for PatchGroups which does GET + PATCH
				if tc.wantMethod == "PATCH-or-GET" {
					if r.Method == http.MethodGet {
						// GET /groups/<label>/members returns empty members list
						w.Header().Set("Content-Type", "application/json")
						w.Write([]byte(`{"ids":[]}`))
						return
					}
					if r.Method != http.MethodPatch {
						t.Errorf("request method = %s, want PATCH", r.Method)
					}
				} else if r.Method != tc.wantMethod {
					t.Errorf("request method = %s, want %s", r.Method, tc.wantMethod)
				}
				if got := r.Header.Get("Authorization"); got != "Bearer tok" {
					t.Errorf("Authorization = %q, want %q", got, "Bearer tok")
				}
				if requests == 1 {
					w.WriteHeader(http.StatusOK)
					return
				}
				http.Error(w, "boom", http.StatusInternalServerError)
			})
			defer srv.Close()

			results, err := tc.call(sc)
			if err != nil {
				t.Fatalf("%s: control-flow error = %v, want nil", tc.name, err)
			}
			if len(results) != 2 {
				t.Fatalf("%s: result length = %d, want 2", tc.name, len(results))
			}
			if results[0].Err != nil || results[0].Value.StatusCode != http.StatusOK {
				t.Errorf("%s: first result = (status %d, err %v), want success", tc.name, results[0].Value.StatusCode, results[0].Err)
			}
			if !errors.Is(results[1].Err, client.UnsuccessfulHTTPError) || results[1].Value.StatusCode != http.StatusInternalServerError {
				t.Errorf("%s: second result = (status %d, err %v), want HTTP failure", tc.name, results[1].Value.StatusCode, results[1].Err)
			}
		})
	}
}

// TestDeleteGroupMembers_Guards verifies group and member identifiers are required for deletion.
func TestDeleteGroupMembers_Guards(t *testing.T) {
	requests := 0
	sc, srv := newTestSMD(t, func(w http.ResponseWriter, r *http.Request) {
		requests++
		w.WriteHeader(http.StatusOK)
	})
	defer srv.Close()

	tests := []struct {
		name    string
		group   string
		members []string
	}{
		{name: "blank group", group: "", members: []string{"x0c0s0b0n0"}},
		{name: "no members", group: "compute"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := sc.DeleteGroupMembers(context.Background(), "tok", tc.group, tc.members...); err == nil {
				t.Fatal("DeleteGroupMembers() error = nil, want argument error")
			}
		})
	}
	if requests != 0 {
		t.Errorf("requests = %d, want no requests for rejected arguments", requests)
	}
}

// TestPostComponents_HTTPError verifies the single-envelope PostComponents
// helper returns an error on HTTP failure.
func TestPostComponents_HTTPError(t *testing.T) {
	sc, srv := newTestSMD(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	})
	defer srv.Close()

	if _, err := sc.PostComponents(context.Background(), ComponentSlice{Components: []Component{{ID: "x0c0s0b0n0"}}}, "tok"); err == nil {
		t.Fatal("PostComponents: expected error on HTTP failure, got nil")
	}
}

// TestSingleEnvelopeWrappers_HTTPError verifies representative SMD helpers
// preserve the unsuccessful-HTTP sentinel while adding operation context.
func TestSingleEnvelopeWrappers_HTTPError(t *testing.T) {
	cases := []struct {
		name string
		call func(*SMDClient) error
	}{
		{name: "status", call: func(sc *SMDClient) error {
			_, err := sc.GetStatus(context.Background(), "")
			return err
		}},
		{name: "group members", call: func(sc *SMDClient) error {
			_, err := sc.GetGroupMembers(context.Background(), "compute", "tok")
			return err
		}},
		{name: "put group members", call: func(sc *SMDClient) error {
			_, err := sc.PutGroupMembers(context.Background(), "tok", "compute", "x0c0s0b0n0")
			return err
		}},
		{name: "ethernet interface", call: func(sc *SMDClient) error {
			_, err := sc.GetEthernetInterfaceByID(context.Background(), "deadbeef", "tok", false)
			return err
		}},
		{name: "ethernet interface IPs", call: func(sc *SMDClient) error {
			_, err := sc.GetEthernetInterfaceByID(context.Background(), "deadbeef", "tok", true)
			return err
		}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			sc, srv := newTestSMD(t, func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(http.StatusInternalServerError)
			})
			defer srv.Close()

			err := tc.call(sc)
			if err == nil {
				t.Fatal("call returned nil error on HTTP failure")
			}
			if !errors.Is(err, client.UnsuccessfulHTTPError) {
				t.Errorf("error = %v, want wrapped UnsuccessfulHTTPError", err)
			}
		})
	}
}

// TestSMDBatch_CancellationPreservesAlignment verifies that batch methods
// called with an already-canceled context send no requests and return one
// context.Canceled result per input.
func TestSMDBatch_CancellationPreservesAlignment(t *testing.T) {
	requests := 0
	sc, srv := newTestSMD(t, func(w http.ResponseWriter, r *http.Request) {
		requests++
	})
	defer srv.Close()

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	tests := []struct {
		name string
		call func() client.BatchResult[client.HTTPEnvelope]
	}{
		{"PostGroups", func() client.BatchResult[client.HTTPEnvelope] {
			return sc.PostGroups(ctx, []Group{{Label: "compute"}, {Label: "storage"}}, "tok")
		}},
		{"GetComponentEndpoints", func() client.BatchResult[client.HTTPEnvelope] {
			return sc.GetComponentEndpoints(ctx, "", "x0c0s0b0n0", "x0c0s0b0n1")
		}},
		{"DeleteComponents", func() client.BatchResult[client.HTTPEnvelope] {
			return sc.DeleteComponents(ctx, "", "x0c0s0b0n0", "x0c0s0b0n1")
		}},
		{"PutComponents", func() client.BatchResult[client.HTTPEnvelope] {
			return sc.PutComponents(ctx, ComponentSlice{Components: []Component{{ID: "x0c0s0b0n0", Type: "Node"}, {ID: "x0c0s0b0n1", Type: "Node"}}}, "")
		}},
		{"PostRedfishEndpoints", func() client.BatchResult[client.HTTPEnvelope] {
			return sc.PostRedfishEndpoints(ctx, RedfishEndpointSlice{RedfishEndpoints: []csm.RedfishEndpoint{{ID: "rfe0"}, {ID: "rfe1"}}}, "")
		}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			results := tc.call()
			if len(results) != 2 {
				t.Fatalf("results length = %d, want 2", len(results))
			}
			for i, result := range results {
				if !errors.Is(result.Err, context.Canceled) {
					t.Errorf("result[%d].Err = %v, want context.Canceled", i, result.Err)
				}
			}
		})
	}
	if requests != 0 {
		t.Errorf("requests = %d, want 0", requests)
	}
}

type smdRoundTripFunc func(*http.Request) (*http.Response, error)

func (f smdRoundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

// TestSMDBatch_CancellationBetweenItems verifies that cancellation after the first
// item completes stops subsequent operations and marks remaining results with
// context.Canceled. This test uses the same pattern as client.RunBatch's own
// tests in pkg/client/batch_test.go: cancel from within the first operation's
// callback.
func TestSMDBatch_CancellationBetweenItems(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	requests := 0
	c, err := NewClient("https://example.com")
	if err != nil {
		t.Fatal(err)
	}
	c.Client = &http.Client{Transport: smdRoundTripFunc(func(r *http.Request) (*http.Response, error) {
		requests++
		cancel()
		return &http.Response{
			Status: "200 OK", StatusCode: http.StatusOK, Header: make(http.Header),
			Body: io.NopCloser(strings.NewReader(`{}`)), Request: r,
		}, nil
	})}

	results := c.PutComponents(ctx, ComponentSlice{Components: []Component{{ID: "x0"}, {ID: "x1"}, {ID: "x2"}}}, "tok")
	if len(results) != 3 || results[0].Err != nil || !errors.Is(results[1].Err, context.Canceled) || !errors.Is(results[2].Err, context.Canceled) {
		t.Fatalf("results = %#v, want success followed by aligned cancellation errors", results)
	}
	if requests != 1 {
		t.Fatalf("requests = %d, want 1", requests)
	}
}

// TestSMDBatch_AllFailure verifies that all items in a batch can fail and results
// maintain exact cardinality and order.
func TestSMDBatch_AllFailure(t *testing.T) {
	var requestPaths []string
	sc, srv := newTestSMD(t, func(w http.ResponseWriter, r *http.Request) {
		requestPaths = append(requestPaths, r.URL.Path)
		http.Error(w, "not found", http.StatusNotFound)
	})
	defer srv.Close()

	xnames := []string{"x0c0s0b0n0", "x0c0s0b0n1", "x0c0s0b0n2"}
	results := sc.DeleteComponents(context.Background(), "", xnames...)

	if len(results) != len(xnames) {
		t.Fatalf("results length = %d, want %d", len(results), len(xnames))
	}

	// All should fail
	for i, result := range results {
		if result.Err == nil {
			t.Errorf("result[%d].Err = nil, want non-nil", i)
		}
		if !errors.Is(result.Err, client.UnsuccessfulHTTPError) {
			t.Errorf("result[%d].Err = %v, want UnsuccessfulHTTPError", i, result.Err)
		}
	}

	// Verify exact request order
	wantPaths := []string{
		"/State/Components/x0c0s0b0n0",
		"/State/Components/x0c0s0b0n1",
		"/State/Components/x0c0s0b0n2",
	}
	if len(requestPaths) != len(wantPaths) {
		t.Fatalf("request paths length = %d, want %d", len(requestPaths), len(wantPaths))
	}
	for i, want := range wantPaths {
		if requestPaths[i] != want {
			t.Errorf("requestPaths[%d] = %q, want %q", i, requestPaths[i], want)
		}
	}
}

// TestSMDBatch_ExactOrderAndCardinality verifies that results maintain exact
// input order and cardinality for mixed success/failure outcomes.
func TestSMDBatch_ExactOrderAndCardinality(t *testing.T) {
	var requestOrder []int
	sc, srv := newTestSMD(t, func(w http.ResponseWriter, r *http.Request) {
		// Extract index from path: /State/Components/x0c0s0b0n{N}
		path := r.URL.Path
		idx := path[len(path)-1] - '0' // Simple extraction for this test
		requestOrder = append(requestOrder, int(idx))
		// Fail on items 1 and 3 (0-indexed)
		if idx == 1 || idx == 3 {
			http.Error(w, "error", http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusOK)
	})
	defer srv.Close()

	// Use 4 items: 0, 1, 2, 3
	xnames := []string{"x0c0s0b0n0", "x0c0s0b0n1", "x0c0s0b0n2", "x0c0s0b0n3"}
	results := sc.GetComponentEndpoints(context.Background(), "", xnames...)

	if len(results) != len(xnames) {
		t.Fatalf("results length = %d, want %d", len(results), len(xnames))
	}

	// Verify exact order: 0 succeeds, 1 fails, 2 succeeds, 3 fails
	if results[0].Err != nil {
		t.Errorf("result[0] should succeed")
	}
	if results[1].Err == nil {
		t.Errorf("result[1] should fail")
	}
	if results[2].Err != nil {
		t.Errorf("result[2] should succeed")
	}
	if results[3].Err == nil {
		t.Errorf("result[3] should fail")
	}

	// Verify request order matches input order
	wantOrder := []int{0, 1, 2, 3}
	if len(requestOrder) != len(wantOrder) {
		t.Fatalf("request order length = %d, want %d", len(requestOrder), len(wantOrder))
	}
	for i, want := range wantOrder {
		if requestOrder[i] != want {
			t.Errorf("requestOrder[%d] = %d, want %d", i, requestOrder[i], want)
		}
	}
}

// TestPutRedfishEndpoints_BlankID verifies PutRedfishEndpoints rejects an
// endpoint with a blank ID as an InvalidArgumentError without sending it, and
// still sends the endpoints around it.
func TestPutRedfishEndpoints_BlankID(t *testing.T) {
	var requests []string
	sc, srv := newTestSMD(t, func(w http.ResponseWriter, r *http.Request) {
		requests = append(requests, r.Method+" "+r.URL.Path)
	})
	defer srv.Close()

	rfes := []csm.RedfishEndpoint{
		{ID: "rfe0"},
		{ID: ""}, // Blank ID
		{ID: "rfe2"},
	}
	results := sc.PutRedfishEndpoints(context.Background(), RedfishEndpointSlice{RedfishEndpoints: rfes}, "")

	if len(results) != len(rfes) {
		t.Fatalf("results length = %d, want %d", len(results), len(rfes))
	}

	// A blank ID fails local validation before any request is issued for that
	// item; the executor is not short-circuited by a single item's failure, so
	// items after it are still attempted.
	if results[0].Err != nil {
		t.Errorf("result[0].Err = %v, want nil", results[0].Err)
	}
	if !errors.Is(results[1].Err, client.InvalidArgumentError) {
		t.Errorf("result[1].Err = %v, want client.InvalidArgumentError for blank ID", results[1].Err)
	}
	if results[2].Err != nil {
		t.Errorf("result[2].Err = %v, want nil (executor continues past item-local failures)", results[2].Err)
	}

	// Only the first and third items reach the server; the second fails
	// validation locally and never issues a request.
	want := []string{"PUT /Inventory/RedfishEndpoints/rfe0", "PUT /Inventory/RedfishEndpoints/rfe2"}
	if len(requests) != len(want) || requests[0] != want[0] || requests[1] != want[1] {
		t.Errorf("requests = %v, want %v", requests, want)
	}
}

// TestIterativeDeletes_PreserveMixedResultAlignment verifies that each
// iterative delete keeps the success and failure results in input order.
func TestIterativeDeletes_PreserveMixedResultAlignment(t *testing.T) {
	cases := []struct {
		name string
		call func(sc *SMDClient) (client.BatchResult[client.HTTPEnvelope], error)
	}{
		{"components", func(sc *SMDClient) (client.BatchResult[client.HTTPEnvelope], error) {
			return sc.DeleteComponents(context.Background(), "tok", "x0c0s0b0n0", "x0c0s0b0n1"), nil
		}},
		{"rfe", func(sc *SMDClient) (client.BatchResult[client.HTTPEnvelope], error) {
			return sc.DeleteRedfishEndpoints(context.Background(), "tok", "x0c0s0b0", "x0c0s0b1"), nil
		}},
		{"iface", func(sc *SMDClient) (client.BatchResult[client.HTTPEnvelope], error) {
			return sc.DeleteEthernetInterfaces(context.Background(), "tok", "de:ad:be:ef:00:01", "de:ad:be:ef:00:02"), nil
		}},
		{"compendpoints", func(sc *SMDClient) (client.BatchResult[client.HTTPEnvelope], error) {
			return sc.DeleteComponentEndpoints(context.Background(), "tok", "x0c0s0b0n0", "x0c0s0b0n1"), nil
		}},
		{"groups", func(sc *SMDClient) (client.BatchResult[client.HTTPEnvelope], error) {
			return sc.DeleteGroups(context.Background(), "tok", "compute", "storage"), nil
		}},
		{"groupmembers", func(sc *SMDClient) (client.BatchResult[client.HTTPEnvelope], error) {
			return sc.DeleteGroupMembers(context.Background(), "tok", "compute", "x0c0s0b0n0", "x0c0s0b0n1")
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			requests := 0
			sc, srv := newTestSMD(t, func(w http.ResponseWriter, r *http.Request) {
				requests++
				if requests == 1 {
					w.WriteHeader(http.StatusOK)
					return
				}
				http.Error(w, "boom", http.StatusInternalServerError)
			})
			defer srv.Close()

			results, err := tc.call(sc)
			if err != nil {
				t.Fatalf("%s: control-flow error = %v, want nil", tc.name, err)
			}
			if len(results) != 2 {
				t.Fatalf("%s: results length = %d, want 2", tc.name, len(results))
			}
			if results[0].Err != nil || results[0].Value.StatusCode != http.StatusOK {
				t.Errorf("%s: first result = (status %d, err %v), want success", tc.name, results[0].Value.StatusCode, results[0].Err)
			}
			if !errors.Is(results[1].Err, client.UnsuccessfulHTTPError) || results[1].Value.StatusCode != http.StatusInternalServerError {
				t.Errorf("%s: second result = (status %d, err %v), want HTTP failure", tc.name, results[1].Value.StatusCode, results[1].Err)
			}
		})
	}
}

// TestSMDClient_RejectsBlankRequiredFields verifies the iterative helpers
// report a per-item error in their BatchResult when a required field is left
// blank.
func TestSMDClient_RejectsBlankRequiredFields(t *testing.T) {
	c, srv := newTestSMD(t, func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusOK) })
	defer srv.Close()

	results := c.PutRedfishEndpoints(context.Background(), RedfishEndpointSlice{RedfishEndpoints: []csm.RedfishEndpoint{{}}}, "")
	if len(results) != 1 || results[0].Err == nil {
		t.Fatalf("blank RFE results = %v", results)
	}
	results = c.PutRedfishEndpointsV2(context.Background(), RedfishEndpointSliceV2{RedfishEndpoints: []RedfishEndpointV2{{}}}, "")
	if len(results) != 1 || results[0].Err == nil {
		t.Fatalf("blank RFE v2 results = %v", results)
	}
	results = c.PatchEthernetInterfaces(context.Background(), []EthernetInterface{{}}, "")
	if len(results) != 1 || results[0].Err == nil {
		t.Fatalf("blank interface results = %v", results)
	}
	results = c.PatchGroups(context.Background(), []Group{{}}, "")
	if len(results) != 1 || results[0].Err == nil {
		t.Fatalf("blank group results = %v", results)
	}
	results = c.PatchGroupFields(context.Background(), []GroupPatch{{}}, "")
	if len(results) != 1 || results[0].Err == nil {
		t.Fatalf("blank group patch results = %v", results)
	}
}

// TestSMD_InvalidID verifies that each method that is not a delete reports an
// ID that is blank or is not a single path segment as that item's error,
// wrapping client.InvalidArgumentError, without sending a request for it, while
// still sending a request for the valid ID.
func TestSMD_InvalidID(t *testing.T) {
	ctx := context.Background()
	cases := []struct {
		name string
		call func(sc *SMDClient) client.BatchResult[client.HTTPEnvelope]
	}{
		{"get component endpoints", func(sc *SMDClient) client.BatchResult[client.HTTPEnvelope] {
			return sc.GetComponentEndpoints(ctx, "tok", "", "x0c0s0b0n0", "..")
		}},
		{"put components", func(sc *SMDClient) client.BatchResult[client.HTTPEnvelope] {
			return sc.PutComponents(ctx, ComponentSlice{Components: []Component{{ID: "."}, {ID: "x0c0s0b0n0"}, {ID: "a/b"}}}, "tok")
		}},
		{"put redfish endpoints", func(sc *SMDClient) client.BatchResult[client.HTTPEnvelope] {
			return sc.PutRedfishEndpoints(ctx, RedfishEndpointSlice{RedfishEndpoints: []csm.RedfishEndpoint{{ID: ".."}, {ID: "x0c0s0b0"}, {ID: " "}}}, "tok")
		}},
		{"put redfish endpoints v2", func(sc *SMDClient) client.BatchResult[client.HTTPEnvelope] {
			return sc.PutRedfishEndpointsV2(ctx, RedfishEndpointSliceV2{RedfishEndpoints: []RedfishEndpointV2{
				{RedfishEndpoint: csm.RedfishEndpoint{ID: "a/b"}},
				{RedfishEndpoint: csm.RedfishEndpoint{ID: "x0c0s0b0"}},
				{RedfishEndpoint: csm.RedfishEndpoint{ID: "."}},
			}}, "tok")
		}},
		{"patch ethernet interfaces", func(sc *SMDClient) client.BatchResult[client.HTTPEnvelope] {
			return sc.PatchEthernetInterfaces(ctx, []EthernetInterface{{ID: ".."}, {ID: "decafc0ffee"}, {MACAddress: "::"}}, "tok")
		}},
		{"patch groups", func(sc *SMDClient) client.BatchResult[client.HTTPEnvelope] {
			return sc.PatchGroups(ctx, []Group{{Label: ".."}, {Label: "compute"}, {Label: ""}}, "tok")
		}},
		{"patch group fields", func(sc *SMDClient) client.BatchResult[client.HTTPEnvelope] {
			return sc.PatchGroupFields(ctx, []GroupPatch{{Label: ".."}, {Label: "compute"}, {Label: "a/b"}}, "tok")
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var requests atomic.Int32
			sc, srv := newTestSMD(t, func(w http.ResponseWriter, r *http.Request) {
				requests.Add(1)
				// PatchGroups does GET /groups/<label>/members first
				if tc.name == "patch groups" && r.Method == http.MethodGet {
					w.Header().Set("Content-Type", "application/json")
					w.Write([]byte(`{"ids":[]}`))
					return
				}
				w.WriteHeader(http.StatusOK)
			})
			defer srv.Close()

			results := tc.call(sc)
			if len(results) != 3 {
				t.Fatalf("results length = %d, want 3", len(results))
			}
			for _, i := range []int{0, 2} {
				if !errors.Is(results[i].Err, client.InvalidArgumentError) {
					t.Errorf("results[%d].Err = %v, want it to wrap client.InvalidArgumentError", i, results[i].Err)
				}
			}
			if results[1].Err != nil {
				t.Errorf("results[1].Err = %v, want nil", results[1].Err)
			}
			// PatchGroups makes GET + PATCH (2 requests for valid ID), others make 1
			wantRequests := int32(1)
			if tc.name == "patch groups" {
				wantRequests = 2
			}
			if got := requests.Load(); got != wantRequests {
				t.Errorf("request count = %d, want %d", got, wantRequests)
			}
		})
	}
}

// TestSMD_InvalidSingleID verifies that methods addressing a single resource,
// or a group's membership as a whole, reject an ID that is blank or is not a
// single path segment with an error wrapping client.InvalidArgumentError,
// without sending a request.
func TestSMD_InvalidSingleID(t *testing.T) {
	ctx := context.Background()
	var requests atomic.Int32
	sc, srv := newTestSMD(t, func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
	})
	defer srv.Close()

	calls := []struct {
		name string
		call func(id string) error
	}{
		{"get component", func(id string) error {
			_, err := sc.GetComponentsXname(ctx, id, "tok")
			return err
		}},
		{"get ethernet interface", func(id string) error {
			_, err := sc.GetEthernetInterfaceByID(ctx, id, "tok", false)
			return err
		}},
		{"get ethernet interface IPs", func(id string) error {
			_, err := sc.GetEthernetInterfaceByID(ctx, id, "tok", true)
			return err
		}},
		{"get group members", func(id string) error {
			_, err := sc.GetGroupMembers(ctx, id, "tok")
			return err
		}},
		{"post group members", func(id string) error {
			_, err := sc.PostGroupMembers(ctx, "tok", id, "x0c0s0b0n0")
			return err
		}},
		{"put group members", func(id string) error {
			_, err := sc.PutGroupMembers(ctx, "tok", id, "x0c0s0b0n0")
			return err
		}},
	}
	for _, tc := range calls {
		t.Run(tc.name, func(t *testing.T) {
			for _, id := range []string{"", " ", ".", "..", "a/b"} {
				if err := tc.call(id); !errors.Is(err, client.InvalidArgumentError) {
					t.Errorf("ID %q: error = %v, want it to wrap client.InvalidArgumentError", id, err)
				}
			}
		})
	}
	if got := requests.Load(); got != 0 {
		t.Errorf("request count = %d, want 0", got)
	}
}

// TestEthernetInterface_EffectiveID verifies that an interface's own ID wins
// and that a blank one is adapted from its MAC address.
func TestEthernetInterface_EffectiveID(t *testing.T) {
	tests := []struct {
		ei   EthernetInterface
		want string
	}{
		{EthernetInterface{ID: "decafc0ffee", MACAddress: "de:ad:be:ef:00:00"}, "decafc0ffee"},
		{EthernetInterface{MACAddress: "DE:AD-BE_EF:00:00"}, "deadbeef0000"},
		{EthernetInterface{MACAddress: "::"}, ""},
		{EthernetInterface{}, ""},
	}
	for _, tc := range tests {
		if got := tc.ei.EffectiveID(); got != tc.want {
			t.Errorf("%+v.EffectiveID() = %q, want %q", tc.ei, got, tc.want)
		}
	}
}

// TestSMD_InvalidBodyID verifies that a method that only sends an ID in its
// request body still rejects one that could not be addressed later, wrapping
// client.InvalidArgumentError, without sending a request for it.
func TestSMD_InvalidBodyID(t *testing.T) {
	ctx := context.Background()
	cases := []struct {
		name string
		call func(sc *SMDClient) (client.BatchResult[client.HTTPEnvelope], error)
	}{
		{"post redfish endpoints", func(sc *SMDClient) (client.BatchResult[client.HTTPEnvelope], error) {
			return sc.PostRedfishEndpoints(ctx, RedfishEndpointSlice{RedfishEndpoints: []csm.RedfishEndpoint{{ID: ".."}, {ID: "x0c0s0b0"}, {}}}, "tok"), nil
		}},
		{"post redfish endpoints v2", func(sc *SMDClient) (client.BatchResult[client.HTTPEnvelope], error) {
			return sc.PostRedfishEndpointsV2(ctx, RedfishEndpointSliceV2{RedfishEndpoints: []RedfishEndpointV2{
				{RedfishEndpoint: csm.RedfishEndpoint{ID: "a/b"}},
				{RedfishEndpoint: csm.RedfishEndpoint{ID: "x0c0s0b0"}},
				{RedfishEndpoint: csm.RedfishEndpoint{Hostname: ".."}},
			}}, "tok"), nil
		}},
		{"post ethernet interfaces", func(sc *SMDClient) (client.BatchResult[client.HTTPEnvelope], error) {
			return sc.PostEthernetInterfaces(ctx, []EthernetInterface{{ID: ".."}, {MACAddress: "de:ad:be:ef:00:00"}, {MACAddress: "::"}}, "tok"), nil
		}},
		{"post groups", func(sc *SMDClient) (client.BatchResult[client.HTTPEnvelope], error) {
			member := Group{Label: "compute"}
			member.Members.IDs = []string{"x0c0s0b0n0", ".."}
			return sc.PostGroups(ctx, []Group{{Label: ".."}, {Label: "compute"}, member}, "tok"), nil
		}},
		{"post group members", func(sc *SMDClient) (client.BatchResult[client.HTTPEnvelope], error) {
			return sc.PostGroupMembers(ctx, "tok", "compute", "", "x0c0s0b0n0", "..")
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var requests atomic.Int32
			sc, srv := newTestSMD(t, func(w http.ResponseWriter, r *http.Request) {
				requests.Add(1)
				w.WriteHeader(http.StatusOK)
			})
			defer srv.Close()

			results, err := tc.call(sc)
			if err != nil {
				t.Fatalf("operation-wide error = %v, want nil", err)
			}
			if len(results) != 3 {
				t.Fatalf("results length = %d, want 3", len(results))
			}
			for _, i := range []int{0, 2} {
				if !errors.Is(results[i].Err, client.InvalidArgumentError) {
					t.Errorf("results[%d].Err = %v, want it to wrap client.InvalidArgumentError", i, results[i].Err)
				}
			}
			if results[1].Err != nil {
				t.Errorf("results[1].Err = %v, want nil", results[1].Err)
			}
			if got := requests.Load(); got != 1 {
				t.Errorf("request count = %d, want 1", got)
			}
		})
	}
}

// TestSMD_InvalidBodyIDInSingleRequest verifies that a method sending every ID
// in one request rejects the whole request for one bad ID.
func TestSMD_InvalidBodyIDInSingleRequest(t *testing.T) {
	ctx := context.Background()
	var requests atomic.Int32
	sc, srv := newTestSMD(t, func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
	})
	defer srv.Close()

	if _, err := sc.PostComponents(ctx, ComponentSlice{Components: []Component{{ID: "x0c0s0b0n0"}, {ID: ".."}}}, "tok"); !errors.Is(err, client.InvalidArgumentError) {
		t.Errorf("PostComponents() error = %v, want it to wrap client.InvalidArgumentError", err)
	}
	if _, err := sc.PutGroupMembers(ctx, "tok", "compute", "x0c0s0b0n0", ".."); !errors.Is(err, client.InvalidArgumentError) {
		t.Errorf("PutGroupMembers() error = %v, want it to wrap client.InvalidArgumentError", err)
	}
	if got := requests.Load(); got != 0 {
		t.Errorf("request count = %d, want 0", got)
	}
}

// TestPostRedfishEndpoints_BlankIDUsesHostname verifies that a blank ID is
// accepted when SMD can adapt one from the hostname or FQDN.
func TestPostRedfishEndpoints_BlankIDUsesHostname(t *testing.T) {
	sc, srv := newTestSMD(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	defer srv.Close()

	rfes := RedfishEndpointSlice{RedfishEndpoints: []csm.RedfishEndpoint{{Hostname: "x0c0s0b0"}, {FQDN: "x0c0s1b0.mgmt.example.com"}}}
	if results := sc.PostRedfishEndpoints(context.Background(), rfes, "tok"); results.HasErrors() {
		t.Errorf("PostRedfishEndpoints() errors = %v, want none", results.Errors())
	}
}

// TestRedfishEndpointEffectiveID verifies the order SMD adapts a blank ID in.
func TestRedfishEndpointEffectiveID(t *testing.T) {
	tests := []struct {
		rfe  csm.RedfishEndpoint
		want string
	}{
		{csm.RedfishEndpoint{ID: "x0c0s0b0", Hostname: "x0c0s1b0", FQDN: "x0c0s2b0.example.com"}, "x0c0s0b0"},
		{csm.RedfishEndpoint{Hostname: "x0c0s1b0", FQDN: "x0c0s2b0.example.com"}, "x0c0s1b0"},
		{csm.RedfishEndpoint{FQDN: "x0c0s2b0.example.com"}, "x0c0s2b0"},
		{csm.RedfishEndpoint{FQDN: "x0c0s2b0"}, "x0c0s2b0"},
		{csm.RedfishEndpoint{}, ""},
	}
	for _, tc := range tests {
		if got := RedfishEndpointEffectiveID(tc.rfe); got != tc.want {
			t.Errorf("RedfishEndpointEffectiveID(%+v) = %q, want %q", tc.rfe, got, tc.want)
		}
	}
}

// TestIterativeDeletes_InvalidID verifies that each iterative delete reports
// an ID that is blank or is not a single path segment as that item's error,
// wrapping client.InvalidArgumentError, without sending a request for it,
// while still deleting the valid IDs.
func TestIterativeDeletes_InvalidID(t *testing.T) {
	ctx := context.Background()
	cases := []struct {
		name string
		call func(sc *SMDClient) (client.BatchResult[client.HTTPEnvelope], error)
	}{
		{"components", func(sc *SMDClient) (client.BatchResult[client.HTTPEnvelope], error) {
			return sc.DeleteComponents(ctx, "tok", "", "x0c0s0b0n0", "x0/.."), nil
		}},
		{"rfe", func(sc *SMDClient) (client.BatchResult[client.HTTPEnvelope], error) {
			return sc.DeleteRedfishEndpoints(ctx, "tok", "", "x0c0s0b0", "."), nil
		}},
		{"iface", func(sc *SMDClient) (client.BatchResult[client.HTTPEnvelope], error) {
			return sc.DeleteEthernetInterfaces(ctx, "tok", "", "decafc0ffee", ".."), nil
		}},
		{"compendpoints", func(sc *SMDClient) (client.BatchResult[client.HTTPEnvelope], error) {
			return sc.DeleteComponentEndpoints(ctx, "tok", "", "x0c0s0b0n0", "a/b"), nil
		}},
		{"groups", func(sc *SMDClient) (client.BatchResult[client.HTTPEnvelope], error) {
			return sc.DeleteGroups(ctx, "tok", "", "compute", " "), nil
		}},
		{"groupmembers", func(sc *SMDClient) (client.BatchResult[client.HTTPEnvelope], error) {
			return sc.DeleteGroupMembers(ctx, "tok", "compute", "", "x0c0s0b0n0", "x0/..")
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var requests atomic.Int32
			sc, srv := newTestSMD(t, func(w http.ResponseWriter, r *http.Request) {
				requests.Add(1)
				w.WriteHeader(http.StatusOK)
			})
			defer srv.Close()

			results, err := tc.call(sc)
			if err != nil {
				t.Fatalf("operation-wide error = %v, want nil", err)
			}
			if len(results) != 3 {
				t.Fatalf("results length = %d, want 3", len(results))
			}
			for _, i := range []int{0, 2} {
				if !errors.Is(results[i].Err, client.InvalidArgumentError) {
					t.Errorf("results[%d].Err = %v, want it to wrap client.InvalidArgumentError", i, results[i].Err)
				}
			}
			if results[1].Err != nil {
				t.Errorf("results[1].Err = %v, want nil for the valid ID", results[1].Err)
			}
			if n := requests.Load(); n != 1 {
				t.Errorf("requests = %d, want exactly one, for the valid ID", n)
			}
		})
	}
}

// TestDeleteGroupMembers_InvalidGroupLabel verifies that DeleteGroupMembers
// rejects a group label that is blank or is not a single path segment with an
// operation-wide error wrapping client.InvalidArgumentError, without sending a
// request.
func TestDeleteGroupMembers_InvalidGroupLabel(t *testing.T) {
	for _, label := range []string{"", "..", "compute/x"} {
		var requests atomic.Int32
		sc, srv := newTestSMD(t, func(w http.ResponseWriter, r *http.Request) { requests.Add(1) })

		_, err := sc.DeleteGroupMembers(context.Background(), "tok", label, "x0c0s0b0n0")
		srv.Close()
		if !errors.Is(err, client.InvalidArgumentError) {
			t.Errorf("DeleteGroupMembers(%q) error = %v, want it to wrap client.InvalidArgumentError", label, err)
		}
		if requests.Load() != 0 {
			t.Errorf("DeleteGroupMembers(%q) sent a request", label)
		}
	}
}

// newTestClient builds an SMDClient pointed at srv.
func newTestClient(t *testing.T, srv *httptest.Server) *SMDClient {
	t.Helper()
	c, err := NewClient(srv.URL, client.WithInsecure(true))
	if err != nil {
		t.Fatalf("failed to create SMD client: %v", err)
	}
	return c
}

// TestPostGroupMembers_Guards verifies the empty-group and empty-members guard
// clauses.
func TestPostGroupMembers_Guards(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()
	c := newTestClient(t, srv)

	if _, err := c.PostGroupMembers(context.Background(), "tok", ""); err == nil {
		t.Error("PostGroupMembers with empty group = nil, want error")
	}
	if _, err := c.PostGroupMembers(context.Background(), "tok", "compute"); err == nil {
		t.Error("PostGroupMembers with no members = nil, want error")
	}
}

// TestGetStatus_UnknownComponent verifies that GetStatus rejects an unknown
// component and accepts "" and "all".
func TestGetStatus_UnknownComponent(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()
	c := newTestClient(t, srv)

	if _, err := c.GetStatus(context.Background(), "bogus"); err == nil {
		t.Error("GetStatus(bogus) = nil, want error")
	}
	// "" and "all" are valid and route to the ready/values endpoints.
	if _, err := c.GetStatus(context.Background(), ""); err != nil {
		t.Errorf("GetStatus(\"\") = %v, want nil", err)
	}
	if _, err := c.GetStatus(context.Background(), "all"); err != nil {
		t.Errorf("GetStatus(all) = %v, want nil", err)
	}
}

// TestGetComponentsXnameNid_HTTPError verifies that GetComponentsXname and
// GetComponentsNid return an error for an unsuccessful response.
func TestGetComponentsXnameNid_HTTPError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "boom", http.StatusInternalServerError)
	}))
	defer srv.Close()
	c := newTestClient(t, srv)

	if _, err := c.GetComponentsXname(context.Background(), "x0c0s0b0n0", "tok"); err == nil {
		t.Error("GetComponentsXname error arm = nil, want error")
	}
	if _, err := c.GetComponentsNid(context.Background(), 1, "tok"); err == nil {
		t.Error("GetComponentsNid error arm = nil, want error")
	}
}

// TestPutGroupMembers_Guards verifies the empty-group and empty-members guards.
func TestPutGroupMembers_Guards(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()
	c := newTestClient(t, srv)

	if _, err := c.PutGroupMembers(context.Background(), "tok", ""); err == nil {
		t.Error("PutGroupMembers with empty group = nil, want error")
	}
	if _, err := c.PutGroupMembers(context.Background(), "tok", "compute"); err == nil {
		t.Error("PutGroupMembers with no members = nil, want error")
	}
}

// TestDeleteAllHelpers_HTTPError verifies that each delete-all helper returns
// an error for an unsuccessful response.
func TestDeleteAllHelpers_HTTPError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "boom", http.StatusInternalServerError)
	}))
	defer srv.Close()
	c := newTestClient(t, srv)

	if _, err := c.DeleteComponentsAll(context.Background(), "tok"); err == nil {
		t.Error("DeleteComponentsAll error arm = nil, want error")
	}
	if _, err := c.DeleteRedfishEndpointsAll(context.Background(), "tok"); err == nil {
		t.Error("DeleteRedfishEndpointsAll error arm = nil, want error")
	}
	if _, err := c.DeleteEthernetInterfacesAll(context.Background(), "tok"); err == nil {
		t.Error("DeleteEthernetInterfacesAll error arm = nil, want error")
	}
	if _, err := c.DeleteComponentEndpointsAll(context.Background(), "tok"); err == nil {
		t.Error("DeleteComponentEndpointsAll error arm = nil, want error")
	}
}

// TestSMDWrappers_HTTPError verifies that the SMD wrappers no other test
// checks this way (GetGroupMembership, PostComponents, and
// PatchComponentsNID) surface a non-2XX response as an error wrapping
// client.UnsuccessfulHTTPError.
func TestSMDWrappers_HTTPError(t *testing.T) {
	tests := []struct {
		name string
		call func(*SMDClient) error
	}{
		{name: "membership", call: func(c *SMDClient) error {
			_, err := c.GetGroupMembership(context.Background(), "id=x0", "tok")
			return err
		}},
		{name: "post components", call: func(c *SMDClient) error {
			_, err := c.PostComponents(context.Background(), ComponentSlice{}, "tok")
			return err
		}},
		{name: "patch component nid", call: func(c *SMDClient) error {
			_, err := c.PatchComponentsNID(context.Background(), ComponentSlice{Components: []Component{{ID: "x0", NID: 7}}}, "tok")
			return err
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c, srv := newTestSMD(t, func(w http.ResponseWriter, r *http.Request) {
				http.Error(w, "boom", http.StatusBadGateway)
			})
			defer srv.Close()
			err := tt.call(c)
			if !errors.Is(err, client.UnsuccessfulHTTPError) {
				t.Fatalf("call error = %v, want UnsuccessfulHTTPError", err)
			}
		})
	}
}

// TestSMD_MalformedPathGuards verifies that the SMD client methods that build a
// path from an ID or label reject one that makes a malformed URL, without
// sending a request.
func TestSMD_MalformedPathGuards(t *testing.T) {
	c, srv := newTestSMD(t, func(w http.ResponseWriter, r *http.Request) {
		t.Fatalf("unexpected request: %s", r.URL.Path)
	})
	defer srv.Close()

	tests := []struct {
		name string
		call func() error
	}{
		{name: "get interface", call: func() error { _, err := c.GetEthernetInterfaceByID(context.Background(), "%zz", "", false); return err }},
		{name: "get interface IPs", call: func() error { _, err := c.GetEthernetInterfaceByID(context.Background(), "%zz", "", true); return err }},
		{name: "get group members", call: func() error { _, err := c.GetGroupMembers(context.Background(), "%zz", ""); return err }},
		{name: "put component", call: func() error {
			return c.PutComponents(context.Background(), ComponentSlice{Components: []Component{{ID: "%zz"}}}, "")[0].Err
		}},
		{name: "put rfe", call: func() error {
			return c.PutRedfishEndpoints(context.Background(), RedfishEndpointSlice{RedfishEndpoints: []csm.RedfishEndpoint{{ID: "%zz"}}}, "")[0].Err
		}},
		{name: "put rfe v2", call: func() error {
			return c.PutRedfishEndpointsV2(context.Background(), RedfishEndpointSliceV2{RedfishEndpoints: []RedfishEndpointV2{{RedfishEndpoint: csm.RedfishEndpoint{ID: "%zz"}}}}, "")[0].Err
		}},
		{name: "patch interface", call: func() error {
			return c.PatchEthernetInterfaces(context.Background(), []EthernetInterface{{ID: "%zz"}}, "")[0].Err
		}},
		{name: "patch group", call: func() error { return c.PatchGroups(context.Background(), []Group{{Label: "%zz"}}, "")[0].Err }},
		{name: "patch group fields", call: func() error {
			return c.PatchGroupFields(context.Background(), []GroupPatch{{Label: "%zz"}}, "")[0].Err
		}},
		{name: "delete component", call: func() error { return c.DeleteComponents(context.Background(), "", "%zz")[0].Err }},
		{name: "delete rfe", call: func() error { return c.DeleteRedfishEndpoints(context.Background(), "", "%zz")[0].Err }},
		{name: "delete interface", call: func() error { return c.DeleteEthernetInterfaces(context.Background(), "", "%zz")[0].Err }},
		{name: "delete component endpoint", call: func() error { return c.DeleteComponentEndpoints(context.Background(), "", "%zz")[0].Err }},
		{name: "delete group", call: func() error { return c.DeleteGroups(context.Background(), "", "%zz")[0].Err }},
		{name: "delete group member", call: func() error {
			results, err := c.DeleteGroupMembers(context.Background(), "", "%zz", "x0")
			if err != nil {
				return err
			}
			return results[0].Err
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := tt.call(); err == nil {
				t.Fatal("call returned nil error for malformed path")
			}
		})
	}
}
