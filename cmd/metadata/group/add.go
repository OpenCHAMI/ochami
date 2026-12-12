// SPDX-FileCopyrightText: © 2026 OpenCHAMI a Series of LF Projects, LLC
//
// SPDX-License-Identifier: MIT

package group

import (
	"encoding/json"
	"fmt"

	metadata_service_client "github.com/openchami/metadata-service/pkg/client"
	"github.com/spf13/cobra"

	api "github.com/openchami/metadata-service/apis/cloud-init.openchami.io/v1"

	"github.com/openchami/ochami/internal/cli"
	"github.com/openchami/ochami/pkg/client"
	"github.com/openchami/ochami/pkg/client/metadata_service"
	"github.com/openchami/ochami/pkg/format"

	metadata_service_lib "github.com/openchami/ochami/internal/cli/metadata_service"
)

// metadataGroupAddOptions holds the flag values for the metadata group add command.
type metadataGroupAddOptions struct {
	Envelope       bool
	UpdateExisting bool
}

// runCoreMetadataGroupAdd contains the core logic for the metadata group add command.
// It takes the parsed options and performs the actual work of adding groups.
func runCoreMetadataGroupAdd(cmd *cobra.Command, opts *metadataGroupAddOptions, metadataServiceClient *metadata_service.MetadataServiceClient, rt *cli.Runtime) error {
	// Handle token for this command
	if err := rt.HandleToken(cmd); err != nil {
		return err
	}

	// Determine how to read payload (simple versus advanced API)
	var results client.BatchResult[api.Group]
	if opts.Envelope {
		// Use advanced API (spec, metadata, annotations)

		// Read group data
		groups := []metadata_service_client.CreateGroupRequest{}
		if cmd.Flag("data").Changed {
			if err := cli.HandlePayloadSlice[metadata_service_client.CreateGroupRequest](rt, cmd, &groups); err != nil {
				return err
			}
		} else {
			if err := cli.HandlePayloadStdinSlice[metadata_service_client.CreateGroupRequest](rt, cmd, &groups); err != nil {
				return err
			}
		}

		// If update-existing is enabled, check for existing groups and update them
		if opts.UpdateExisting {
			// List existing groups
			existingList, err := metadataServiceClient.ListGroups(cmd.Context(), rt.Token, format.DataFormatJson)
			if err != nil {
				return fmt.Errorf("failed to list existing groups: %w", err)
			}

			// Parse the existing groups to get their names and UIDs
			var existingGroups []api.Group
			if err := json.Unmarshal(existingList, &existingGroups); err != nil {
				return fmt.Errorf("failed to parse existing groups: %w", err)
			}

			// Build a map of name -> UID for existing groups
			nameToUID := make(map[string]string)
			for _, existing := range existingGroups {
				if existing.Metadata.Name == "" {
					continue
				}
				nameToUID[existing.Metadata.Name] = existing.Metadata.UID
			}

			// Separate groups into those to update and those to add
			var groupsToAdd []metadata_service_client.CreateGroupRequest
			var updatedNames []string

			for _, group := range groups {
				if group.Metadata.Name == "" {
					continue
				}
				if uid, exists := nameToUID[group.Metadata.Name]; exists {
					// Group exists, update it
					updateRequest := metadata_service_client.UpdateGroupRequest(group)
					updatedGroup, err := metadataServiceClient.SetGroup(cmd.Context(), rt.Token, uid, updateRequest)
					if err != nil {
						rt.Logger.Warn().Msgf("Failed to update group %s: %v", group.Metadata.Name, err)
						continue
					}
					updatedNames = append(updatedNames, updatedGroup.Metadata.Name)
				} else {
					// Group doesn't exist, add it
					groupsToAdd = append(groupsToAdd, group)
				}
			}

			if len(updatedNames) > 0 {
				rt.Logger.Info().Msgf("Groups updated: %q", updatedNames)
			}

			// Add remaining groups
			if len(groupsToAdd) > 0 {
				results = metadataServiceClient.AddGroups(cmd.Context(), rt.Token, groupsToAdd)
			}
		} else {
			// Send off requests without update logic
			results = metadataServiceClient.AddGroups(cmd.Context(), rt.Token, groups)
		}
	} else {
		// Use simple API (spec)

		// Read group data
		groups := []metadata_service.GroupSpec{}
		if cmd.Flag("data").Changed {
			if err := cli.HandlePayloadSlice[metadata_service.GroupSpec](rt, cmd, &groups); err != nil {
				return err
			}
		} else {
			if err := cli.HandlePayloadStdinSlice[metadata_service.GroupSpec](rt, cmd, &groups); err != nil {
				return err
			}
		}

		// If update-existing is enabled, check for existing groups and update them
		if opts.UpdateExisting {
			// List existing groups
			existingList, err := metadataServiceClient.ListGroups(cmd.Context(), rt.Token, format.DataFormatJson)
			if err != nil {
				return fmt.Errorf("failed to list existing groups: %w", err)
			}

			// Parse the existing groups to get their names and UIDs
			var existingGroups []api.Group
			if err := json.Unmarshal(existingList, &existingGroups); err != nil {
				return fmt.Errorf("failed to parse existing groups: %w", err)
			}

			// Build a map of name -> UID for existing groups
			nameToUID := make(map[string]string)
			for _, existing := range existingGroups {
				if existing.Metadata.Name == "" {
					continue
				}
				nameToUID[existing.Metadata.Name] = existing.Metadata.UID
			}

			// Separate groups into those to update and those to add
			var groupsToAdd []metadata_service.GroupSpec
			var updatedNames []string

			for _, group := range groups {
				if group.Name == "" {
					continue
				}
				if uid, exists := nameToUID[group.Name]; exists {
					// Group exists, update it
					updatedGroup, err := metadataServiceClient.SetGroupSpec(cmd.Context(), rt.Token, uid, group.GroupSpec)
					if err != nil {
						rt.Logger.Warn().Msgf("Failed to update group %s: %v", group.Name, err)
						continue
					}
					updatedNames = append(updatedNames, updatedGroup.Metadata.Name)
				} else {
					// Group doesn't exist, add it
					groupsToAdd = append(groupsToAdd, group)
				}
			}

			if len(updatedNames) > 0 {
				rt.Logger.Info().Msgf("Groups updated: %q", updatedNames)
			}

			// Add remaining groups
			if len(groupsToAdd) > 0 {
				results = metadataServiceClient.AddGroupSpecs(cmd.Context(), rt.Token, groupsToAdd)
			}
		} else {
			// Send off requests without update logic
			results = metadataServiceClient.AddGroupSpecs(cmd.Context(), rt.Token, groups)
		}
	}

	var names []string
	for _, group := range results.Values() {
		names = append(names, group.Metadata.Name)
	}
	rt.Logger.Info().Msgf("Groups created: %q", names)
	if err := cli.AggregateItemErrors(rt.Logger, results.Errors(), "Group addition"); err != nil {
		return err
	}

	return nil
}

func newCmdMetadataGroupAdd() *cobra.Command {
	// metadataGroupAddCmd represents the "metadata group add" command
	var metadataGroupAddCmd = &cobra.Command{
		Use:   "add",
		Args:  cobra.NoArgs,
		Short: "Add one or more groups to metadata-service",
		Long: `Add one or more groups to metadata-service.

See ochami-metadata(1) for more details.`,
		Example: `  # Add group with inline multi-line template (YAML via stdin)
  ochami metadata group add -f yaml <<'EOF'
   name: compute-group
   template: |
     #cloud-config
     package_update: true
     packages:
       - nfs-common
       - chrony
   metaData:
     role: compute
   EOF

  # Add group using JSON (single line template)
  ochami metadata group add -d \
    '{
       "name": "storage-group",
       "template":"#cloud-config\npackages:\n  - vim\n",
       "metaData":{"role":"storage"}
     }'

  # Add multiple groups using JSON array of specs
  ochami metadata group add -d \
    '[
       {
         "name": "nfs-client-group",
         "template":"#cloud-config\npackages:\n  - nfs-common\n"
       },
       {
         "name": "nfs-server-group",
         "template":"#cloud-config\npackages:\n  - nfs-server\n"
       }
     ]'

  # Add multiple groups using YAML array of specs
  ochami metadata group add -f yaml <<'EOF'
   - name: nfs-client-group
     template: |
       #cloud-config
       package_update: true
       packages:
         - nfs-common
   - name: nfs-server-group
     template: |
       #cloud-config
       packages:
         - nfs-server
   EOF

  # Add group preserving labels/annotations (envelope API)
  ochami metadata group add -e -d \
    '{
       "metadata": {
         "name": "storage-group",
         "labels": {
           "role": "storage"
         }
       },
       "spec": {
         "template":"#cloud-config\npackages:\n  - vim\n"
       }
     }'

  # Add multiple groups from file
  ochami metadata group add -d @groups.json
  ochami metadata group add -d @groups.yaml -f yaml

  # Add groups using data from stdin
  echo '<json_data>' | ochami metadata group add -d @-
  echo '<json_data>' | ochami metadata group add
  echo '<yaml_data>' | ochami metadata group add -f yaml -d @-
  echo '<yaml_data>' | ochami metadata group add -f yaml

  # Update existing groups instead of creating duplicates
  ochami metadata group add --update-existing -d \
    '{
       "name": "compute-group",
       "template": "#cloud-config\npackages:\n  - nfs-common\n"
     }'

  # Update existing groups with envelope API (preserves labels/annotations)
  ochami metadata group add --update-existing -e -d \
    '{
       "metadata": {
         "name": "compute-group"
       },
       "spec": {
         "template": "#cloud-config\npackages:\n  - nfs-common\n"
       }
     }'`,
		RunE: func(cmd *cobra.Command, args []string) error {
			// Get runtime from context (always available since cmd/root.go injects it)
			rt, err := cli.RuntimeFromCommand(cmd)
			if err != nil {
				return err
			}

			// Create client to use for requests with runtime
			metadataServiceClient, err := metadata_service_lib.GetClient(cmd, rt)
			if err != nil {
				return err
			}

			// Extract options from flags
			// Since flags are registered with the correct types on this command,
			// these Get* calls cannot fail, so their errors are ignored
			opts := &metadataGroupAddOptions{}
			if cmd.Flag("envelope").Changed {
				opts.Envelope, _ = cmd.Flags().GetBool("envelope")
			}
			if cmd.Flag("update-existing").Changed {
				opts.UpdateExisting, _ = cmd.Flags().GetBool("update-existing")
			}

			return runCoreMetadataGroupAdd(cmd, opts, metadataServiceClient, rt)
		},
	}

	// Create flags
	metadataGroupAddCmd.Flags().StringP("data", "d", "", "payload data or (if starting with @) file containing payload data (can be - to read from stdin)")
	metadataGroupAddCmd.Flags().Bool("update-existing", false, "Update existing groups instead of creating new groups")

	cli.AddFormatInputFlag(metadataGroupAddCmd)
	metadataGroupAddCmd.RegisterFlagCompletionFunc("format-input", cli.CompletionFormatData)

	return metadataGroupAddCmd
}
