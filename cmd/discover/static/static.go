// SPDX-FileCopyrightText: © 2024-2025 Triad National Security, LLC. All rights reserved.
// SPDX-FileCopyrightText: © 2025 OpenCHAMI a Series of LF Projects, LLC
//
// SPDX-License-Identifier: MIT

package static

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/rs/zerolog"
	"github.com/spf13/cobra"

	"github.com/openchami/ochami/internal/cli"
	"github.com/openchami/ochami/pkg/client"
	"github.com/openchami/ochami/pkg/client/smd"
	"github.com/openchami/ochami/pkg/config"
	"github.com/openchami/ochami/pkg/discover"

	smd_lib "github.com/openchami/ochami/internal/cli/smd"
)

// nodeCommon keeps basic node information that is common between the deprecated
// discovery format and the new format. It exists so that group-building logic
// does not have to be duplicated per format. Once the deprecated format is
// removed, the Group field can go away.
type nodeCommon struct {
	Name   string
	Xname  string
	Group  string
	Groups []string
}

// buildGroupList constructs the deduplicated list of SMD groups (with their
// members) from a slice of nodeCommon. It merges the deprecated per-node
// "group" field with the "groups" slice, deduplicating members. This is a pure
// function extracted from the static discovery command to make the
// group-assembly logic independently testable.
func buildGroupList(logger zerolog.Logger, nodesCommon []nodeCommon) []smd.Group {
	groupsToAdd := make(map[string]smd.Group)
	addToGroup := func(label, xname string) {
		if g, ok := groupsToAdd[label]; !ok {
			newGroup := smd.Group{
				Label:       label,
				Description: fmt.Sprintf("The %s group", label),
			}
			groupsToAdd[label] = discover.AddMemberToGroup(newGroup, xname)
		} else {
			groupsToAdd[label] = discover.AddMemberToGroup(g, xname)
		}
	}
	for _, node := range nodesCommon {
		// node.Group IS DEPRECATED IN FAVOR OF node.Groups. This block
		// should be deleted when node.Group is removed. For now, we merge
		// node.Group with node.Groups; since a map is used for
		// deduplication, this is trivial.
		if node.Group != "" {
			if len(strings.Trim(node.Name, " \t")) == 0 {
				logger.Warn().Msgf("node %s contains 'group', which is deprecated; use 'groups' instead", node.Xname)
			} else {
				logger.Warn().Msgf("node %s (%s) contains 'group', which is deprecated; use 'groups' instead", node.Xname, node.Name)
			}
			addToGroup(node.Group, node.Xname)
		}
		for _, group := range node.Groups {
			addToGroup(group, node.Xname)
		}
	}
	groupList := make([]smd.Group, len(groupsToAdd))
	var idx = 0
	for _, g := range groupsToAdd {
		groupList[idx] = g
		idx++
	}
	return groupList
}

// checkIDs returns a CodeUsage error for the first ID in the payload that
// cannot name a single SMD resource, so that discovery can reject its whole
// payload before sending any request. overwrite says that redfish endpoints may
// be sent with a PUT, whose path needs an actual ID. Otherwise they are only
// POSTed, where SMD adapts a blank ID.
func checkIDs(comps smd.ComponentSlice, rfes smd.RedfishEndpointSliceV2, ifaces []smd.EthernetInterface, groups []smd.Group, overwrite bool) error {
	compIDs := make([]string, 0, len(comps.Components))
	for _, comp := range comps.Components {
		compIDs = append(compIDs, comp.ID)
	}
	rfeIDs := make([]string, 0, len(rfes.RedfishEndpoints))
	for _, rfe := range rfes.RedfishEndpoints {
		if overwrite {
			rfeIDs = append(rfeIDs, rfe.ID)
		} else {
			rfeIDs = append(rfeIDs, smd.RedfishEndpointEffectiveID(rfe.RedfishEndpoint))
		}
	}
	ifaceIDs := make([]string, 0, len(ifaces))
	seen := make(map[string]int, len(ifaces))
	for i, iface := range ifaces {
		id := iface.EffectiveID()
		if first, duplicate := seen[id]; duplicate {
			return cli.Errorf(
				cli.CodeUsage,
				"invalid payload: duplicate ethernet interface ID %q (items %d and %d)",
				id, first+1, i+1,
			)
		}
		seen[id] = i
		ifaceIDs = append(ifaceIDs, id)
	}

	for _, selection := range []struct {
		what string
		ids  []string
	}{
		{"component ID", compIDs},
		{"redfish endpoint ID", rfeIDs},
		{"ethernet interface ID", ifaceIDs},
	} {
		if err := cli.CheckIDs(selection.what, selection.ids); err != nil {
			return cli.Errorf(cli.CodeUsage, "invalid payload: %w", err)
		}
	}
	if err := smd_lib.CheckGroups(groups); err != nil {
		return cli.Errorf(cli.CodeUsage, "invalid payload: %w", err)
	}
	return nil
}

// upsertOnConflictResults creates each item and updates it only when creation
// reports a conflict. It preserves one result for each input item.
func upsertOnConflictResults[T any](logger zerolog.Logger, items []T, describe func(T) string, create, update func(T) client.Result[client.HTTPEnvelope]) client.BatchResult[client.HTTPEnvelope] {
	results := make(client.BatchResult[client.HTTPEnvelope], len(items))
	for i, item := range items {
		result := create(item)
		if result.Err != nil && errors.Is(result.Err, client.UnsuccessfulHTTPError) && result.Value.StatusCode == 409 {
			logger.Info().Msgf("%s exists, attempting to update it", describe(item))
			result = update(item)
		}
		results[i] = result
	}
	return results
}

// upsertOnConflict creates each item and updates conflicting items, returning
// only the resulting errors.
func upsertOnConflict[T any](logger zerolog.Logger, items []T, describe func(T) string, create, update func(T) client.Result[client.HTTPEnvelope]) []error {
	return upsertOnConflictResults(logger, items, describe, create, update).Errors()
}

// patchOrPostOnNotFound updates objects which are expected to already exist.
// A 404 means the server did not create the object, so create it as a
// compatibility fallback. If another actor creates it between those requests,
// retry the update after the POST conflict.
func patchOrPostOnNotFound[T any](logger zerolog.Logger, items []T, describe func(T) string, patch, post func(T) client.Result[client.HTTPEnvelope]) []error {
	var errs []error
	for _, item := range items {
		result := patch(item)
		if result.Err != nil && errors.Is(result.Err, client.UnsuccessfulHTTPError) && result.Value.StatusCode == 404 {
			logger.Info().Msgf("%s was not created by redfish discovery, attempting to add it", describe(item))
			result = post(item)
			if result.Err != nil && errors.Is(result.Err, client.UnsuccessfulHTTPError) && result.Value.StatusCode == 409 {
				logger.Info().Msgf("%s was created concurrently, attempting to update it", describe(item))
				result = patch(item)
			}
		}
		if result.Err != nil {
			errs = append(errs, result.Err)
		}
	}
	return errs
}

// interfacesForSuccessfulRFEs returns the complete static-discovery interface
// records for Systems belonging to RedfishEndpoint requests that succeeded.
// V2 SMD discovery creates these records from the abbreviated System payload;
// the returned full records are then used to restore every IP/network mapping.
//
// Two maps distinguish why an interface is skipped:
//   - embedded: the interface's MAC appears in at least one RFE's Systems,
//     regardless of that RFE's outcome.
//   - eligible: the interface's MAC belongs to an RFE that succeeded.
//
// An interface absent from embedded is warned about (bad payload); one that is
// embedded but not eligible is logged at debug (its RFE failed).
func interfacesForSuccessfulRFEs(logger zerolog.Logger, rfes []smd.RedfishEndpointV2, results client.BatchResult[client.HTTPEnvelope], ifaces []smd.EthernetInterface) []smd.EthernetInterface {
	embedded := make(map[string]struct{})
	eligible := make(map[string]struct{})

	for i, rfe := range rfes {
		succeeded := i < len(results) && results[i].Err == nil

		for _, system := range rfe.Systems {
			for _, rfeIface := range system.EthernetInterfaces {
				id := smd.EthernetInterface{MACAddress: rfeIface.MAC}.EffectiveID()
				embedded[id] = struct{}{}
				if succeeded {
					eligible[id] = struct{}{}
				}
			}
		}
	}

	selected := make([]smd.EthernetInterface, 0, len(eligible))
	seen := make(map[string]struct{})
	for _, iface := range ifaces {
		id := iface.EffectiveID()
		if _, ok := embedded[id]; !ok {
			logger.Warn().Msgf("ethernet interface %s is not embedded in any V2 RedfishEndpoint system and will not be updated", id)
			continue
		}
		if _, ok := eligible[id]; !ok {
			logger.Debug().Msgf("ethernet interface %s belongs to a RedfishEndpoint request that failed and will not be updated", id)
			continue
		}
		if _, duplicate := seen[id]; duplicate {
			continue
		}
		seen[id] = struct{}{}
		selected = append(selected, iface)
	}
	return selected
}

// updateGroup updates a group that already exists in SMD. SMD's group PATCH
// changes only the description and tags and ignores members, so the members
// of group that the group doesn't have yet are then added with the group
// members API. Members the group already has, including ones not in group,
// are left as they are.
func updateGroup(ctx context.Context, logger zerolog.Logger, smdClient *smd.SMDClient, group smd.Group, token string) client.Result[client.HTTPEnvelope] {
	results := smdClient.PatchGroups(ctx, []smd.Group{group}, token)
	if len(results) != 1 {
		return client.Result[client.HTTPEnvelope]{Err: cli.Errorf(cli.CodeGeneric, "updating group returned %d results, want one", len(results))}
	}
	if results[0].Err != nil || len(group.Members.IDs) == 0 {
		return results[0]
	}

	henv, err := smdClient.GetGroupMembers(ctx, group.Label, token)
	if err != nil {
		return client.Result[client.HTTPEnvelope]{Value: henv, Err: err}
	}
	var current smd.GroupMembers
	if err := json.Unmarshal(henv.Body, &current); err != nil {
		return client.Result[client.HTTPEnvelope]{Value: henv, Err: fmt.Errorf("failed to read members of group %s: %w", group.Label, err)}
	}
	var missing []string
	for _, id := range group.Members.IDs {
		if !slices.Contains(current.IDs, id) {
			missing = append(missing, id)
		}
	}
	if len(missing) == 0 {
		return results[0]
	}

	memberResults, err := smdClient.PostGroupMembers(ctx, token, group.Label, missing...)
	if err != nil {
		return client.Result[client.HTTPEnvelope]{Err: err}
	}
	// Keep every member's error, not only the first: the batch can mix HTTP
	// failures with transport errors or an interruption, and the combined error
	// carries CodeMixed or the cancellation for the caller to report.
	if err := cli.AggregateItemErrors(logger, memberResults.Errors(), fmt.Sprintf("adding members to group %s", group.Label)); err != nil {
		return client.Result[client.HTTPEnvelope]{Value: results[0].Value, Err: err}
	}
	return results[0]
}

func NewCmd() *cobra.Command {
	discoveryVersion := discover.DiscoveryMethodV2

	// staticCmd represents the "discover static" command
	var staticCmd = &cobra.Command{
		Use:   "static [--overwrite] [-d (<data> | @<path>)] [-f <format>]",
		Args:  cobra.NoArgs,
		Short: "Populate SMD with data statically",
		Long: `Populate SMD using static data. This data can be passed with -d,
read from a file with -d @<path>, or read from standard input (with
-d @- or without -d). It takes no arguments. This "fake" discovery
data is read by ochami, which then interprets the data and figures
out which SMD data structures to create. This is meant to be a
reproduceable alternative to dynamic discovery as is done by
Magellan.

The format of the payload file is an array of node specifications.
In YAML, each node entry would look something like:

bmcs:
- xname: x1000c1s7b0
  mac: de:ca:fc:0f:ee:ee
  ip: 172.16.0.101
nodes:
- name: node01
  nid: 1
  xname: x1000c1s7b0n0
  bmc: x1000c1s7b0
  groups:
  - compute
  - slurm
  interfaces:
  - mac_addr: de:ad:be:ee:ee:f1
    ip_addrs:
    - name: internal
      ip_addr: 172.16.0.1
  - mac_addr: de:ad:be:ee:ee:f2
    ip_addrs:
    - name: external
      ip_addr: 10.15.3.100
  - mac_addr: 02:00:00:91:31:b3
    ip_addrs:
    - name: HSN
      ip_addr: 192.168.0.1

See ochami-discover(1) for more details.`,
		RunE: func(cmd *cobra.Command, args []string) error {
			// Get runtime from context (always available since cmd/root.go injects it)
			rt, err := cli.RuntimeFromCommand(cmd)
			if err != nil {
				return err
			}

			// Without a base URI, we cannot do anything
			smdBaseURI, err := rt.GetBaseURI(cmd, config.ServiceSMD)
			if err != nil {
				return cli.Errorf(cli.CodeConfig, "failed to get base URI for SMD: %w", err)
			}

			// This endpoint requires authentication, so a token is needed
			if err := rt.HandleToken(cmd); err != nil {
				return err
			}

			// Create client to make request to SMD
			smdClient, err := smd.NewClient(smdBaseURI, client.WithInsecure(rt.Insecure), client.WithShowToken(rt.ShowToken(cmd)), client.WithLogger(rt.Logger))
			if err != nil {
				return cli.Errorf(cli.CodeGeneric, "error creating new SMD client: %w", err)
			}

			// Check if a CA certificate was passed and load it into client if valid
			if err := rt.UseCACert(smdClient.OchamiClient); err != nil {
				return err
			}

			// Read --overwrite by value so that --overwrite=false counts as not
			// passed. Since the flag is registered as a bool on this command,
			// this GetBool call cannot fail, so its error is ignored
			overwrite, _ := cmd.Flags().GetBool("overwrite")
			if overwrite {
				rt.Logger.Warn().Msg("--overwrite passed; overwriting any existing data")
			}

			// Declare structures to send to SMD here so either discovery
			// format can be used to generate them.
			var (
				comps  smd.ComponentSlice
				rfes   smd.RedfishEndpointSliceV2
				ifaces []smd.EthernetInterface
			)

			// nodeCommon (package scope) keeps basic node information that
			// is common between the deprecated format and the new format for
			// discovery. It's here so that we don't have to duplicate loops
			// due to the differing formats. Once the deprecated format is
			// removed, this can go away.
			var nodesCommon []nodeCommon

			// Read data from file or stdin into map to determine which
			// discovery method to use.
			discoveryData := make(map[string]([]map[string]any))
			if cmd.Flag("data").Changed {
				if err := rt.HandlePayload(cmd, &discoveryData); err != nil {
					return err
				}
			} else {
				if err := rt.HandlePayloadStdin(cmd, &discoveryData); err != nil {
					return err
				}
			}
			useDeprecatedFormat := discoverStaticDeprecatedFormat(cmd, rt.Logger, discoveryData)
			var rawData []byte
			if useDeprecatedFormat {
				rt.Logger.Warn().Msg("using deprecated discovery format which will be removed in a future version")

				// Convert discovery data to struct
				rawData, err := json.Marshal(discoveryData)
				if err != nil {
					return cli.Errorf(cli.CodePayload, "unable to marshal discovery data to json: %w", err)
				}
				nodes := discover.NodeListDeprecated{}
				err = json.Unmarshal(rawData, &nodes)
				if err != nil {
					return cli.Errorf(cli.CodePayload, "unable to unmarshal discovery data from json: %w", err)
				}

				rt.Logger.Debug().Msgf("read %d nodes", len(nodes.Nodes))
				rt.Logger.Debug().Msgf("nodes: %s", nodes)

				// Add nodes to node list in common format
				for _, n := range nodes.Nodes {
					commonNode := nodeCommon{
						Name:   n.Name,
						Xname:  n.Xname,
						Group:  n.Group,
						Groups: n.Groups,
					}
					nodesCommon = append(nodesCommon, commonNode)
				}

				// Put together payload for different endpoints
				rt.Logger.Debug().Msg("generating redfish structures to send to SMD")
				comps, rfes, ifaces, err = discover.DiscoveryInfoV2Deprecated(smdBaseURI, nodes, discover.WithLogger(rt.Logger))
				if err != nil {
					return cli.Errorf(cli.CodePayload, "failed to construct structures to send to SMD: %w", err)
				}
				rt.Logger.Debug().Msgf("generated redfish structures: %v", rfes.RedfishEndpoints)
			} else {
				// Convert discovery data to struct
				rawData, err = json.Marshal(discoveryData)
				if err != nil {
					return cli.Errorf(cli.CodePayload, "unable to marshal discovery items to json: %w", err)
				}
				items := discover.DiscoveryItems{}
				err = json.Unmarshal(rawData, &items)
				if err != nil {
					return cli.Errorf(cli.CodePayload, "unable to unmarshal discovery items from json: %w", err)
				}

				rt.Logger.Debug().Msgf("read %d bmcs", len(items.BMCs))
				rt.Logger.Debug().Msgf("bmcs: %s", items.BMCs)
				rt.Logger.Debug().Msgf("read %d nodes", len(items.Nodes))
				rt.Logger.Debug().Msgf("nodes: %s", items.Nodes)

				// Add nodes to node list in common format
				for _, n := range items.Nodes {
					commonNode := nodeCommon{
						Name:   n.Name,
						Xname:  n.Xname,
						Groups: n.Groups,
					}
					nodesCommon = append(nodesCommon, commonNode)
				}

				// Put together payload for different endpoints
				rt.Logger.Debug().Msg("generating redfish structures to send to SMD")
				var err error
				comps, rfes, ifaces, err = discover.DiscoveryInfoV2(smdBaseURI, items, discover.WithLogger(rt.Logger))
				if err != nil {
					return cli.Errorf(cli.CodePayload, "failed to construct structures to send to SMD: %w", err)
				}
				rt.Logger.Debug().Msgf("generated redfish structures: %v", rfes.RedfishEndpoints)
			}

			// Put together list of groups to add and which components to
			// add to those groups.
			groupList := buildGroupList(rt.Logger, nodesCommon)

			// Reject the whole payload before sending any request. Both
			// discovery versions address EthernetInterfaces by their derived ID:
			// V1 creates them and V2 enriches SMD-created records with PATCH.
			if err := checkIDs(comps, rfes, ifaces, groupList, overwrite); err != nil {
				return err
			}

			// Send Component requests
			// NOTE: These are sent *before* the RedfishEndpoints so the
			// user-specified NIDs get used instead of the SMD-generated
			// ones. The NIDs generated by SMD assume starting at 1 and
			// increment up in the order added.
			var compErrors []error
			if overwrite {
				// Send a PUT if --overwrite specified to overwrite any existing components
				results := smdClient.PutComponents(cmd.Context(), comps, rt.Token)
				for _, err := range results.Errors() {
					if err != nil {
						if errors.Is(err, context.Canceled) {
							// Reported once for the whole command by CombineItemErrors.
							compErrors = append(compErrors, err)
							continue
						}
						var errMsg string
						if errors.Is(err, client.UnsuccessfulHTTPError) {
							errMsg = "SMD component request yielded unsuccessful HTTP response"
						} else {
							errMsg = "failed to add/overwrite component in SMD"
						}
						rt.Logger.Error().Err(err).Msg(errMsg)
						compErrors = append(compErrors, err)
					}
				}

				// The SMD Components API does not modify the NID for
				// PUTs. Thus, we explicitly do it with a PATCH to a
				// specific endpoint that does it.
				if _, err := smdClient.PatchComponentsNID(cmd.Context(), comps, rt.Token); err != nil {
					rt.Logger.Error().Err(err).Msg("failed to update NIDs for components in SMD")
					compErrors = append(compErrors, err)
				}
			} else {
				// Otherwise send a normal POST
				_, err = smdClient.PostComponents(cmd.Context(), comps, rt.Token)
				if err != nil {
					var errMsg string
					if errors.Is(err, client.UnsuccessfulHTTPError) {
						errMsg = "SMD component request yielded unsuccessful HTTP response"
					} else {
						errMsg = "failed to add components to SMD"
					}
					rt.Logger.Error().Err(err).Msg(errMsg)
					compErrors = append(compErrors, err)
				}
			}

			// Send RedfishEndpoint requests
			var (
				rfeErrors  []error
				rfeResults client.BatchResult[client.HTTPEnvelope]
			)
			if overwrite {
				// SMD's RedfishEndpoint API for PUT behaves more like
				// PATCH. In other words, the RedfishEndpoint must exist
				// _first_ before PUTting. This means that, to get
				// normal PUT behavior, we have to first try to POST,
				// then, if 409 is returned, try to PUT.
				rfeResults = upsertOnConflictResults(rt.Logger, rfes.RedfishEndpoints,
					func(rfe smd.RedfishEndpointV2) string {
						return fmt.Sprintf("redfish endpoint %s", rfe.ID)
					},
					func(rfe smd.RedfishEndpointV2) client.Result[client.HTTPEnvelope] {
						results := smdClient.PostRedfishEndpointsV2(cmd.Context(), smd.RedfishEndpointSliceV2{RedfishEndpoints: []smd.RedfishEndpointV2{rfe}}, rt.Token)
						if len(results) != 1 {
							return client.Result[client.HTTPEnvelope]{Err: cli.Errorf(cli.CodeGeneric, "posting redfish endpoint returned %d results, want one", len(results))}
						}
						return results[0]
					},
					func(rfe smd.RedfishEndpointV2) client.Result[client.HTTPEnvelope] {
						results := smdClient.PutRedfishEndpointsV2(cmd.Context(), smd.RedfishEndpointSliceV2{RedfishEndpoints: []smd.RedfishEndpointV2{rfe}}, rt.Token)
						if len(results) != 1 {
							return client.Result[client.HTTPEnvelope]{Err: cli.Errorf(cli.CodeGeneric, "updating redfish endpoint returned %d results, want one", len(results))}
						}
						return results[0]
					})
				for _, err := range rfeResults.Errors() {
					rt.Logger.Error().Err(err).Msg("failed to add or update redfish endpoint in SMD")
					rfeErrors = append(rfeErrors, err)
				}
			} else {
				// --overwrite was not passed, perform regular POST.
				rfeResults = smdClient.PostRedfishEndpointsV2(cmd.Context(), rfes, rt.Token)
				for _, err := range rfeResults.Errors() {
					if err != nil {
						if errors.Is(err, context.Canceled) {
							// Reported once for the whole command by CombineItemErrors.
							rfeErrors = append(rfeErrors, err)
							continue
						}
						var errMsg string
						if errors.Is(err, client.UnsuccessfulHTTPError) {
							errMsg = "SMD redfish endpoint request yielded unsuccessful HTTP response"
						} else {
							if overwrite {
								errMsg = "failed to add/overwrite redfish endpoint in SMD"
							} else {
								errMsg = "failed to add redfish endpoint to SMD"
							}
						}
						rt.Logger.Error().Err(err).Msg(errMsg)
						rfeErrors = append(rfeErrors, err)
					}
				}
			}

			// Send EthernetInterface requests. V1 creates records explicitly.
			// V2 has SMD create records while it processes RedfishEndpoints,
			// then PATCHes the complete IP/network list that the abbreviated
			// Redfish payload cannot carry.
			var (
				ifaceErrors []error
				ifaceErrs   []error
			)
			if discoveryVersion == discover.DiscoveryMethodV1 {
				if overwrite {
					ifaceErrs = upsertOnConflict(rt.Logger, ifaces,
						func(iface smd.EthernetInterface) string {
							return fmt.Sprintf("ethernet interface with MAC address %s", iface.MACAddress)
						},
						func(iface smd.EthernetInterface) client.Result[client.HTTPEnvelope] {
							results := smdClient.PostEthernetInterfaces(cmd.Context(), []smd.EthernetInterface{iface}, rt.Token)
							if len(results) != 1 {
								return client.Result[client.HTTPEnvelope]{Err: cli.Errorf(cli.CodeGeneric, "posting ethernet interface returned %d results, want one", len(results))}
							}
							return results[0]
						},
						func(iface smd.EthernetInterface) client.Result[client.HTTPEnvelope] {
							results := smdClient.PatchEthernetInterfaces(cmd.Context(), []smd.EthernetInterface{iface}, rt.Token)
							if len(results) != 1 {
								return client.Result[client.HTTPEnvelope]{Err: cli.Errorf(cli.CodeGeneric, "updating ethernet interface returned %d results, want one", len(results))}
							}
							return results[0]
						})
					for _, err := range ifaceErrs {
						rt.Logger.Error().Err(err).Msg("failed to add or update ethernet interface in SMD")
						ifaceErrors = append(ifaceErrors, err)
					}
				} else {
					// --overwrite was not passed, perform regular POST.
					ifaceErrs = smdClient.PostEthernetInterfaces(cmd.Context(), ifaces, rt.Token).Errors()
					for _, err := range ifaceErrs {
						if err != nil {
							if errors.Is(err, context.Canceled) {
								// Reported once for the whole command by CombineItemErrors.
								ifaceErrors = append(ifaceErrors, err)
								continue
							}
							var errMsg string
							if errors.Is(err, client.UnsuccessfulHTTPError) {
								errMsg = "SMD ethernet interface request yielded unsuccessful HTTP response"
							} else {
								errMsg = "failed to add ethernet interface to SMD"
							}
							rt.Logger.Error().Err(err).Msg(errMsg)
							ifaceErrors = append(ifaceErrors, err)
						}
					}
				}
			} else {
				v2Ifaces := interfacesForSuccessfulRFEs(rt.Logger, rfes.RedfishEndpoints, rfeResults, ifaces)
				ifaceErrs = patchOrPostOnNotFound(rt.Logger, v2Ifaces,
					func(iface smd.EthernetInterface) string {
						return fmt.Sprintf("ethernet interface with MAC address %s", iface.MACAddress)
					},
					func(iface smd.EthernetInterface) client.Result[client.HTTPEnvelope] {
						results := smdClient.PatchEthernetInterfaces(cmd.Context(), []smd.EthernetInterface{iface}, rt.Token)
						if len(results) != 1 {
							return client.Result[client.HTTPEnvelope]{Err: cli.Errorf(cli.CodeGeneric, "updating ethernet interface returned %d results, want one", len(results))}
						}
						return results[0]
					},
					func(iface smd.EthernetInterface) client.Result[client.HTTPEnvelope] {
						results := smdClient.PostEthernetInterfaces(cmd.Context(), []smd.EthernetInterface{iface}, rt.Token)
						if len(results) != 1 {
							return client.Result[client.HTTPEnvelope]{Err: cli.Errorf(cli.CodeGeneric, "posting ethernet interface returned %d results, want one", len(results))}
						}
						return results[0]
					})
				for _, err := range ifaceErrs {
					rt.Logger.Error().Err(err).Msg("failed to add or update ethernet interface in SMD")
					ifaceErrors = append(ifaceErrors, err)
				}
			}

			// Add groups and components to those groups
			var (
				groupErrors []error
				groupErrs   []error
			)
			if overwrite {
				groupErrs = upsertOnConflict(rt.Logger, groupList,
					func(group smd.Group) string {
						return fmt.Sprintf("group %s", group.Label)
					},
					func(group smd.Group) client.Result[client.HTTPEnvelope] {
						results := smdClient.PostGroups(cmd.Context(), []smd.Group{group}, rt.Token)
						if len(results) != 1 {
							return client.Result[client.HTTPEnvelope]{Err: cli.Errorf(cli.CodeGeneric, "posting group returned %d results, want one", len(results))}
						}
						return results[0]
					},
					func(group smd.Group) client.Result[client.HTTPEnvelope] {
						return updateGroup(cmd.Context(), rt.Logger, smdClient, group, rt.Token)
					})
				for _, err := range groupErrs {
					rt.Logger.Error().Err(err).Msg("failed to add or update group in SMD")
					groupErrors = append(groupErrors, err)
				}
			} else {
				groupErrs = smdClient.PostGroups(cmd.Context(), groupList, rt.Token).Errors()
				for _, err := range groupErrs {
					if err != nil {
						if errors.Is(err, context.Canceled) {
							// Reported once for the whole command by CombineItemErrors.
							groupErrors = append(groupErrors, err)
							continue
						}
						var errMsg string
						if errors.Is(err, client.UnsuccessfulHTTPError) {
							errMsg = "SMD groups request yielded unsuccessful HTTP response"
						} else {
							errMsg = "failed to add groups to SMD"
						}
						rt.Logger.Error().Err(err).Msg(errMsg)
						groupErrors = append(groupErrors, err)
					}
				}
			}

			// Notify user if any request errors occurred
			if len(compErrors) > 0 {
				rt.Logger.Warn().Msg("component requests completed with errors")
			}
			if len(rfeErrors) > 0 {
				rt.Logger.Warn().Msg("redfish endpoint requests completed with errors")
			}
			if len(ifaceErrors) > 0 {
				rt.Logger.Warn().Msg("ethernet interface requests completed with errors")
			}
			if len(groupErrors) > 0 {
				rt.Logger.Warn().Msg("group requests completed with errors")
			}
			if err := cli.CombineItemErrors(slices.Concat(compErrors, rfeErrors, ifaceErrors, groupErrors), "static discovery"); err != nil {
				return err
			}

			return nil
		},
	}

	// Create flags
	staticCmd.Flags().Var(&discoveryVersion, "discovery-version", "set version for discovery method to use")
	staticCmd.Flags().StringP("data", "d", "", "payload data or (if starting with @) file containing payload data (can be - to read from stdin)")
	staticCmd.Flags().Bool("overwrite", false, "overwrite any existing information instead of failing")
	staticCmd.Flags().String("uri", "", "absolute base URI or relative base path of SMD")

	cli.AddFormatInputFlag(staticCmd)
	staticCmd.RegisterFlagCompletionFunc("format-input", cli.CompletionFormatData)
	staticCmd.RegisterFlagCompletionFunc("discovery-version", cli.CompletionDiscoveryVersion)

	return staticCmd
}

func discoverStaticDeprecatedFormat(cmd *cobra.Command, logger zerolog.Logger, discoveryData map[string]([]map[string]any)) bool {
	deprecatedFormat := false
	for _, node := range discoveryData["nodes"] {
		if _, bmcIpFound := node["bmc_ip"]; bmcIpFound {
			logger.Warn().Msg("deprecated nodes key bmc_ip found, using old discovery format")
			deprecatedFormat = true
			break
		} else if _, bmcMacFound := node["bmc_mac"]; bmcMacFound {
			logger.Warn().Msg("deprecated nodes key bmc_mac found, using old discovery format")
			deprecatedFormat = true
			break
		}
	}
	return deprecatedFormat
}
