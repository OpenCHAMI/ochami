// SPDX-FileCopyrightText: © 2026 OpenCHAMI a Series of LF Projects, LLC
//
// SPDX-License-Identifier: MIT

package instance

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

// metadataInstanceAddOptions holds the flag values for the metadata instance add command.
type metadataInstanceAddOptions struct {
	Envelope       bool
	UpdateExisting bool
}

// runCoreMetadataInstanceAdd contains the core logic for the metadata instance add command.
// It takes the parsed options and performs the actual work of adding instances.
func runCoreMetadataInstanceAdd(cmd *cobra.Command, opts *metadataInstanceAddOptions, metadataServiceClient *metadata_service.MetadataServiceClient, rt *cli.Runtime) error {
	// Handle token for this command
	if err := rt.HandleToken(cmd); err != nil {
		return err
	}

	// Determine how to read payload (simple versus advanced API)
	var results client.BatchResult[api.InstanceInfo]
	if opts.Envelope {
		// Use advanced API (spec, metadata, annotations)

		// Read instance data
		instances := []metadata_service_client.CreateInstanceInfoRequest{}
		if cmd.Flag("data").Changed {
			if err := cli.HandlePayloadSlice[metadata_service_client.CreateInstanceInfoRequest](rt, cmd, &instances); err != nil {
				return err
			}
		} else {
			if err := cli.HandlePayloadStdinSlice[metadata_service_client.CreateInstanceInfoRequest](rt, cmd, &instances); err != nil {
				return err
			}
		}

		// If update-existing is enabled, check for existing instances and update them
		if opts.UpdateExisting {
			// List existing instances
			existingList, err := metadataServiceClient.ListInstanceInfos(cmd.Context(), rt.Token, format.DataFormatJson)
			if err != nil {
				return fmt.Errorf("failed to list existing instance infos: %w", err)
			}

			// Parse the existing instances to get their names and UIDs
			var existingInstances []api.InstanceInfo
			if err := json.Unmarshal(existingList, &existingInstances); err != nil {
				return fmt.Errorf("failed to parse existing instance infos: %w", err)
			}

			// Build a map of name -> UID for existing instances
			nameToUID := make(map[string]string)
			for _, existing := range existingInstances {
				if existing.Metadata.Name == "" {
					continue
				}
				nameToUID[existing.Metadata.Name] = existing.Metadata.UID
			}

			// Separate instances into those to update and those to add
			var instancesToAdd []metadata_service_client.CreateInstanceInfoRequest
			var updatedNames []string

			for _, instance := range instances {
				if instance.Metadata.Name == "" {
					continue
				}
				if uid, exists := nameToUID[instance.Metadata.Name]; exists {
					// Instance exists, update it
					updateRequest := metadata_service_client.UpdateInstanceInfoRequest(instance)
					updatedInstance, err := metadataServiceClient.SetInstanceInfo(cmd.Context(), rt.Token, uid, updateRequest)
					if err != nil {
						rt.Logger.Warn().Msgf("Failed to update instance %s: %v", instance.Metadata.Name, err)
						continue
					}
					updatedNames = append(updatedNames, updatedInstance.Metadata.Name)
				} else {
					// Instance doesn't exist, add it
					instancesToAdd = append(instancesToAdd, instance)
				}
			}

			if len(updatedNames) > 0 {
				rt.Logger.Info().Msgf("Instance infos updated: %q", updatedNames)
			}

			// Add remaining instances
			if len(instancesToAdd) > 0 {
				results = metadataServiceClient.AddInstanceInfos(cmd.Context(), rt.Token, instancesToAdd)
			}
		} else {
			// Send off requests without update logic
			results = metadataServiceClient.AddInstanceInfos(cmd.Context(), rt.Token, instances)
		}
	} else {
		// Use simple API (spec)

		// Read instance data
		instances := []metadata_service.InstanceInfoSpec{}
		if cmd.Flag("data").Changed {
			if err := cli.HandlePayloadSlice[metadata_service.InstanceInfoSpec](rt, cmd, &instances); err != nil {
				return err
			}
		} else {
			if err := cli.HandlePayloadStdinSlice[metadata_service.InstanceInfoSpec](rt, cmd, &instances); err != nil {
				return err
			}
		}

		// If update-existing is enabled, check for existing instances and update them
		if opts.UpdateExisting {
			// List existing instances
			existingList, err := metadataServiceClient.ListInstanceInfos(cmd.Context(), rt.Token, format.DataFormatJson)
			if err != nil {
				return fmt.Errorf("failed to list existing instance infos: %w", err)
			}

			// Parse the existing instances to get their names and UIDs
			var existingInstances []api.InstanceInfo
			if err := json.Unmarshal(existingList, &existingInstances); err != nil {
				return fmt.Errorf("failed to parse existing instance infos: %w", err)
			}

			// Build a map of name -> UID for existing instances
			nameToUID := make(map[string]string)
			for _, existing := range existingInstances {
				if existing.Metadata.Name == "" {
					continue
				}
				nameToUID[existing.Metadata.Name] = existing.Metadata.UID
			}

			// Separate instances into those to update and those to add
			var instancesToAdd []metadata_service.InstanceInfoSpec
			var updatedNames []string

			for _, instance := range instances {
				if instance.Name == "" {
					continue
				}
				if uid, exists := nameToUID[instance.Name]; exists {
					// Instance exists, update it
					updatedInstance, err := metadataServiceClient.SetInstanceInfoSpec(cmd.Context(), rt.Token, uid, instance.InstanceInfoSpec)
					if err != nil {
						rt.Logger.Warn().Msgf("Failed to update instance %s: %v", instance.Name, err)
						continue
					}
					updatedNames = append(updatedNames, updatedInstance.Metadata.Name)
				} else {
					// Instance doesn't exist, add it
					instancesToAdd = append(instancesToAdd, instance)
				}
			}

			if len(updatedNames) > 0 {
				rt.Logger.Info().Msgf("Instance infos updated: %q", updatedNames)
			}

			// Add remaining instances
			if len(instancesToAdd) > 0 {
				results = metadataServiceClient.AddInstanceInfoSpecs(cmd.Context(), rt.Token, instancesToAdd)
			}
		} else {
			// Send off requests without update logic
			results = metadataServiceClient.AddInstanceInfoSpecs(cmd.Context(), rt.Token, instances)
		}
	}

	var names []string
	for _, instance := range results.Values() {
		names = append(names, instance.Metadata.Name)
	}
	if len(names) > 0 {
		rt.Logger.Info().Msgf("Instance infos created: %q", names)
	}
	if err := cli.AggregateItemErrors(rt.Logger, results.Errors(), "Instance info addition"); err != nil {
		return err
	}

	return nil
}

func newCmdMetadataInstanceAdd() *cobra.Command {
	// metadataInstanceAddCmd represents the "metadata instance add" command
	var metadataInstanceAddCmd = &cobra.Command{
		Use:   "add",
		Args:  cobra.NoArgs,
		Short: "Add one or more instance infos to metadata-service",
		Long: `Add one or more instance infos to metadata-service.

See ochami-metadata(1) for more details.`,
		Example: `  # Add instance info using JSON
  ochami metadata instance add -d \
    '{
       "name": "x1000c0s0b0n0-instance",
       "instance_id": "x1000c0s0b0n0",
       "hostname": "nid001000.demo.cluster",
       "local_hostname": "nid001000",
       "public_keys": ["ssh-ed25519 AAAAC3Nza... admin@demo"]
     }'

  # Add multiple instance infos using JSON array of specs
  ochami metadata instance add -d \
    '[
       {
         "name": "x1000c0s0b0n0-instance",
         "instance_id": "x1000c0s0b0n0"
       },
       {
         "name": "x1000c0s0b0n1-instance",
         "instance_id": "x1000c0s0b0n1"
       }
     ]'

  # Add multiple instance infos using YAML array of specs
  ochami metadata instance add -f yaml <<'EOF'
   - name: x1000c0s0b0n0-instance
     instance_id: "x1000c0s0b0n0"
   - name: x1000c0s0b0n1-instance
     instance_id: "x1000c0s0b0n1"
   EOF

  # Add instance info preserving labels/annotations (envelope API)
  ochami metadata instance add -e -d \
    '{
       "metadata": {
         "name": "x1000c0s0b0n0-instance",
         "labels": {
           "env": "prod"
         }
       },
       "spec": {
         "instance_id": "x1000c0s0b0n0"
       }
     }'

  # Add multiple instances from file
  ochami metadata instance add -d @instances.json
  ochami metadata instance add -d @instance.yaml -f yaml

  # Add instances using data from stdin
  echo '<json_data>' | ochami metadata instance add -d @-
  echo '<yaml_data>' | ochami metadata instance add -d @- -f yaml

  # Update existing instances instead of creating duplicates
  ochami metadata instance add --update-existing -d \
    '{
       "name": "x1000c0s0b0n0-instance",
       "instance_id": "x1000c0s0b0n0",
       "hostname": "nid001000.demo.cluster"
     }'

  # Update existing instances with envelope API (preserves labels/annotations)
  ochami metadata instance add --update-existing -e -d \
    '{
       "metadata": {
         "name": "x1000c0s0b0n0-instance"
       },
       "spec": {
         "instance_id": "x1000c0s0b0n0",
         "hostname": "nid001000.demo.cluster"
       }
     }'`,
		RunE: func(cmd *cobra.Command, args []string) error {
			// Get runtime from context (always available since cmd/root.go injects it)
			rt, err := cli.RuntimeFromCommand(cmd)
			if err != nil {
				return err
			}

			// Create client to use for requests
			metadataServiceClient, err := metadata_service_lib.GetClient(cmd, rt)
			if err != nil {
				return err
			}

			// Extract options from flags
			// Since flags are registered with the correct types on this command,
			// these Get* calls cannot fail, so their errors are ignored
			opts := &metadataInstanceAddOptions{}
			if cmd.Flag("envelope").Changed {
				opts.Envelope, _ = cmd.Flags().GetBool("envelope")
			}
			if cmd.Flag("update-existing").Changed {
				opts.UpdateExisting, _ = cmd.Flags().GetBool("update-existing")
			}

			return runCoreMetadataInstanceAdd(cmd, opts, metadataServiceClient, rt)
		},
	}

	// Create flags
	metadataInstanceAddCmd.Flags().StringP("data", "d", "", "payload data or (if starting with @) file containing payload data (can be - to read from stdin)")
	metadataInstanceAddCmd.Flags().Bool("update-existing", false, "Update existing instances instead of creating new instances")

	cli.AddFormatInputFlag(metadataInstanceAddCmd)
	metadataInstanceAddCmd.RegisterFlagCompletionFunc("format-input", cli.CompletionFormatData)

	return metadataInstanceAddCmd
}
