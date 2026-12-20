// SPDX-FileCopyrightText: © 2024-2025 Triad National Security, LLC. All rights reserved.
// SPDX-FileCopyrightText: © 2025 OpenCHAMI a Series of LF Projects, LLC
//
// SPDX-License-Identifier: MIT

package smd

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"slices"
	"strings"

	"github.com/openchami/schemas/schemas"
	"github.com/openchami/schemas/schemas/csm"

	"github.com/openchami/ochami/pkg/client"
)

// SMDClient is an OchamiClient that has its BasePath set configured to the one
// that BSS uses.
type SMDClient struct {
	*client.OchamiClient
}

const (
	serviceNameSMD = "SMD"

	SMDRelpathService            = "/service"
	SMDRelpathComponents         = "/State/Components"
	SMDRelpathEthernetInterfaces = "/Inventory/EthernetInterfaces"
	SMDRelpathRedfishEndpoints   = "/Inventory/RedfishEndpoints"
	SMDRelpathComponentEndpoints = "/Inventory/ComponentEndpoints"
	SMDRelpathGroups             = "/groups"
	SMDRelpathMemberships        = "/memberships"

	SMDSubpathBulkNID = "BulkNID"
	SMDSubpathMembers = "members"
)

// Component is a minimal subset of SMD's Component struct that contains only
// what is necessary for sending a valid Component request to SMD.
type Component struct {
	ID      string `json:"ID" yaml:"ID"`
	Type    string `json:"Type" yaml:"Type"`
	State   string `json:"State,omitempty" yaml:"State,omitempty"`
	Enabled bool   `json:"Enabled,omitempty" yaml:"Enabled,omitempty"`
	Role    string `json:"Role,omitempty" yaml:"Role,omitempty"`
	Arch    string `json:"Arch,omitempty" yaml:"Arch,omitempty"`
	NID     int64  `json:"NID,omitempty" yaml:"NID,omitempty"`
}

// ComponentSlice is a convenience data structure to make marshalling Component
// requests easier.
type ComponentSlice struct {
	Components []Component `json:"Components" yaml:"Components"`
}

// EthernetInterface is a minimal subset of SMD's EthernetInterface struct that
// contains only what is necessary for sending a valid EthernetInterface request
// to SMD.
type EthernetInterface struct {
	ID          string       `json:"ID" yaml:"ID"`
	ComponentID string       `json:"ComponentID" yaml:"ComponentID"`
	Type        string       `json:"Type" yaml:"Type"`
	Description string       `json:"Description" yaml:"Description"`
	MACAddress  string       `json:"MACAddress" yaml:"MACAddress"`
	IPAddresses []EthernetIP `json:"IPAddresses" yaml:"IPAddresses"`
}

// EffectiveID returns the ID that identifies ei in SMD: its ID, or an ID adapted
// from its MAC address if its ID is blank.
func (ei EthernetInterface) EffectiveID() string {
	if ei.ID != "" {
		return ei.ID
	}
	id := strings.ToLower(ei.MACAddress)
	id = strings.ReplaceAll(id, ":", "")
	id = strings.ReplaceAll(id, "-", "")
	id = strings.ReplaceAll(id, "_", "")
	return id
}

// RedfishEndpointEffectiveID returns the ID that identifies rfe in SMD when it
// is created: its ID or, if that is blank, its hostname or the host portion of
// its FQDN, which is how SMD adapts a blank ID.
func RedfishEndpointEffectiveID(rfe csm.RedfishEndpoint) string {
	if rfe.ID != "" {
		return rfe.ID
	}
	if rfe.Hostname != "" {
		return rfe.Hostname
	}
	host, _, _ := strings.Cut(rfe.FQDN, ".")
	return host
}

type EthernetIP struct {
	IPAddress string `json:"IPAddress" yaml:"IPAddress"`
	Network   string `json:"Network" yaml:"Network"`
}

// RedfishEndpointSlice is a convenience data structure to make marshalling
// RedfishEndpoint requests easier.
type RedfishEndpointSlice struct {
	RedfishEndpoints []csm.RedfishEndpoint `json:"RedfishEndpoints" yaml:"RedfishEndpoints"`
}

// RedfishEndpointSliceV2 is a convenience data structure to make marshalling
// RedfishEndpointV2 requests easier.
type RedfishEndpointSliceV2 struct {
	RedfishEndpoints []RedfishEndpointV2 `json:"RedfishEndpoints" yaml:"RedfishEndpoints"`
}

// RedfishEndpointV2 holds the redfish endpoint data read from/into SMD using
// schema v2. This schema supports dynamic creation of Components,
// ComponentEndpoints, and EthernetInterfaces from the Systems and Managers
// contained in this struct.
type RedfishEndpointV2 struct {
	csm.RedfishEndpoint
	SchemaVersion int       `json:"SchemaVersion" yaml:"SchemaVersion"`
	Systems       []System  `json:"Systems" yaml:"Systems"`
	Managers      []Manager `json:"Managers" yaml:"Managers"`
}

// System represents data that would be retrieved from BMC System data, except
// reduced to a minimum needed for discovery.
type System struct {
	URI                string                      `json:"uri" yaml:"uri"`
	UUID               string                      `json:"uuid" yaml:"uuid"`
	Name               string                      `json:"name" yaml:"name"`
	EthernetInterfaces []schemas.EthernetInterface `json:"ethernet_interfaces" yaml:"ethernet_interfaces"`
	Actions            []string                    `json:"actions" yaml:"actions"`
}

// Manager represents data that would be retrieved from BMC Manager data, except
// reduced to a minimum needed for discovery.
type Manager struct {
	System
	Description string `json:"description" yaml:"description"`
	Type        string `json:"type" yaml:"type"`
}

// Group represents the payload structure for SMD groups.
type Group struct {
	Label          string         `json:"label" yaml:"label"`
	Description    string         `json:"description" yaml:"description"`
	Tags           []string       `json:"tags,omitempty" yaml:"tags,omitempty"`
	ExclusiveGroup string         `json:"exclusiveGroup,omitempty" yaml:"exclusiveGroup,omitempty"`
	Members        GroupMemberIDs `json:"members,omitzero" yaml:"members,omitempty"`
}

// GroupMemberIDs represents the payload structure for SMD group member IDs.
type GroupMemberIDs struct {
	IDs []string `json:"ids,omitempty" yaml:"ids,omitempty"`
}

// GroupPatch represents the payload structure for updating some fields of an
// SMD group. Label names the group to update. SMD leaves a field unchanged if
// it is absent from the request and clears it if it is set to an empty value,
// so Description and Tags are pointers: nil leaves the field out, while a
// pointer to an empty value clears it.
type GroupPatch struct {
	Label       string    `json:"label" yaml:"label"`
	Description *string   `json:"description,omitempty" yaml:"description,omitempty"`
	Tags        *[]string `json:"tags,omitempty" yaml:"tags,omitempty"`
}

// GroupMembers represents the payload structure for SMD group membership for
// PUT requests. It consists of only the group label and list of group IDs.
type GroupMembers struct {
	Group string   `json:"group" yaml:"group"`
	IDs   []string `json:"ids" yaml:"ids"`
}

// NewClient takes a baseURI and returns a pointer to a new SMDClient. If an
// error occurred creating the embedded OchamiClient, it is returned. Behavior
// such as TLS verification and token redaction is configured via functional
// options (e.g. client.WithInsecure, client.WithShowToken).
func NewClient(baseURI string, opts ...client.Option) (*SMDClient, error) {
	oc, err := client.NewOchamiClient(serviceNameSMD, baseURI, opts...)
	if err != nil {
		return nil, fmt.Errorf("failed to create OchamiClient for %s: %w", serviceNameSMD, err)
	}
	sc := &SMDClient{
		OchamiClient: oc,
	}

	return sc, err
}

// GetStatus is a wrapper function around OchamiClient.GetData that takes an
// optional component and uses it to determine which subpath of the SMD /service
// endpoint to query. If empty, the /service/ready endpoint is queried.
// Otherwise:
//
//	"all" -> "/service/values"
func (sc *SMDClient) GetStatus(ctx context.Context, component string) (client.HTTPEnvelope, error) {
	var (
		henv              client.HTTPEnvelope
		err               error
		smdStatusEndpoint string
	)
	switch component {
	case "":
		smdStatusEndpoint, err = url.JoinPath(SMDRelpathService, "ready")
	case "all":
		smdStatusEndpoint, err = url.JoinPath(SMDRelpathService, "values")
	default:
		return henv, fmt.Errorf("GetStatus(): unknown status component: %s", component)
	}

	// Check that the JoinPath call was successful
	if err != nil {
		return henv, fmt.Errorf("GetStatus(): error creating SMD status endpoint: %w", err)
	}

	henv, err = sc.GetData(ctx, smdStatusEndpoint, "", nil)
	if err != nil {
		err = fmt.Errorf("GetStatus(): error getting SMD all status: %w", err)
	}

	return henv, err
}

// GetComponentsAll is a wrapper function around OchamiClient.GetData that queries
// /State/Components.
func (sc *SMDClient) GetComponentsAll(ctx context.Context) (client.HTTPEnvelope, error) {
	henv, err := sc.GetData(ctx, SMDRelpathComponents, "", nil)
	if err != nil {
		err = fmt.Errorf("GetComponentsAll(): error getting components: %w", err)
	}

	return henv, err
}

// GetComponentsXname is like GetComponentsAll except that it takes a token and
// queries /State/Components/{xname}.
//
// An ID that client.CheckPathSegment rejects (e.g. a blank one, which would
// otherwise address the whole collection) is an error, and no request is sent.
func (sc *SMDClient) GetComponentsXname(ctx context.Context, xname, token string) (client.HTTPEnvelope, error) {
	var henv client.HTTPEnvelope
	if err := client.CheckPathSegment("component ID", xname); err != nil {
		return henv, fmt.Errorf("GetComponentsXname(): %w", err)
	}
	finalEP := SMDRelpathComponents + "/" + xname
	headers := client.NewHTTPHeaders()
	if token != "" {
		_ = headers.SetAuthorization(token) //nolint:errcheck // headers was allocated above and cannot be nil
	}
	henv, err := sc.GetData(ctx, finalEP, "", headers)
	if err != nil {
		err = fmt.Errorf("GetComponentsXname(): error getting component for xname %q: %w", xname, err)
	}

	return henv, err
}

// GetComponentsNid is like GetComponentsAll except that it takes a token and
// queries /State/Components/ByNID/{nid}.
func (sc *SMDClient) GetComponentsNid(ctx context.Context, nid int32, token string) (client.HTTPEnvelope, error) {
	var henv client.HTTPEnvelope
	finalEP := SMDRelpathComponents + "/ByNID/" + fmt.Sprint(nid)
	headers := client.NewHTTPHeaders()
	if token != "" {
		_ = headers.SetAuthorization(token) //nolint:errcheck // headers was allocated above and cannot be nil
	}
	henv, err := sc.GetData(ctx, finalEP, "", headers)
	if err != nil {
		err = fmt.Errorf("GetComponentsNid(): error getting component for NID %d: %w", nid, err)
	}

	return henv, err
}

// GetRedfishEndpoints is a wrapper around OchamiClient.GetData that takes an
// optional query string (without the "?") and a token. It sets token as the
// authorization bearer in the headers and passes the query string and headers
// to OchamiClient.GetData, using the SMD RedfishEndpoints API endpoint.
func (sc *SMDClient) GetRedfishEndpoints(ctx context.Context, query, token string) (client.HTTPEnvelope, error) {
	var (
		henv    client.HTTPEnvelope
		headers *client.HTTPHeaders
		err     error
	)
	headers = client.NewHTTPHeaders()
	if token != "" {
		_ = headers.SetAuthorization(token) //nolint:errcheck // headers was allocated above and cannot be nil
	}
	henv, err = sc.GetData(ctx, SMDRelpathRedfishEndpoints, query, headers)
	if err != nil {
		err = fmt.Errorf("GetRedfishEndpoints(): error getting redfish endpoints: %w", err)
	}

	return henv, err
}

// GetEthernetInterfaces is a wrapper around OchamiClient.GetData that takes a
// query string and passes it to OchamiClient.GetData using SMD's ethernet
// interfaces endpoint.
func (sc *SMDClient) GetEthernetInterfaces(ctx context.Context, query string) (client.HTTPEnvelope, error) {
	henv, err := sc.GetData(ctx, SMDRelpathEthernetInterfaces, query, nil)
	if err != nil {
		err = fmt.Errorf("GetEthernetInterfaces(): error getting ethernet interfaces: %w", err)
	}

	return henv, err
}

// GetEthernetInterfaceByID is a wrapper around OchamiClient.GetData that takes
// an ethernet interface ID, token, and a flag indicating if the ethernet
// interface itself should be retrieved or a list of its IPs. It passes these to
// OchamiClient.GetData, setting the token as the authorization bearer in the
// request headers.
//
// An ID that client.CheckPathSegment rejects (e.g. a blank one, which would
// otherwise address the whole collection) is an error, and no request is sent.
func (sc *SMDClient) GetEthernetInterfaceByID(ctx context.Context, id, token string, getIPs bool) (client.HTTPEnvelope, error) {
	var (
		ep      string
		err     error
		henv    client.HTTPEnvelope
		headers *client.HTTPHeaders
	)
	if err = client.CheckPathSegment("ethernet interface ID", id); err != nil {
		return henv, fmt.Errorf("GetEthernetInterfacesByID(): %w", err)
	}
	headers = client.NewHTTPHeaders()
	if token != "" {
		_ = headers.SetAuthorization(token) //nolint:errcheck // headers was allocated above and cannot be nil
	}
	if getIPs {
		if ep, err = url.JoinPath(SMDRelpathEthernetInterfaces, id); err != nil {
			return henv, fmt.Errorf("GetEthernetInterfacesByID(): failed to join ethernet path (%s) with id (%s): %w", SMDRelpathEthernetInterfaces, id, err)
		}
		if ep, err = url.JoinPath(ep, "IPAddresses"); err != nil {
			return henv, fmt.Errorf("GetEthernetInterfacesByID(): failed to join endpoint %s with \"IPAddresses\": %w", ep, err)
		}
	} else {
		if ep, err = url.JoinPath(SMDRelpathEthernetInterfaces, id); err != nil {
			return henv, fmt.Errorf("GetEthernetInterfacesByID(): failed to join endpoint %s with id %q: %w", ep, id, err)
		}
	}
	henv, err = sc.GetData(ctx, ep, "", headers)
	if err != nil {
		err = fmt.Errorf("GetEthernetInterfacesByID(): failed to GET ethernet interfaces in SMD: %w", err)
	}

	return henv, err
}

// GetComponentEndpoints is similar to GetComponentEndpointsAll except that it
// iteratively calls OchamiClient.GetData on each xname passed. Each request
// has a corresponding aligned result containing its HTTP envelope and error.
//
// An ID that client.CheckPathSegment rejects (e.g. a blank one, which would
// otherwise address the whole collection) is reported as that item's error,
// and no request is sent for it.
func (sc *SMDClient) GetComponentEndpoints(ctx context.Context, token string, xnames ...string) client.BatchResult[client.HTTPEnvelope] {
	headers := client.NewHTTPHeaders()
	if token != "" {
		_ = headers.SetAuthorization(token) //nolint:errcheck // headers was allocated above and cannot be nil
	}
	return client.RunBatch(ctx, xnames, func(ctx context.Context, xname string) (client.HTTPEnvelope, error) {
		if err := client.CheckPathSegment("component endpoint ID", xname); err != nil {
			return client.HTTPEnvelope{}, fmt.Errorf("GetComponentEndpoints(): %w", err)
		}
		henv, err := sc.GetData(ctx, SMDRelpathComponentEndpoints+"/"+xname, "", headers)
		if err != nil {
			sc.Logger.Debug().Err(err).Msg("failed to get component endpoint")
			return henv, fmt.Errorf("GetComponentEndpoints(): failed to GET component endpoint from SMD: %w", err)
		}
		return henv, nil
	})
}

// GetComponentEndpointsAll is a wrapper function around OchamiClient.GetData
// that takes a token and puts it in the request headers as an authorization
// bearer, then sends a get to the SMD component endpoint API endpoint.
func (sc *SMDClient) GetComponentEndpointsAll(ctx context.Context, token string) (client.HTTPEnvelope, error) {
	var (
		err     error
		henv    client.HTTPEnvelope
		headers *client.HTTPHeaders
	)
	headers = client.NewHTTPHeaders()
	if token != "" {
		_ = headers.SetAuthorization(token) //nolint:errcheck // headers was allocated above and cannot be nil
	}
	henv, err = sc.GetData(ctx, SMDRelpathComponentEndpoints, "", headers)
	if err != nil {
		err = fmt.Errorf("GetComponentEndpointsAll(): error getting component endpoints: %w", err)
	}

	return henv, err
}

// GetGroups is a wrapper function around OchamiClient.GetData that takes a
// query string and token. It puts the token in the request headers as an
// authorization bearer, then sends a get to the SMD groups API endpoint with
// the query string, returning the response as an client.HTTPEnvelope and an
// error if one occurred.
func (sc *SMDClient) GetGroups(ctx context.Context, query, token string) (client.HTTPEnvelope, error) {
	var (
		henv    client.HTTPEnvelope
		headers *client.HTTPHeaders
		err     error
	)
	headers = client.NewHTTPHeaders()
	if token != "" {
		_ = headers.SetAuthorization(token) //nolint:errcheck // headers was allocated above and cannot be nil
	}
	henv, err = sc.GetData(ctx, SMDRelpathGroups, query, headers)
	if err != nil {
		err = fmt.Errorf("GetGroups(): error getting groups: %w", err)
	}

	return henv, err
}

// GetGroupMembers is a wrapper function around OchamiClient.GetData that takes
// a group name, which it passes to the GetData function using the SMD group
// membership endpoint. It also takes a token, which it puts into the headers as
// the authorization bearer.
func (sc *SMDClient) GetGroupMembers(ctx context.Context, group, token string) (client.HTTPEnvelope, error) {
	if err := client.CheckPathSegment("group label", group); err != nil {
		return client.HTTPEnvelope{}, fmt.Errorf("GetGroupMembers(): %w", err)
	}
	finalEP, err := url.JoinPath(SMDRelpathGroups, group, "members")
	if err != nil {
		return client.HTTPEnvelope{}, fmt.Errorf("GetGroupMembers(): failed to join group path (%s) with membership path for gorup %s: %w", SMDRelpathGroups, group, err)
	}
	headers := client.NewHTTPHeaders()
	if token != "" {
		_ = headers.SetAuthorization(token) //nolint:errcheck // headers was allocated above and cannot be nil
	}
	henv, err := sc.GetData(ctx, finalEP, "", headers)
	if err != nil {
		err = fmt.Errorf("GetGroupMembers(): error getting group members for group %s: %w", group, err)
	}

	return henv, err
}

// GetGroupMembership is a wrapper function around OchamiClient.GetData that takes
// a node name, which it passes to the GetData function using the SMD node
// membership endpoint. It also takes a token, which it puts into the headers as
// the authorization bearer.
func (sc *SMDClient) GetGroupMembership(ctx context.Context, qstr, token string) (client.HTTPEnvelope, error) {
	headers := client.NewHTTPHeaders()
	if token != "" {
		_ = headers.SetAuthorization(token) //nolint:errcheck // headers was allocated above and cannot be nil
	}
	henv, err := sc.GetData(ctx, SMDRelpathMemberships, qstr, headers)
	if err != nil {
		err = fmt.Errorf("GetGroupMembership(): error getting group memberships for query %s: %w", qstr, err)
	}

	return henv, err
}

// PostComponents is a wrapper function around OchamiClient.PostData that takes
// a ComponentSlice and a token, puts the token in the request headers as an
// authorization bearer, marshalls compSlice as JSON and sets it as the request
// body, then passes it to Ochami.PostData.
//
// An ID that client.CheckPathSegment rejects is an error, and no request is
// sent, since a component with such an ID could not be addressed later.
func (sc *SMDClient) PostComponents(ctx context.Context, compSlice ComponentSlice, token string) (client.HTTPEnvelope, error) {
	var (
		henv    client.HTTPEnvelope
		headers *client.HTTPHeaders
		body    client.HTTPBody
		err     error
	)
	for _, comp := range compSlice.Components {
		if err = client.CheckPathSegment("component ID", comp.ID); err != nil {
			return henv, fmt.Errorf("PostComponents(): %w", err)
		}
	}
	if body, err = json.Marshal(compSlice); err != nil {
		return henv, fmt.Errorf("PostComponents(): failed to marshal ComponentArray: %w", err)
	}
	headers = client.NewHTTPHeaders()
	if token != "" {
		_ = headers.SetAuthorization(token) //nolint:errcheck // headers was allocated above and cannot be nil
	}
	henv, err = sc.PostData(ctx, SMDRelpathComponents, "", headers, body)
	if err != nil {
		err = fmt.Errorf("PostComponents(): failed to POST component(s) to SMD: %w", err)
	}

	return henv, err
}

// PostRedfishEndpoints is a wrapper function around OchamiClient.PostData that
// takes a RedfishEndpointSlice and a token, puts the token in the request
// headers as an authorization bearer, and iteratively calls
// OchamiClient.PostData using each RedfishEndpoint in the slice.
func (sc *SMDClient) PostRedfishEndpoints(ctx context.Context, rfes RedfishEndpointSlice, token string) client.BatchResult[client.HTTPEnvelope] {
	headers := client.NewHTTPHeaders()
	if token != "" {
		_ = headers.SetAuthorization(token) //nolint:errcheck // headers was allocated above and cannot be nil
	}
	return client.RunBatch(ctx, rfes.RedfishEndpoints, func(ctx context.Context, rfe csm.RedfishEndpoint) (client.HTTPEnvelope, error) {
		if err := client.CheckPathSegment("redfish endpoint ID", RedfishEndpointEffectiveID(rfe)); err != nil {
			return client.HTTPEnvelope{}, fmt.Errorf("PostRedfishEndpoints(): %w", err)
		}
		body, err := json.Marshal(rfe)
		if err != nil {
			return client.HTTPEnvelope{}, fmt.Errorf("PostRedfishEndpoints(): failed to marshal RedfishEndpoint: %w", err)
		}
		henv, err := sc.PostData(ctx, SMDRelpathRedfishEndpoints, "", headers, body)
		if err != nil {
			return henv, fmt.Errorf("PostRedfishEndpoints(): failed to POST redfish endpoint to SMD: %w", err)
		}
		return henv, nil
	})
}

// PostRedfishEndpointsV2 behaves like PostRedfishEndpoints except that it works
// with a RedfishEndpointSliceV2.
func (sc *SMDClient) PostRedfishEndpointsV2(ctx context.Context, rfes RedfishEndpointSliceV2, token string) client.BatchResult[client.HTTPEnvelope] {
	headers := client.NewHTTPHeaders()
	if token != "" {
		_ = headers.SetAuthorization(token) //nolint:errcheck // headers was allocated above and cannot be nil
	}
	return client.RunBatch(ctx, rfes.RedfishEndpoints, func(ctx context.Context, rfe RedfishEndpointV2) (client.HTTPEnvelope, error) {
		if err := client.CheckPathSegment("redfish endpoint ID", RedfishEndpointEffectiveID(rfe.RedfishEndpoint)); err != nil {
			return client.HTTPEnvelope{}, fmt.Errorf("PostRedfishEndpointsV2(): %w", err)
		}
		body, err := json.Marshal(rfe)
		if err != nil {
			return client.HTTPEnvelope{}, fmt.Errorf("PostRedfishEndpointsV2(): failed to marshal RedfishEndpoint: %w", err)
		}
		henv, err := sc.PostData(ctx, SMDRelpathRedfishEndpoints, "", headers, body)
		if err != nil {
			return henv, fmt.Errorf("PostRedfishEndpointsV2(): failed to POST redfish endpoint to SMD: %w", err)
		}
		return henv, nil
	})
}

// PostEthernetInterfaces is a wrapper function around OchamiClient.PostData
// that takes a slice of EthernetInterfaces and a token, puts the token in the
// request headers as an authorization bearer, and iteratively calls
// OchamiClient.PostData using each EthernetInterface in the slice.
func (sc *SMDClient) PostEthernetInterfaces(ctx context.Context, eis []EthernetInterface, token string) client.BatchResult[client.HTTPEnvelope] {
	headers := client.NewHTTPHeaders()
	if token != "" {
		_ = headers.SetAuthorization(token) //nolint:errcheck // headers was allocated above and cannot be nil
	}
	return client.RunBatch(ctx, eis, func(ctx context.Context, ei EthernetInterface) (client.HTTPEnvelope, error) {
		if err := client.CheckPathSegment("ethernet interface ID", ei.EffectiveID()); err != nil {
			return client.HTTPEnvelope{}, fmt.Errorf("PostEthernetInterfaces(): %w", err)
		}
		body, err := json.Marshal(ei)
		if err != nil {
			return client.HTTPEnvelope{}, fmt.Errorf("PostEthernetInterfaces(): failed to marshal EthernetInterface: %w", err)
		}
		henv, err := sc.PostData(ctx, SMDRelpathEthernetInterfaces, "", headers, body)
		if err != nil {
			return henv, fmt.Errorf("PostEthernetInterfaces(): failed to POST ethernet interface(s) to SMD: %w", err)
		}
		return henv, nil
	})
}

// PostGroups is a wrapper function around OchamiClient.PostData that takes a
// Group slice and a token, puts the token in the request headers as an
// authorization bearer, and iteratively calls OchamiClient.PostData using each
// Group in the slice.
func (sc *SMDClient) PostGroups(ctx context.Context, groups []Group, token string) client.BatchResult[client.HTTPEnvelope] {
	headers := client.NewHTTPHeaders()
	if token != "" {
		_ = headers.SetAuthorization(token) //nolint:errcheck // headers was allocated above and cannot be nil
	}
	return client.RunBatch(ctx, groups, func(ctx context.Context, group Group) (client.HTTPEnvelope, error) {
		if err := client.CheckPathSegment("group label", group.Label); err != nil {
			return client.HTTPEnvelope{}, fmt.Errorf("PostGroups(): %w", err)
		}
		for _, member := range group.Members.IDs {
			if err := client.CheckPathSegment("group member", member); err != nil {
				return client.HTTPEnvelope{}, fmt.Errorf("PostGroups(): %w", err)
			}
		}
		body, err := json.Marshal(group)
		if err != nil {
			return client.HTTPEnvelope{}, fmt.Errorf("PostGroups(): failed to marshal Group: %w", err)
		}
		henv, err := sc.PostData(ctx, SMDRelpathGroups, "", headers, body)
		if err != nil {
			return henv, fmt.Errorf("PostGroups(): failed to POST group to SMD: %w", err)
		}
		return henv, nil
	})
}

// PostGroupMembers is a wrapper function around OchamiClient.PostData that
// takes a token, group name, and a list of one or more component IDs. It puts
// the token in the request headers as an authorization bearer, and iteratively
// calls OchamiClient.PostData for each member on the group.
func (sc *SMDClient) PostGroupMembers(ctx context.Context, token, group string, members ...string) (client.BatchResult[client.HTTPEnvelope], error) {
	if err := client.CheckPathSegment("group label", group); err != nil {
		return nil, fmt.Errorf("PostGroupMembers(): %w", err)
	}
	if len(members) == 0 {
		return nil, fmt.Errorf("PostGroupMembers(): %w: no new members specified to add to group", client.InvalidArgumentError)
	}
	headers := client.NewHTTPHeaders()
	if token != "" {
		_ = headers.SetAuthorization(token) //nolint:errcheck // headers was allocated above and cannot be nil
	}
	results := client.RunBatch(ctx, members, func(ctx context.Context, member string) (client.HTTPEnvelope, error) {
		if err := client.CheckPathSegment("group member", member); err != nil {
			return client.HTTPEnvelope{}, fmt.Errorf("PostGroupMembers(): %w", err)
		}
		groupPath, err := url.JoinPath(SMDRelpathGroups, group, "members")
		if err != nil {
			return client.HTTPEnvelope{}, fmt.Errorf("PostGroupMembers(): failed to join group path (%s) with group label (%s): %w", SMDRelpathGroups, group, err)
		}
		body, err := json.Marshal(map[string]string{"id": member})
		if err != nil {
			return client.HTTPEnvelope{}, fmt.Errorf("PostGroupMembers(): failed to marshal member id %s: %w", member, err)
		}
		henv, err := sc.PostData(ctx, groupPath, "", headers, body)
		if err != nil {
			return henv, fmt.Errorf("PostGroupMembers(): failed to POST member %s to group %s: %w", member, group, err)
		}
		return henv, nil
	})
	return results, nil
}

// PutComponents takes a ComponentSlice and a token and iteratively calls
// OchamiClient.PutData for each Component in the contained list. This is
// necessary because SMD only allows sending a PUT for a single Component using
// its ID in the endpoint path, forcing the client to send only a single
// Component per request. Each input has one aligned result.
func (sc *SMDClient) PutComponents(ctx context.Context, compSlice ComponentSlice, token string) client.BatchResult[client.HTTPEnvelope] {
	headers := client.NewHTTPHeaders()
	if token != "" {
		_ = headers.SetAuthorization(token) //nolint:errcheck // headers was allocated above and cannot be nil
	}
	return client.RunBatch(ctx, compSlice.Components, func(ctx context.Context, comp Component) (client.HTTPEnvelope, error) {
		if err := client.CheckPathSegment("component ID", comp.ID); err != nil {
			return client.HTTPEnvelope{}, fmt.Errorf("PutComponents(): %w", err)
		}
		xnamePath, err := url.JoinPath(SMDRelpathComponents, comp.ID)
		if err != nil {
			return client.HTTPEnvelope{}, fmt.Errorf("PutComponents(): failed join component path (%s) with xname (%s): %w", SMDRelpathComponents, comp.ID, err)
		}
		// SMD is weird and requires the PUT body to be a structure that
		// _contains_ the component, so we do that here.
		putComp := map[string]any{"Component": comp, "Force": true}
		body, marshalErr := json.Marshal(putComp)
		if marshalErr != nil {
			return client.HTTPEnvelope{}, fmt.Errorf("PutComponents(): failed to marshal component into JSON: %w", marshalErr)
		}
		henv, err := sc.PutData(ctx, xnamePath, "", headers, body)
		if err != nil {
			return henv, fmt.Errorf("PutComponents(): failed to PUT component %s in SMD: %w", comp.ID, err)
		}
		return henv, nil
	})
}

// PutRedfishEndpoints is a wrapper function around OchamiClient.PutData that
// takes a RedfishEndpointSlice and a token, puts the token in the request
// headers as an authorization bearer, and iteratively calls
// OchamiClient.PutData using each RedfishEndpoint in the slice.
func (sc *SMDClient) PutRedfishEndpoints(ctx context.Context, rfes RedfishEndpointSlice, token string) client.BatchResult[client.HTTPEnvelope] {
	headers := client.NewHTTPHeaders()
	if token != "" {
		_ = headers.SetAuthorization(token) //nolint:errcheck // headers was allocated above and cannot be nil
	}
	return client.RunBatch(ctx, rfes.RedfishEndpoints, func(ctx context.Context, rfe csm.RedfishEndpoint) (client.HTTPEnvelope, error) {
		if err := client.CheckPathSegment("redfish endpoint ID", rfe.ID); err != nil {
			return client.HTTPEnvelope{}, fmt.Errorf("PutRedfishEndpoints(): %w", err)
		}
		xnamePath, err := url.JoinPath(SMDRelpathRedfishEndpoints, rfe.ID)
		if err != nil {
			return client.HTTPEnvelope{}, fmt.Errorf("PutRedfishEndpoints(): failed to join redfish endpoint path (%s) with xname (%s): %w", SMDRelpathRedfishEndpoints, rfe.ID, err)
		}
		body, err := json.Marshal(rfe)
		if err != nil {
			return client.HTTPEnvelope{}, fmt.Errorf("PutRedfishEndpoints(): failed to marshal RedfishEndpoint: %w", err)
		}
		henv, err := sc.PutData(ctx, xnamePath, "", headers, body)
		if err != nil {
			return henv, fmt.Errorf("PutRedfishEndpoints(): failed to PUT redfish endpoint to SMD: %w", err)
		}
		return henv, nil
	})
}

// PutRedfishEndpointsV2 behaves like PutRedfishEndpoints except that it works
// with a RedfishEndpointSliceV2.
func (sc *SMDClient) PutRedfishEndpointsV2(ctx context.Context, rfes RedfishEndpointSliceV2, token string) client.BatchResult[client.HTTPEnvelope] {
	headers := client.NewHTTPHeaders()
	if token != "" {
		_ = headers.SetAuthorization(token) //nolint:errcheck // headers was allocated above and cannot be nil
	}
	return client.RunBatch(ctx, rfes.RedfishEndpoints, func(ctx context.Context, rfe RedfishEndpointV2) (client.HTTPEnvelope, error) {
		if err := client.CheckPathSegment("redfish endpoint ID", rfe.ID); err != nil {
			return client.HTTPEnvelope{}, fmt.Errorf("PutRedfishEndpointsV2(): %w", err)
		}
		xnamePath, err := url.JoinPath(SMDRelpathRedfishEndpoints, rfe.ID)
		if err != nil {
			return client.HTTPEnvelope{}, fmt.Errorf("PutRedfishEndpointsV2(): failed to join redfish endpoint path (%s) with xname (%s): %w", SMDRelpathRedfishEndpoints, rfe.ID, err)
		}
		body, err := json.Marshal(rfe)
		if err != nil {
			return client.HTTPEnvelope{}, fmt.Errorf("PutRedfishEndpointsV2(): failed to marshal RedfishEndpoint: %w", err)
		}
		henv, err := sc.PutData(ctx, xnamePath, "", headers, body)
		if err != nil {
			return henv, fmt.Errorf("PutRedfishEndpointsV2(): failed to PUT redfish endpoint to SMD: %w", err)
		}
		return henv, nil
	})
}

// PutGroupMembers is a wrapper function around OchamiClient.PutData that takes
// a token, group name, and a list of one or more component IDs. It puts the
// token in the request headers as an authorization bearer and calls
// OchamiClient.PutData on the SMD group members API endpoint with the group
// and member list.
func (sc *SMDClient) PutGroupMembers(ctx context.Context, token, group string, members ...string) (client.HTTPEnvelope, error) {
	var (
		henv    client.HTTPEnvelope
		headers *client.HTTPHeaders
		body    client.HTTPBody
	)

	// Check that group and member list are non-empty
	if err := client.CheckPathSegment("group label", group); err != nil {
		return henv, fmt.Errorf("PutGroupMembers(): %w", err)
	}
	if len(members) == 0 {
		return henv, fmt.Errorf("PutGroupMembers(): %w: no members specified", client.InvalidArgumentError)
	}
	for _, member := range members {
		if err := client.CheckPathSegment("group member", member); err != nil {
			return henv, fmt.Errorf("PutGroupMembers(): %w", err)
		}
	}

	// Add token to headers
	headers = client.NewHTTPHeaders()
	if token != "" {
		_ = headers.SetAuthorization(token) //nolint:errcheck // headers was allocated above and cannot be nil
	}

	// Calculate endpoint path for group
	groupPath, err := url.JoinPath(SMDRelpathGroups, group, "members")
	if err != nil {
		return henv, fmt.Errorf("PutGroupMembers(): failed to join group path (%s) with group label (%s): %w", SMDRelpathGroups, group, err)
	}

	// Send request and return response
	g := GroupMembers{
		Group: group,
		IDs:   members,
	}
	if body, err = json.Marshal(g); err != nil {
		return henv, fmt.Errorf("PutGroupMembers(): failed to marshal group data: %w", err)
	}
	henv, err = sc.PutData(ctx, groupPath, "", headers, body)
	if err != nil {
		err = fmt.Errorf("PutGroupMembers(): failed to PUT members to group %s: %w", group, err)
	}

	return henv, err
}

// PatchComponentsNID is a wrapper function around OchamiClient.PatchData that
// takes a slice of Components and a token. It doesn't read any data fields
// within each Component except ID (xname) and NID, and for each Component, all
// fields except these are blanked. These modified components are then passed
// with the token to OchamiClient.PatchData to SMD's BulkNID endpoint to update
// the NIDs of the Components.
func (sc *SMDClient) PatchComponentsNID(ctx context.Context, comps ComponentSlice, token string) (client.HTTPEnvelope, error) {
	// Set token in request headers
	headers := client.NewHTTPHeaders()
	if token != "" {
		_ = headers.SetAuthorization(token) //nolint:errcheck // headers was allocated above and cannot be nil
	}

	// Create base path
	nidPath, err := url.JoinPath(SMDRelpathComponents, SMDSubpathBulkNID)
	if err != nil {
		return client.HTTPEnvelope{}, fmt.Errorf("PatchComponentsNID(): failed to join component path (%s) with BulkNID path (%s): %w", SMDRelpathComponents, SMDSubpathBulkNID, err)
	}

	// Blank out all except ID and NID fields from Components
	compsStripped := ComponentSlice{}
	for _, comp := range comps.Components {
		compsStripped.Components = append(compsStripped.Components, Component{
			ID:  comp.ID,
			NID: comp.NID,
		})
	}

	// Create request body
	body, err := json.Marshal(compsStripped)
	if err != nil {
		return client.HTTPEnvelope{}, fmt.Errorf("PatchComponentsNID(): failed to marshal stripped components: %w", err)
	}

	// Send request
	henv, err := sc.PatchData(ctx, nidPath, "", headers, body)
	if err != nil {
		err = fmt.Errorf("PatchComponentsNID(): failed to PATCH stripped components in SMD: %w", err)
	}

	return henv, err
}

// PatchEthernetInterfaces is a wrapper function around OchamiClient.PatchData
// that takes a slice of EthernetInterfaces and a token, puts the token in the
// request headers as an authorization bearer, and iteratively calls
// OchamiClient.PatchData using each EthernetInterface in the slice.
func (sc *SMDClient) PatchEthernetInterfaces(ctx context.Context, eis []EthernetInterface, token string) client.BatchResult[client.HTTPEnvelope] {
	headers := client.NewHTTPHeaders()
	if token != "" {
		_ = headers.SetAuthorization(token) //nolint:errcheck // headers was allocated above and cannot be nil
	}
	return client.RunBatch(ctx, eis, func(ctx context.Context, ei EthernetInterface) (client.HTTPEnvelope, error) {
		if ei.ID == "" {
			if ei.MACAddress != "" {
				sc.Logger.Warn().Msgf("PatchEthernetInterfaces(): ID for ethernet interface is blank, attempting to adapt from MAC address (%s)", ei.MACAddress)
				ei.ID = ei.EffectiveID()
			} else {
				return client.HTTPEnvelope{}, fmt.Errorf("PatchEthernetInterfaces(): %w: unable to patch ethernet interface with both blank ID and blank MAC address", client.InvalidArgumentError)
			}
		}
		if err := client.CheckPathSegment("ethernet interface ID", ei.ID); err != nil {
			return client.HTTPEnvelope{}, fmt.Errorf("PatchEthernetInterfaces(): %w", err)
		}
		eiPath, err := url.JoinPath(SMDRelpathEthernetInterfaces, ei.ID)
		if err != nil {
			return client.HTTPEnvelope{}, fmt.Errorf("PatchEthernetInterfaces(): failed to join ethernet interface path (%s) with ethernet interface ID (%s): %w", SMDRelpathEthernetInterfaces, ei.ID, err)
		}
		body, err := json.Marshal(ei)
		if err != nil {
			return client.HTTPEnvelope{}, fmt.Errorf("PatchEthernetInterfaces(): failed to marshal EthernetInterface: %w", err)
		}
		henv, err := sc.PatchData(ctx, eiPath, "", headers, body)
		if err != nil {
			return henv, fmt.Errorf("PatchEthernetInterfaces(): failed to PATCH ethernet interface(s) to SMD: %w", err)
		}
		return henv, nil
	})
}

// PatchGroups is a wrapper function around OchamiClient.PatchData that takes a
// Group slice and a token, puts token in the request headers as an
// authorization bearer, and for each group:
//   - Sends PATCH /groups/<label> with description and tags (members excluded)
//   - Queries existing members via GetGroupMembers
//   - Computes missing members (configured but not existing)
//   - Calls PostGroupMembers to add only the missing members
//
// The SMD API does not support members in the PATCH request body, so members
// are managed separately. Existing members are preserved and only missing
// members from the configured list are added via PostGroupMembers.
func (sc *SMDClient) PatchGroups(ctx context.Context, groups []Group, token string) client.BatchResult[client.HTTPEnvelope] {
	headers := client.NewHTTPHeaders()
	if token != "" {
		_ = headers.SetAuthorization(token) //nolint:errcheck // headers was allocated above and cannot be nil
	}
	return client.RunBatch(ctx, groups, func(ctx context.Context, group Group) (client.HTTPEnvelope, error) {
		if err := client.CheckPathSegment("group label", group.Label); err != nil {
			return client.HTTPEnvelope{}, fmt.Errorf("PatchGroups(): %w", err)
		}
		groupPath, err := url.JoinPath(SMDRelpathGroups, group.Label)
		if err != nil {
			return client.HTTPEnvelope{}, fmt.Errorf("PatchGroups(): failed to join group path (%s) with group label (%s): %w", SMDRelpathGroups, group.Label, err)
		}
		// Save configured members and set to nil so PATCH doesn't include them
		configuredMembers := group.Members.IDs
		group.Members = GroupMemberIDs{}
		body, err := json.Marshal(group)
		if err != nil {
			return client.HTTPEnvelope{}, fmt.Errorf("PatchGroups(): failed to marshal Group: %w", err)
		}
		henv, err := sc.PatchData(ctx, groupPath, "", headers, body)
		if err != nil {
			return henv, fmt.Errorf("PatchGroups(): failed to PATCH group %s in SMD: %w", group.Label, err)
		}
		// Query existing members using GetGroupMembers
		henvMembers, err := sc.GetGroupMembers(ctx, group.Label, token)
		if err != nil {
			return henv, fmt.Errorf("PatchGroups(): failed to GET existing members for group %s in SMD: %w", group.Label, err)
		}
		// Parse existing members from response
		var existingMembers GroupMembers
		if err := json.Unmarshal(henvMembers.Body, &existingMembers); err != nil {
			return henv, fmt.Errorf("PatchGroups(): failed to unmarshal existing members for group %s: %w", group.Label, err)
		}
		// Compute missing members (configured but not existing)
		missingMembers := make([]string, 0)
		for _, id := range configuredMembers {
			if !slices.Contains(existingMembers.IDs, id) {
				missingMembers = append(missingMembers, id)
			}
		}
		// Add only missing members via PostGroupMembers
		if len(missingMembers) > 0 {
			_, err = sc.PostGroupMembers(ctx, token, group.Label, missingMembers...)
			if err != nil {
				return henv, fmt.Errorf("PatchGroups(): failed to POST missing members for group %s in SMD: %w", group.Label, err)
			}
		}
		return henv, nil
	})
}

// PatchGroupFields is like PatchGroups, except that it takes GroupPatch
// values and sends only their description and tags, leaving out the nil ones,
// so that SMD changes only the fields that are set.
func (sc *SMDClient) PatchGroupFields(ctx context.Context, patches []GroupPatch, token string) client.BatchResult[client.HTTPEnvelope] {
	headers := client.NewHTTPHeaders()
	if token != "" {
		_ = headers.SetAuthorization(token) //nolint:errcheck // headers was allocated above and cannot be nil
	}
	return client.RunBatch(ctx, patches, func(ctx context.Context, patch GroupPatch) (client.HTTPEnvelope, error) {
		if err := client.CheckPathSegment("group label", patch.Label); err != nil {
			return client.HTTPEnvelope{}, fmt.Errorf("PatchGroupFields(): %w", err)
		}
		groupPath, err := url.JoinPath(SMDRelpathGroups, patch.Label)
		if err != nil {
			return client.HTTPEnvelope{}, fmt.Errorf("PatchGroupFields(): failed to join group path (%s) with group label (%s): %w", SMDRelpathGroups, patch.Label, err)
		}
		// The label is in the path, so the body carries only the fields
		body, err := json.Marshal(struct {
			Description *string   `json:"description,omitempty"`
			Tags        *[]string `json:"tags,omitempty"`
		}{patch.Description, patch.Tags})
		if err != nil {
			return client.HTTPEnvelope{}, fmt.Errorf("PatchGroupFields(): failed to marshal GroupPatch: %w", err)
		}
		henv, err := sc.PatchData(ctx, groupPath, "", headers, body)
		if err != nil {
			return henv, fmt.Errorf("PatchGroupFields(): failed to PATCH group %s in SMD: %w", patch.Label, err)
		}
		return henv, nil
	})
}

// DeleteComponents takes a token and xnames and iteratively calls
// OchamiClient.DeleteData for each xname. This is necessary because SMD only
// allows deleting one xname at a time. Each input has one aligned result.
// The request body is always nil: xnames is only ever used to build each
// per-ID DELETE path, never sent as a body.
//
// An ID that client.CheckPathSegment rejects (e.g. a blank one, which would
// otherwise address the whole collection) is reported as that item's error,
// and no request is sent for it.
func (sc *SMDClient) DeleteComponents(ctx context.Context, token string, xnames ...string) client.BatchResult[client.HTTPEnvelope] {
	headers := client.NewHTTPHeaders()
	if token != "" {
		_ = headers.SetAuthorization(token) //nolint:errcheck // headers was allocated above and cannot be nil
	}
	return client.RunBatch(ctx, xnames, func(ctx context.Context, xname string) (client.HTTPEnvelope, error) {
		if err := client.CheckPathSegment("component ID", xname); err != nil {
			return client.HTTPEnvelope{}, fmt.Errorf("DeleteComponents(): %w", err)
		}
		xnamePath, err := url.JoinPath(SMDRelpathComponents, xname)
		if err != nil {
			return client.HTTPEnvelope{}, fmt.Errorf("DeleteComponents(): failed join component path (%s) with xname (%s): %w", SMDRelpathComponents, xname, err)
		}
		henv, err := sc.DeleteData(ctx, xnamePath, "", headers, nil)
		if err != nil {
			return henv, fmt.Errorf("DeleteComponents(): failed to DELETE component %s in SMD: %w", xname, err)
		}
		return henv, nil
	})
}

// DeleteComponentsAll is a wrapper function around OchamiClient.DeleteData that
// takes a token, puts it in the request headers as an authorization bearer, and
// sends it in a DELETE request to the SMD components endpoint. This should
// delete all components SMD knows about if the token is authorized.
func (sc *SMDClient) DeleteComponentsAll(ctx context.Context, token string) (client.HTTPEnvelope, error) {
	var (
		henv    client.HTTPEnvelope
		headers *client.HTTPHeaders
		err     error
	)

	headers = client.NewHTTPHeaders()
	if token != "" {
		_ = headers.SetAuthorization(token) //nolint:errcheck // headers was allocated above and cannot be nil
	}
	henv, err = sc.DeleteData(ctx, SMDRelpathComponents, "", headers, nil)
	if err != nil {
		err = fmt.Errorf("DeleteComponentsAll(): failed to DELETE component(s) to SMD: %w", err)
	}

	return henv, err
}

// DeleteRedfishEndpoints takes a token and xnames and iteratively calls
// OchamiClient.DeleteData for each xname. This is necessary because SMD only
// allows deleting one xname at a time. Each input has one aligned result.
// The request body is always nil: xnames is only ever used to build each
// per-ID DELETE path, never sent as a body.
//
// An ID that client.CheckPathSegment rejects (e.g. a blank one, which would
// otherwise address the whole collection) is reported as that item's error,
// and no request is sent for it.
func (sc *SMDClient) DeleteRedfishEndpoints(ctx context.Context, token string, xnames ...string) client.BatchResult[client.HTTPEnvelope] {
	headers := client.NewHTTPHeaders()
	if token != "" {
		_ = headers.SetAuthorization(token) //nolint:errcheck // headers was allocated above and cannot be nil
	}
	return client.RunBatch(ctx, xnames, func(ctx context.Context, xname string) (client.HTTPEnvelope, error) {
		if err := client.CheckPathSegment("redfish endpoint ID", xname); err != nil {
			return client.HTTPEnvelope{}, fmt.Errorf("DeleteRedfishEndpoints(): %w", err)
		}
		xnamePath, err := url.JoinPath(SMDRelpathRedfishEndpoints, xname)
		if err != nil {
			return client.HTTPEnvelope{}, fmt.Errorf("DeleteRedfishEndpoints(): failed join redfish endpoint path (%s) with xname (%s): %w", SMDRelpathRedfishEndpoints, xname, err)
		}
		henv, err := sc.DeleteData(ctx, xnamePath, "", headers, nil)
		if err != nil {
			return henv, fmt.Errorf("DeleteRedfishEndpoints(): failed to DELETE redfish endpoint %s in SMD: %w", xname, err)
		}
		return henv, nil
	})
}

// DeleteRedfishEndpointsAll is a wrapper function around
// OchamiClient.DeleteData that takes a token, puts it in the request headers as
// an authorization bearer, and sends it in a DELETE request to the SMD redfish
// endpoints endpoint. This should delete all redfish endpoints SMD knows about
// if the token is authorized.
func (sc *SMDClient) DeleteRedfishEndpointsAll(ctx context.Context, token string) (client.HTTPEnvelope, error) {
	var (
		henv    client.HTTPEnvelope
		headers *client.HTTPHeaders
		err     error
	)

	headers = client.NewHTTPHeaders()
	if token != "" {
		_ = headers.SetAuthorization(token) //nolint:errcheck // headers was allocated above and cannot be nil
	}
	henv, err = sc.DeleteData(ctx, SMDRelpathRedfishEndpoints, "", headers, nil)
	if err != nil {
		err = fmt.Errorf("DeleteRedfishEndpointsAll(): failed to DELETE redfish endpoint(s) to SMD: %w", err)
	}

	return henv, err
}

// DeleteEthernetInterfaces takes a token and one or more ethernet interface
// IDs and iteratively calls OchamiClient.DeleteData for each ID. This is
// necessary because SMD only allows deleting one ethernet interface at a time.
// Each input has one aligned result. The request body is always nil: eIds is
// only ever used to build each per-ID DELETE path, never sent as a body.
// Each input has one aligned result.
//
// An ID that client.CheckPathSegment rejects (e.g. a blank one, which would
// otherwise address the whole collection) is reported as that item's error,
// and no request is sent for it.
func (sc *SMDClient) DeleteEthernetInterfaces(ctx context.Context, token string, eIds ...string) client.BatchResult[client.HTTPEnvelope] {
	headers := client.NewHTTPHeaders()
	if token != "" {
		_ = headers.SetAuthorization(token) //nolint:errcheck // headers was allocated above and cannot be nil
	}
	return client.RunBatch(ctx, eIds, func(ctx context.Context, eID string) (client.HTTPEnvelope, error) {
		if err := client.CheckPathSegment("ethernet interface ID", eID); err != nil {
			return client.HTTPEnvelope{}, fmt.Errorf("DeleteEthernetInterfaces(): %w", err)
		}
		eIdPath, err := url.JoinPath(SMDRelpathEthernetInterfaces, eID)
		if err != nil {
			return client.HTTPEnvelope{}, fmt.Errorf("DeleteEthernetInterfaces(): failed join ethernet interface path (%s) with ethernet interface %s: %w", SMDRelpathEthernetInterfaces, eID, err)
		}
		henv, err := sc.DeleteData(ctx, eIdPath, "", headers, nil)
		if err != nil {
			return henv, fmt.Errorf("DeleteEthernetInterfaces(): failed to DELETE ethernet interface %s in SMD: %w", eID, err)
		}
		return henv, nil
	})
}

// DeleteEthernetInterfacesAll is a wrapper function around
// OchamiClient.DeleteData that takes a token, puts it in the request headers as
// an authorization bearer, and sends it in a DELETE request to the SMD ethernet
// interfaces endpoint. This should delete all ethernet interfaces SMD knows
// about if the token is authorized.
func (sc *SMDClient) DeleteEthernetInterfacesAll(ctx context.Context, token string) (client.HTTPEnvelope, error) {
	var (
		henv    client.HTTPEnvelope
		headers *client.HTTPHeaders
		err     error
	)

	headers = client.NewHTTPHeaders()
	if token != "" {
		_ = headers.SetAuthorization(token) //nolint:errcheck // headers was allocated above and cannot be nil
	}
	henv, err = sc.DeleteData(ctx, SMDRelpathEthernetInterfaces, "", headers, nil)
	if err != nil {
		err = fmt.Errorf("DeleteEthernetInterfacesAll(): failed to DELETE ethernet interface(s) to SMD: %w", err)
	}

	return henv, err
}

// DeleteComponentEndpoints takes a token and one or more xnames and
// iteratively calls OchamiClient.DeleteData for each xname. This is necessary
// because SMD only allows deleting one component endpoint at a time. Each input
// has one aligned result. The request body is always nil: xnames is only ever
// used to build each per-ID DELETE path, never sent as a body.
// has one aligned result.
//
// An ID that client.CheckPathSegment rejects (e.g. a blank one, which would
// otherwise address the whole collection) is reported as that item's error,
// and no request is sent for it.
func (sc *SMDClient) DeleteComponentEndpoints(ctx context.Context, token string, xnames ...string) client.BatchResult[client.HTTPEnvelope] {
	headers := client.NewHTTPHeaders()
	if token != "" {
		_ = headers.SetAuthorization(token) //nolint:errcheck // headers was allocated above and cannot be nil
	}
	return client.RunBatch(ctx, xnames, func(ctx context.Context, xname string) (client.HTTPEnvelope, error) {
		if err := client.CheckPathSegment("component endpoint ID", xname); err != nil {
			return client.HTTPEnvelope{}, fmt.Errorf("DeleteComponentEndpoints(): %w", err)
		}
		finalEP, err := url.JoinPath(SMDRelpathComponentEndpoints, xname)
		if err != nil {
			return client.HTTPEnvelope{}, fmt.Errorf("DeleteComponentEndpoints(): failed join component endpoint path (%s) with xname %s: %w", SMDRelpathComponentEndpoints, xname, err)
		}
		henv, err := sc.DeleteData(ctx, finalEP, "", headers, nil)
		if err != nil {
			return henv, fmt.Errorf("DeleteComponentEndpoints(): failed to DELETE component endpoint %s in SMD: %w", xname, err)
		}
		return henv, nil
	})
}

// DeleteComponentEndpointsAll is a wrapper function around
// OchamiClient.DeleteData that takes a token, puts it in the request headers as
// an authorization bearer, and sends it in a DELETE request to the SMD
// component endpoints endpoint. This should delete all component endpoints SMD
// knows about if the token is authorized.
func (sc *SMDClient) DeleteComponentEndpointsAll(ctx context.Context, token string) (client.HTTPEnvelope, error) {
	var (
		henv    client.HTTPEnvelope
		headers *client.HTTPHeaders
		err     error
	)

	headers = client.NewHTTPHeaders()
	if token != "" {
		_ = headers.SetAuthorization(token) //nolint:errcheck // headers was allocated above and cannot be nil
	}
	henv, err = sc.DeleteData(ctx, SMDRelpathComponentEndpoints, "", headers, nil)
	if err != nil {
		err = fmt.Errorf("DeleteComponentEndpointsAll(): failed to DELETE component endpoint(s) to SMD: %w", err)
	}

	return henv, err
}

// DeleteGroups takes a token and one or more group labels and iteratively
// calls OchamiClient.DeleteData for each label. This is necessary because SMD
// only allows deleting one group at a time. Each input has one aligned result.
// The request body is always nil: groupLabels is only ever used to build each
// per-label DELETE path, never sent as a body.
//
// An ID that client.CheckPathSegment rejects (e.g. a blank one, which would
// otherwise address the whole collection) is reported as that item's error,
// and no request is sent for it.
func (sc *SMDClient) DeleteGroups(ctx context.Context, token string, groupLabels ...string) client.BatchResult[client.HTTPEnvelope] {
	headers := client.NewHTTPHeaders()
	if token != "" {
		_ = headers.SetAuthorization(token) //nolint:errcheck // headers was allocated above and cannot be nil
	}
	return client.RunBatch(ctx, groupLabels, func(ctx context.Context, label string) (client.HTTPEnvelope, error) {
		if err := client.CheckPathSegment("group label", label); err != nil {
			return client.HTTPEnvelope{}, fmt.Errorf("DeleteGroups(): %w", err)
		}
		labelPath, err := url.JoinPath(SMDRelpathGroups, label)
		if err != nil {
			return client.HTTPEnvelope{}, fmt.Errorf("DeleteGroups(): failed join group path (%s) with group label (%s): %w", SMDRelpathGroups, label, err)
		}
		henv, err := sc.DeleteData(ctx, labelPath, "", headers, nil)
		if err != nil {
			return henv, fmt.Errorf("DeleteGroups(): failed to DELETE group %s in SMD: %w", label, err)
		}
		return henv, nil
	})
}

// DeleteGroupMembers takes a token, group name, and one or more component IDs
// and iteratively calls OchamiClient.DeleteData for each member for the group.
// This is necessary because SMD only allows deleting one member at a time. Each
// input has one aligned result; operation-wide validation errors are returned
// separately.
//
// A group label that client.CheckPathSegment rejects is an operation-wide
// error, and no request is sent. A member ID that it rejects is reported as
// that item's error, and no request is sent for it.
func (sc *SMDClient) DeleteGroupMembers(ctx context.Context, token, group string, members ...string) (client.BatchResult[client.HTTPEnvelope], error) {
	if err := client.CheckPathSegment("group label", group); err != nil {
		return nil, fmt.Errorf("DeleteGroupMembers(): %w", err)
	}
	if len(members) == 0 {
		return nil, fmt.Errorf("DeleteGroupMembers(): %w: no members specified to delete from group", client.InvalidArgumentError)
	}
	headers := client.NewHTTPHeaders()
	if token != "" {
		_ = headers.SetAuthorization(token) //nolint:errcheck // headers was allocated above and cannot be nil
	}
	results := client.RunBatch(ctx, members, func(ctx context.Context, member string) (client.HTTPEnvelope, error) {
		if err := client.CheckPathSegment("group member", member); err != nil {
			return client.HTTPEnvelope{}, fmt.Errorf("DeleteGroupMembers(): %w", err)
		}
		memberPath, err := url.JoinPath(SMDRelpathGroups, group, "members", member)
		if err != nil {
			return client.HTTPEnvelope{}, fmt.Errorf("DeleteGroupMembers(): failed join group path (%s) with group %s and member %s: %w", SMDRelpathGroups, group, member, err)
		}
		henv, err := sc.DeleteData(ctx, memberPath, "", headers, nil)
		if err != nil {
			return henv, fmt.Errorf("DeleteGroupMembers(): failed to DELETE member %s from group %s in SMD: %w", member, group, err)
		}
		return henv, nil
	})
	return results, nil
}
