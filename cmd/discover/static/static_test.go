// SPDX-FileCopyrightText: © 2026 OpenCHAMI a Series of LF Projects, LLC
//
// SPDX-License-Identifier: MIT

package static

// static_test.go covers the pure helper functions extracted from the static
// discovery command: buildGroupList (group assembly and deduplication),
// upsertOnConflict, and discoverStaticDeprecatedFormat (legacy input
// detection).

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/rs/zerolog"

	"github.com/spf13/cobra"

	"github.com/openchami/ochami/internal/cli"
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

// fakeGroupSMD answers the group requests updateGroup sends: a PATCH of the
// group, a GET of its members and a POST of each new member. It records each
// request as "METHOD path body".
type fakeGroupSMD struct {
	mu       sync.Mutex
	members  string // JSON body returned for the members GET
	requests []string
	// onPost, when set, answers a member POST instead of 201 Created.
	onPost func(w http.ResponseWriter, r *http.Request, body string)
}

func (f *fakeGroupSMD) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	f.mu.Lock()
	f.requests = append(f.requests, strings.TrimSpace(r.Method+" "+r.URL.Path+" "+string(body)))
	f.mu.Unlock()

	switch {
	case r.Method == http.MethodPatch:
		w.WriteHeader(http.StatusNoContent)
	case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/members"):
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, f.members)
	case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/members"):
		if f.onPost != nil {
			f.onPost(w, r, string(body))
			return
		}
		w.WriteHeader(http.StatusCreated)
	default:
		w.WriteHeader(http.StatusBadRequest)
	}
}

func newGroup(label string, members ...string) smd.Group {
	g := smd.Group{Label: label, Description: "The " + label + " group"}
	g.Members.IDs = members
	return g
}

// TestUpdateGroup_AddsMissingMembers verifies that updating an existing group
// adds the members SMD's group PATCH ignores, and only the ones the group
// doesn't have yet (issue #257).
func TestUpdateGroup_AddsMissingMembers(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		group    smd.Group
		members  string
		wantPost []string
	}{
		{
			name:     "empty group gets every member",
			group:    newGroup("compute", "x1c0s0b0n0", "x1c0s0b0n1"),
			members:  `{"ids":[]}`,
			wantPost: []string{`{"id":"x1c0s0b0n0"}`, `{"id":"x1c0s0b0n1"}`},
		},
		{
			name:     "existing members are not posted again",
			group:    newGroup("compute", "x1c0s0b0n0", "x1c0s0b0n1"),
			members:  `{"ids":["x1c0s0b0n0","x9c0s0b0n0"]}`,
			wantPost: []string{`{"id":"x1c0s0b0n1"}`},
		},
		{
			name:     "nothing to add",
			group:    newGroup("compute", "x1c0s0b0n0"),
			members:  `{"ids":["x1c0s0b0n0"]}`,
			wantPost: nil,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			fake := &fakeGroupSMD{members: tt.members}
			srv := httptest.NewServer(fake)
			defer srv.Close()
			sc, err := smd.NewClient(srv.URL)
			if err != nil {
				t.Fatalf("NewClient: %v", err)
			}

			result := updateGroup(context.Background(), zerolog.Nop(), sc, tt.group, "")
			if result.Err != nil {
				t.Fatalf("updateGroup: %v", result.Err)
			}

			var posted []string
			for _, req := range fake.requests {
				if rest, ok := strings.CutPrefix(req, "POST "); ok {
					if !strings.Contains(rest, "/groups/compute/members ") {
						t.Errorf("member POST to unexpected path: %s", req)
					}
					posted = append(posted, rest[strings.Index(rest, " ")+1:])
				}
			}
			slices.Sort(posted)
			if strings.Join(posted, "|") != strings.Join(tt.wantPost, "|") {
				t.Errorf("posted members %v, want %v (requests: %v)", posted, tt.wantPost, fake.requests)
			}
			if !strings.HasPrefix(fake.requests[0], "PATCH ") {
				t.Errorf("first request %q, want the group PATCH", fake.requests[0])
			}
		})
	}
}

// TestUpdateGroup_KeepsEveryMemberError verifies that a failed member POST
// does not hide the others: each failure is kept in the returned error, and an
// interruption in the batch is still reported as one.
func TestUpdateGroup_KeepsEveryMemberError(t *testing.T) {
	t.Parallel()

	t.Run("every failed member is kept", func(t *testing.T) {
		t.Parallel()

		fake := &fakeGroupSMD{
			members: `{"ids":[]}`,
			onPost: func(w http.ResponseWriter, _ *http.Request, _ string) {
				w.WriteHeader(http.StatusInternalServerError)
			},
		}
		srv := httptest.NewServer(fake)
		defer srv.Close()
		sc, err := smd.NewClient(srv.URL)
		if err != nil {
			t.Fatalf("NewClient: %v", err)
		}

		result := updateGroup(context.Background(), zerolog.Nop(), sc, newGroup("compute", "x1c0s0b0n0", "x1c0s0b0n1"), "")
		if result.Err == nil {
			t.Fatal("updateGroup succeeded, want the member errors")
		}
		var multi interface{ Unwrap() []error }
		if !errors.As(result.Err, &multi) || len(multi.Unwrap()) != 2 {
			t.Fatalf("got %v, want both member errors", result.Err)
		}
		if !errors.Is(result.Err, client.UnsuccessfulHTTPError) {
			t.Errorf("got %v, want an unsuccessful HTTP error", result.Err)
		}
		if code := cli.ExitCode(result.Err); code != cli.CodeHTTP {
			t.Errorf("exit code %d (%s), want %d (%s)", code, cli.CodeName(code), cli.CodeHTTP, cli.CodeName(cli.CodeHTTP))
		}
	})

	t.Run("an interruption after a failed member is reported", func(t *testing.T) {
		t.Parallel()

		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		firstDone := make(chan struct{})
		fake := &fakeGroupSMD{
			members: `{"ids":[]}`,
			onPost: func(w http.ResponseWriter, r *http.Request, body string) {
				if strings.Contains(body, "x1c0s0b0n0") {
					w.WriteHeader(http.StatusInternalServerError)
					close(firstDone)
					return
				}
				// The second member is still in flight when the user interrupts.
				<-firstDone
				time.Sleep(50 * time.Millisecond)
				cancel()
				<-r.Context().Done()
			},
		}
		srv := httptest.NewServer(fake)
		defer srv.Close()
		sc, err := smd.NewClient(srv.URL)
		if err != nil {
			t.Fatalf("NewClient: %v", err)
		}

		result := updateGroup(ctx, zerolog.Nop(), sc, newGroup("compute", "x1c0s0b0n0", "x1c0s0b0n1"), "")
		if !errors.Is(result.Err, context.Canceled) {
			t.Errorf("got %v, want the interruption to be reported", result.Err)
		}
	})
}
