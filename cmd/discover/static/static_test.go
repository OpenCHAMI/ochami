// SPDX-FileCopyrightText: © 2026 OpenCHAMI a Series of LF Projects, LLC
//
// SPDX-License-Identifier: MIT

package static

// static_test.go covers the pure helper functions extracted from the static
// discovery command: buildGroupList (group assembly and deduplication),
// upsertOnConflict, and discoverStaticDeprecatedFormat (legacy input
// detection).

import (
	"bytes"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"testing"

	"github.com/openchami/schemas/schemas"
	"github.com/rs/zerolog"

	"github.com/spf13/cobra"

	"github.com/openchami/ochami/pkg/client"
	"github.com/openchami/ochami/pkg/client/smd"
)

// TestUpsertOnConflict verifies conflicts trigger updates while other outcomes
// are preserved.
func TestUpsertOnConflict(t *testing.T) {
	t.Parallel()

	conflict := fmt.Errorf("%w: conflict", client.UnsuccessfulHTTPError)
	wantUpdateErr := errors.New("update failed")
	updates := 0
	describes := 0
	errs := upsertOnConflict(zerolog.Nop(), []string{"create", "replace", "fail"},
		func(item string) string {
			describes++
			return item
		},
		func(item string) client.Result[client.HTTPEnvelope] {
			switch item {
			case "create":
				return client.Result[client.HTTPEnvelope]{Value: client.HTTPEnvelope{StatusCode: http.StatusCreated}}
			case "replace":
				return client.Result[client.HTTPEnvelope]{Value: client.HTTPEnvelope{StatusCode: http.StatusConflict}, Err: conflict}
			default:
				return client.Result[client.HTTPEnvelope]{Value: client.HTTPEnvelope{StatusCode: http.StatusBadRequest}, Err: fmt.Errorf("%w: bad request", client.UnsuccessfulHTTPError)}
			}
		},
		func(string) client.Result[client.HTTPEnvelope] {
			updates++
			return client.Result[client.HTTPEnvelope]{Err: wantUpdateErr}
		})
	if updates != 1 {
		t.Errorf("updates = %d, want 1", updates)
	}
	if describes != 1 {
		t.Errorf("describes = %d, want 1 (only called for the conflicting item)", describes)
	}
	if len(errs) != 2 || !errors.Is(errs[0], wantUpdateErr) || !errors.Is(errs[1], client.UnsuccessfulHTTPError) {
		t.Errorf("errors = %v, want update and create errors", errs)
	}
}

// unsuccessfulResult constructs a client result for an unsuccessful HTTP status.
func unsuccessfulResult(status int) client.Result[client.HTTPEnvelope] {
	return client.Result[client.HTTPEnvelope]{
		Value: client.HTTPEnvelope{StatusCode: status},
		Err:   fmt.Errorf("%w: status %d", client.UnsuccessfulHTTPError, status),
	}
}

// TestPatchOrPostOnNotFound verifies the update-first enrichment sequence,
// 404-only create fallback, and a final update after a concurrent-create conflict.
func TestPatchOrPostOnNotFound(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		patches     []client.Result[client.HTTPEnvelope]
		posts       []client.Result[client.HTTPEnvelope]
		wantPatches int
		wantPosts   int
		wantErrs    int
	}{
		{
			name:        "patch succeeds",
			patches:     []client.Result[client.HTTPEnvelope]{{Value: client.HTTPEnvelope{StatusCode: http.StatusOK}}},
			wantPatches: 1,
		},
		{
			name:        "not found posts compatibility record",
			patches:     []client.Result[client.HTTPEnvelope]{unsuccessfulResult(http.StatusNotFound)},
			posts:       []client.Result[client.HTTPEnvelope]{{Value: client.HTTPEnvelope{StatusCode: http.StatusCreated}}},
			wantPatches: 1,
			wantPosts:   1,
		},
		{
			name:        "post conflict retries patch",
			patches:     []client.Result[client.HTTPEnvelope]{unsuccessfulResult(http.StatusNotFound), {Value: client.HTTPEnvelope{StatusCode: http.StatusOK}}},
			posts:       []client.Result[client.HTTPEnvelope]{unsuccessfulResult(http.StatusConflict)},
			wantPatches: 2,
			wantPosts:   1,
		},
		{
			name:        "other patch failure is returned",
			patches:     []client.Result[client.HTTPEnvelope]{unsuccessfulResult(http.StatusInternalServerError)},
			wantPatches: 1,
			wantErrs:    1,
		},
		{
			name:        "post failure is returned",
			patches:     []client.Result[client.HTTPEnvelope]{unsuccessfulResult(http.StatusNotFound)},
			posts:       []client.Result[client.HTTPEnvelope]{unsuccessfulResult(http.StatusBadGateway)},
			wantPatches: 1,
			wantPosts:   1,
			wantErrs:    1,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			patchCalls, postCalls := 0, 0
			errs := patchOrPostOnNotFound(zerolog.Nop(), []string{"interface"},
				func(item string) string { return item },
				func(string) client.Result[client.HTTPEnvelope] {
					result := tc.patches[patchCalls]
					patchCalls++
					return result
				},
				func(string) client.Result[client.HTTPEnvelope] {
					result := tc.posts[postCalls]
					postCalls++
					return result
				})
			if patchCalls != tc.wantPatches || postCalls != tc.wantPosts {
				t.Errorf("calls = patch %d, post %d; want patch %d, post %d", patchCalls, postCalls, tc.wantPatches, tc.wantPosts)
			}
			if len(errs) != tc.wantErrs {
				t.Errorf("errors = %v, want %d errors", errs, tc.wantErrs)
			}
		})
	}
}

// TestInterfacesForSuccessfulRFEs verifies only interfaces belonging to
// RedfishEndpoints that completed successfully are selected for enrichment,
// and that the two-map (embedded vs eligible) approach produces the correct
// log messages: warn for unembedded, debug for embedded-but-failed-RFE.
func TestInterfacesForSuccessfulRFEs(t *testing.T) {
	t.Parallel()

	t.Run("basic gating", func(t *testing.T) {
		t.Parallel()
		rfes := []smd.RedfishEndpointV2{
			{Systems: []smd.System{{EthernetInterfaces: []schemas.EthernetInterface{{MAC: "de:ad:be:ef:00:00"}}}}},
			{Systems: []smd.System{{EthernetInterfaces: []schemas.EthernetInterface{{MAC: "de:ad:be:ef:00:01"}}}}},
		}
		results := client.BatchResult[client.HTTPEnvelope]{
			{Value: client.HTTPEnvelope{StatusCode: http.StatusCreated}},
			unsuccessfulResult(http.StatusInternalServerError),
		}
		ifaces := []smd.EthernetInterface{
			{MACAddress: "de:ad:be:ef:00:00"},
			{MACAddress: "de:ad:be:ef:00:01"},
		}

		got := interfacesForSuccessfulRFEs(zerolog.Nop(), rfes, results, ifaces)
		if len(got) != 1 || got[0].MACAddress != "de:ad:be:ef:00:00" {
			t.Errorf("interfacesForSuccessfulRFEs() = %v, want only first interface", got)
		}
	})

	t.Run("embedded but failed RFE logs debug not warn", func(t *testing.T) {
		t.Parallel()
		var buf bytes.Buffer
		logger := zerolog.New(&buf)

		rfes := []smd.RedfishEndpointV2{
			{Systems: []smd.System{{EthernetInterfaces: []schemas.EthernetInterface{{MAC: "aa:bb:cc:dd:ee:ff"}}}}},
		}
		results := client.BatchResult[client.HTTPEnvelope]{
			unsuccessfulResult(http.StatusConflict),
		}
		ifaces := []smd.EthernetInterface{
			{MACAddress: "aa:bb:cc:dd:ee:ff"},
		}

		got := interfacesForSuccessfulRFEs(logger, rfes, results, ifaces)
		if len(got) != 0 {
			t.Errorf("interfacesForSuccessfulRFEs() = %v, want empty", got)
		}
		logOutput := buf.String()
		if strings.Contains(logOutput, "not embedded") {
			t.Errorf("log should NOT say 'not embedded' for a failed-RFE interface, got: %s", logOutput)
		}
		if !strings.Contains(logOutput, "request that failed") {
			t.Errorf("log should say 'request that failed', got: %s", logOutput)
		}
	})

	t.Run("unembedded interface logs warn", func(t *testing.T) {
		t.Parallel()
		var buf bytes.Buffer
		logger := zerolog.New(&buf)

		rfes := []smd.RedfishEndpointV2{
			{Systems: []smd.System{{EthernetInterfaces: []schemas.EthernetInterface{{MAC: "aa:bb:cc:dd:ee:ff"}}}}},
		}
		results := client.BatchResult[client.HTTPEnvelope]{
			{Value: client.HTTPEnvelope{StatusCode: http.StatusCreated}},
		}
		ifaces := []smd.EthernetInterface{
			{MACAddress: "aa:bb:cc:dd:ee:ff"},
			{MACAddress: "11:22:33:44:55:66"},
		}

		got := interfacesForSuccessfulRFEs(logger, rfes, results, ifaces)
		if len(got) != 1 || got[0].MACAddress != "aa:bb:cc:dd:ee:ff" {
			t.Errorf("interfacesForSuccessfulRFEs() = %v, want only first interface", got)
		}
		logOutput := buf.String()
		if !strings.Contains(logOutput, "not embedded") {
			t.Errorf("log should say 'not embedded' for unembedded interface, got: %s", logOutput)
		}
	})
}

func groupByLabel(groups []smd.Group) map[string]smd.Group {
	m := make(map[string]smd.Group, len(groups))
	for _, g := range groups {
		m[g.Label] = g
	}
	return m
}

// TestBuildGroupList verifies discovered groups are normalized into SMD group
// payloads.
func TestBuildGroupList(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		nodes []nodeCommon
		// wantMembers maps group label -> sorted expected members.
		wantMembers map[string][]string
	}{
		{
			name:        "no nodes yields no groups",
			nodes:       nil,
			wantMembers: map[string][]string{},
		},
		{
			name: "single node single group",
			nodes: []nodeCommon{
				{Name: "n0", Xname: "x0", Groups: []string{"compute"}},
			},
			wantMembers: map[string][]string{
				"compute": {"x0"},
			},
		},
		{
			name: "multiple nodes shared group deduplicated per member",
			nodes: []nodeCommon{
				{Name: "n0", Xname: "x0", Groups: []string{"compute"}},
				{Name: "n1", Xname: "x1", Groups: []string{"compute", "slurm"}},
			},
			wantMembers: map[string][]string{
				"compute": {"x0", "x1"},
				"slurm":   {"x1"},
			},
		},
		{
			name: "deprecated group field merged with groups",
			nodes: []nodeCommon{
				{Name: "n0", Xname: "x0", Group: "legacy", Groups: []string{"compute"}},
			},
			wantMembers: map[string][]string{
				"legacy":  {"x0"},
				"compute": {"x0"},
			},
		},
		{
			name: "deprecated group with blank name still added",
			nodes: []nodeCommon{
				{Name: "", Xname: "x9", Group: "legacy"},
			},
			wantMembers: map[string][]string{
				"legacy": {"x9"},
			},
		},
	}

	for _, tt := range tests {
		tc := tt
		t.Run(tc.name, func(t *testing.T) {
			got := buildGroupList(zerolog.Nop(), tc.nodes)
			if len(got) != len(tc.wantMembers) {
				t.Fatalf("group count = %d, want %d (%v)", len(got), len(tc.wantMembers), got)
			}
			byLabel := groupByLabel(got)
			for label, wantMembers := range tc.wantMembers {
				g, ok := byLabel[label]
				if !ok {
					t.Errorf("missing group %q", label)
					continue
				}
				members := append([]string(nil), g.Members.IDs...)
				sort.Strings(members)
				sort.Strings(wantMembers)
				if len(members) != len(wantMembers) {
					t.Errorf("group %q members = %v, want %v", label, members, wantMembers)
					continue
				}
				for i := range members {
					if members[i] != wantMembers[i] {
						t.Errorf("group %q members = %v, want %v", label, members, wantMembers)
						break
					}
				}
			}
		})
	}
}

// TestDeprecatedFormat_Detection verifies legacy discovery input remains
// supported.
func TestDeprecatedFormat_Detection(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		data map[string][]map[string]any
		want bool
	}{
		{
			name: "no nodes",
			data: map[string][]map[string]any{},
			want: false,
		},
		{
			name: "new format node",
			data: map[string][]map[string]any{
				"nodes": {{"name": "n0", "xname": "x0"}},
			},
			want: false,
		},
		{
			name: "deprecated bmc_ip key",
			data: map[string][]map[string]any{
				"nodes": {{"name": "n0", "bmc_ip": "172.16.0.1"}},
			},
			want: true,
		},
		{
			name: "deprecated bmc_mac key",
			data: map[string][]map[string]any{
				"nodes": {{"name": "n0", "bmc_mac": "de:ca:fc:0f:ee:ee"}},
			},
			want: true,
		},
	}

	for _, tt := range tests {
		tc := tt
		t.Run(tc.name, func(t *testing.T) {
			cmd := &cobra.Command{}
			got := discoverStaticDeprecatedFormat(cmd, zerolog.Nop(), tc.data)
			if got != tc.want {
				t.Errorf("discoverStaticDeprecatedFormat = %v, want %v", got, tc.want)
			}
		})
	}
}
