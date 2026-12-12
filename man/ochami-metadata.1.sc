OCHAMI-METADATA(1) "OpenCHAMI" "Manual Page for ochami-metadata"

# NAME

ochami-metadata - Communicate with the Metadata Service

# SYNOPSIS

*ochami metadata* [_global-options_] _command_ [_command-options_] [_arguments_]

*ochami metadata* (*defaults* | *group* | *instance* | *peer*) *add* [-e] [--update-existing] [-f _format_] [-d (_data_ | @_path_)]++
*ochami metadata* (*defaults* | *group* | *instance* | *peer*) *delete* [--no-confirm] _uid_...++
*ochami metadata* (*defaults* | *group* | *instance* | *peer*) *get* [-F _format_] _uid_++
*ochami metadata* (*defaults* | *group* | *instance* | *peer*) *list* [-F _format_]++
*ochami metadata* (*defaults* | *group* | *instance* | *peer*) *patch* [-f _format_] [-p _patch_method_] [-d (_data_ | @_path_ | @-)] _uid_++
*ochami metadata* (*defaults* | *group* | *instance* | *peer*) *patch* (--add _key_=_val_ | --remove _key_=_index_ | --set _key_=_val_ | --unset _key_)... _uid_++
*ochami metadata* (*defaults* | *group* | *instance* | *peer*) *set* [-e] [-f _format_] [-d (_data_ | @_path_)] _uid_++
*ochami metadata service status* [-F _format_]

# SIMPLE VERSUS ADVANCED API

The user can either specify just the specification of a resource when
creating/modifying it or specify additional annotations, labels, and metadata as
outlined below.

## SIMPLE API

For commands that add or edit data (*add*, *set*), the default way to pass the
data is via the specification ("spec") of the data itself with a mandatory
*name* field (see *DATA SPECIFICATIONS* for data type specifications). This is the
*simple API*.

When using the simple API, the *name* field is _required_ to be specified in the
spec. This will set the name in the metadata of the resource, which means the
specified name will appear in *metadata.name* when listing the resource.

For example, a resource spec when creating/modifying a resource would look
something like:

```
{
  "name": "my-resource",
  // other spec data
}
```

When listing that same resource, it will look like:

```
{
  "metadata": {
    "name": "my-resource",
	...
  },
  ...
  "spec": {
	  // other spec data
  }
}
```

## ADVANCED API

For finer-grain control, the *--envelope*/*-e* flag can be used to enable the
*advanced* API, which allows specifying additional metadata, labels, and
annotations. A JSON example of using this API would be:

```
{
  "annotations": {...},
  "labels": {...},
  "metadata": {...},
  "spec": {...}         // <- where spec goes
}
```

This can be thought of as the "raw" data structure since the simple API
abstracts creating this structure while the advanced API exposes it directly.
Either way, this data structure is what is sent over the wire.

# DATA SPECIFICATIONS

The following are the specifications for the various metadata-service resources
accepted and returned by *ochami*.

Note that the *name* field is omitted from the data specifications below since
that is technically metadata (see *SIMPLE VERSUS ADVANCED API*).

## CLUSTER DEFAULTS

The data structure for sending and receiving cluster defaults is detailed in
JSON form below. Cluster defaults define cluster-wide default metadata values
that can be applied across all nodes in the cluster.

```
{
  "description": "Cluster-wide defaults for the demo OpenCHAMI environment",
  "base_url": "https://demo.openchami.cluster:8443/cloud-init",
  "cloud_provider": "on-prem",
  "region": "us-west-dc1",
  "availability_zone": "rack-row-a",
  "cluster_name": "demo",
  "short_name": "nid",
  "nid_length": 4,
  "public_keys": [
    "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIMLtQNuzGcMDatF+YVMMkuxbX2c5v2OxWftBhEVfFb+U hpc-admin@demo-login",
    "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIB4vVRvkzmGE5PyWX2fuzJEgEfET4PRLHXCnD1uFZ8ZL automation@demo-login"
  ]
}
```

Required fields when creating/updating:

- *base_url* (string): Base URL for cloud-init service
- *cluster_name* (string): Name of the cluster

Optional fields:

- *description* (string): Human-readable description
- *cloud_provider* (string): Cloud provider name (e.g., "on-prem", "aws", "azure")
- *region* (string): Region or data center location
- *availability_zone* (string): Availability zone or rack location
- *short_name* (string): Short name prefix for node identifiers (e.g., "nid")
- *nid_length* (integer): Length of node ID numbers
- *public_keys* (string array): Array of SSH public keys for cluster access

## GROUP

The data structure for sending and receiving group specifications is detailed in
JSON form below. Groups define cloud-init templates that can be rendered with
metadata variables for nodes.

When creating groups, the *template* field is required and should contain a valid
cloud-init configuration. The template can use Jinja2-style variable substitution
(e.g. {{ cluster_name }}) which will be rendered when the group is applied to nodes.

For easier template management, YAML format is recommended as it preserves
multi-line strings without escaping.

```
{
  "description": "Compute node group configuration",
  "template": "#cloud-config\\n##template: jinja2\\npackage_update: true\\npackages:\\n  - nfs-common\\n  - chrony\\nruncmd:\\n  - echo \"Configured {{ cluster_name }}\"\\n",
  "metaData": {
    "role": "compute",
    "ntp_server": "10.1.1.100"
  },
  "osVersion": "ubuntu-22.04"
}
```

Required fields when creating/updating:

- *template* (string): Cloud-init configuration template with optional Jinja2 variables

Optional fields:

- *description* (string): Human-readable description
- *metaData* (string map): Key-value pairs for template variable substitution
- *osVersion* (string): Target OS version

## INSTANCE INFORMATION

The data structure for sending and receiving instance information is detailed in
JSON form below:

```
{
  "description": "Compute node instance information",
  "instance_id": "x1000c0s0b0n0",
  "local_hostname": "nid001000",
  "hostname": "nid001000.demo.cluster",
  "cloud_init_base_url": "https://demo.openchami.cluster:8443/cloud-init",
  "public_keys": [
    "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIMLtQNuzGcMDatF+YVMMkuxbX2c5v2OxWftBhEVfFb+U admin@demo"
  ],
  "default_profile": "compute"
}
```

Required fields when creating/updating:

- *instance_id* (string): Unique instance identifier

Optional fields:

- *description* (string): Human-readable description (max 200 characters)
- *local_hostname* (string): Local hostname for the instance
- *hostname* (string): Fully qualified hostname
- *cloud_init_base_url* (string): Base URL for cloud-init service (must be valid URL)
- *public_keys* (string array): Array of SSH public keys
- *default_profile* (string): Default profile to use

## WIREGUARD PEER

The data structure for sending and receiving WireGuard peer information is
detailed in JSON form below:

```
{
  "description": "WireGuard peer for nid001000",
  "public_key": "xTIBA5rboUvnH4htodjb6e697QjLERt1NAB4mZqp8Dg=",
  "allowed_ip": "10.42.1.1/32"
}
```

Required fields when creating/updating:

- *public_key* (string): WireGuard public key (base64 encoded)
- *allowed_ip* (string): Allowed IP address in CIDR notation

Optional fields:

- *description* (string): Human-readable description

# GLOBAL FLAGS

*--api-version* _version_
	Version of the API to use in the request. Example values are *v1*,
	*v2beta1*. The default is to use the latest stable API version.

*--timeout* _duration_
	Time out duration for making requests. _duration_ is any positive time
	duration string supported by the Go *time* library.

	The default is *30s* for 30 seconds.

*--uri* _uri_
	Specify either the absolute base URI for the service (e.g.
	_https://foobar.openchami.cluster:8443/metadata_) or a relative base path
	for the service (e.g. _/metadata_). If an absolute URI is specified, this
	completely overrides any value set with the *--cluster-uri* flag or
	*cluster.uri* in the config file for the cluster. If using an absolute URI,
	it should contain the desired service's base path. If a relative path is
	specified (with or without the leading forward slash), then this value
	overrides the service's default base path and is appended to the cluster's
	base URI (set with the *--cluster-uri* flag or the *cluster.uri* cluster
	config option), which is required to be set if a relative path is used here.

	The metadata service has a base path of */metadata-service* by default.

	See *ochami*(1) for *--cluster-uri* and *ochami-config*(5) for details on
	cluster configuration options.

# COMMANDS

The *defaults*, *group*, *instance*, and *peer* commands share a common set of
subcommands for creating, deleting, reading, listing, patching, and replacing
metadata-service resources. The *service* command provides operations for
metadata-service itself.

By default, the *add* and *set* subcommands use the metadata-service _simple_
API, which sends only the resource spec (with a required _name_ field for
*add*). Any _labels_ or _annotations_ must instead be supplied via the
_envelope_ (advanced) API, which is enabled by passing the *-e*/*--envelope*
flag and preserves metadata, labels, and annotations. See *SIMPLE VERSUS
ADVANCED API* for details. This flag is available on the *add* and *set*
subcommands of the *defaults*, *group*, *instance*, and *peer* commands.

[[ *Resource*
:< *Subcommands*
:< *Description*
|  *defaults*
:  *add*, *delete*, *get*, *list*, *patch*, *set*
:  Manage cluster-wide default metadata values
|  *group*
:  *add*, *delete*, *get*, *list*, *patch*, *set*
:  Manage cloud-init group templates
|  *instance*
:  *add*, *delete*, *get*, *list*, *patch*, *set*
:  Manage instance information
|  *peer*
:  *add*, *delete*, *get*, *list*, *patch*, *set*
:  Manage WireGuard peer configurations
|  *service*
:  *status*
:  Check metadata-service status

## defaults

Manage cluster defaults in the metadata service.

Subcommands for this command are as follows:

*add* [-e] [-f _format_] < _file_++
*add* [-e] [-f _format_] -d @_file_++
*add* [-e] [-f _format_] -d @- < _file_++
*add* [-e] [-f _format_] -d _data_
	Add one or more cluster defaults to metadata-service.

	In the first and third forms of the command, data is read from standard
	input.

	In the second form of the command, a file containing the payload data is
	passed.

	In the fourth form of the command, the payload is passed raw on the command
	line.

	This command sends one or more POST requests to metadata-service's cluster
	defaults endpoint.

	This command accepts the following flags:

	*-e, --envelope*
		Use the envelope (advanced) API, preserving metadata, labels, and
		annotations, instead of the simple API. Without this
		flag, only the spec is sent and labels/annotations cannot be
		specified. See *SIMPLE VERSUS ADVANCED API* for details.

	*-d, --data* (_data_ | @_path_ | @-)
		Specify raw _data_ to send, the _path_ to a file to read payload data
		from, or to read the data from standard input (@-). The format of data
		read in any of these forms is JSON by default unless *-f* is specified
		to change it.

	*-f, --format-input* _format_
		Format of raw data being used by stdin/*-d* as the payload. Supported
		formats are:

		- _json_ (default)
		- _json-pretty_
		- _yaml_

	Examples:

	```
	# Add cluster defaults using JSON
	ochami metadata defaults add -d '{
	  "metadata": {
	    "name": "demo-cluster-defaults"
	  },
	  "spec": {
	    "base_url": "https://demo.openchami.cluster:8443/cloud-init",
	    "cluster_name": "demo"
	  }
	}'

	# Add multiple cluster defaults using JSON array of resource envelopes
	ochami metadata defaults add -d '[
	  {
	    "metadata": {
	      "name": "demo1-cluster-defaults"
	    },
	    "spec": {
	      "base_url": "https://demo1.openchami.cluster:8443/cloud-init",
	      "cluster_name": "demo1"
	    }
	  },
	  {
	    "metadata": {
	      "name": "demo2-cluster-defaults"
	    },
	    "spec": {
	      "base_url": "https://demo2.openchami.cluster:8443/cloud-init",
	      "cluster_name": "demo2"
	    }
	  }
	]'

	# Add multiple cluster defaults using YAML array of resource envelopes
	ochami metadata defaults add -f yaml -d - <<'EOF'
	- metadata:
	    name: demo1-cluster-defaults
	  spec:
	    base_url: "https://demo1.openchami.cluster:8443/cloud-init"
	    cluster_name: "demo1"
	- metadata:
	    name: demo2-cluster-defaults
	  spec:
	    base_url: "https://demo2.openchami.cluster:8443/cloud-init"
	    cluster_name: "demo2"
	EOF

	# Add cluster defaults from file
	ochami metadata defaults add -d @defaults.json
	```

*delete* [--no-confirm] _uid_...
	Delete one or more cluster defaults identified by _uid_. Unless
	*--no-confirm* is passed, the user is asked to confirm deletion.

	If any _uid_ is blank, is "." or "..", contains "/", "?", or "#", in plain
	or percent-encoded form, or contains a malformed percent-escape, nothing is
	deleted and the command exits with a usage error.

	This command sends one or more DELETE requests to metadata-service's cluster
	defaults endpoint.

	This command accepts the following options:

	*--no-confirm*
		Do not ask the user to confirm deletion. Use with caution.

*get* [-F _format_] _uid_
	Get details for cluster defaults identified by _uid_.

	This command sends a GET to metadata-service's cluster defaults endpoint.

	This command accepts the following options:

	*-F, --format-output* _format_
		Output response data in specified _format_. Supported values are:

		- _json_ (default)
		- _json-pretty_
		- _yaml_

*list* [-F _format_]
	List cluster defaults known to metadata-service.

	This command sends a GET to metadata-service's cluster defaults endpoint.

	This command accepts the following options:

	*-F, --format-output* _format_
		Output response data in specified _format_. Supported values are:

		- _json_ (default)
		- _json-pretty_
		- _yaml_

*patch* ([--add _key_=_val_]... | [--remove _key_=_index_]... | [--set _key_=_val_]... | [--unset _key_]...) _uid_++
*patch* [-f _format_] [-p _patch_method_] -d @_file_ _uid_++
*patch* [-f _format_] [-p _patch_method_] -d @- _uid_ < _file_++
*patch* [-f _format_] [-p _patch_method_] _uid_ < _file_
	Using various patch methods, patch the specification for an existing cluster
	defaults identified by _uid_.

	*IMPORTANT:* Only the spec portion of the resource can be patched.  Metadata
	(name, labels, annotations) and status are managed by the API.  Attempts to
	patch metadata or status fields will be ignored.

	In the first form of the command, at least one of *--add*, *--remove*,
	*--set*, or *--unset* is passed. Each of these flags can be specified more
	than once, but at least one of them must be passed in this form. This method
	uses add/remove/set/unset flags to perform the patch. For _key_, dot
	notation is used for subkeys (e.g. _key.subkey_).

	With only *--set* and *--unset*, the flags are sent as an RFC 7396 JSON Merge
	Patch. If *--add* or *--remove* is also passed, all of the flags are sent
	together as an RFC 6902 JSON Patch, which applies as a whole: if any operation
	fails, the service rejects the patch and changes nothing. A field left empty
	is usually absent from the stored spec, so it counts as missing.

	In the second through fourth forms of the command, patch data is supplied
	along with an optional *--patch-method* flag to specify the patch method.

	This command sends a PATCH request to metadata-service's cluster defaults
	endpoint.

	This command accepts the following options:

	*--add* _key_[[._subkey_]...]=_val_
		Append value to an existing array field using an RFC 6902 add operation.
		Only can be used with key/value patch flags (automatic if any of
		*--add*/*--remove*/*--set*/*--unset* are specified).

		The array must already exist, and an empty array is usually absent from the
		stored spec. To add the first value, use *--set* with a JSON array instead
		(e.g. _key_='["_val_"]'). *--set* replaces the whole array, so only use it
		this way when the array is empty.

	*-d, --data* (_data_ | @_path_ | @-)
		Specify raw _data_ to send, the _path_ to a file to read payload data
		from, or to read the data from standard input (@-). The format of data
		read in any of these forms is JSON by default unless *-f* is specified
		to change it.

	*-f, --format-input* _format_
		Format of raw data being used by stdin/*-d* as the payload. Supported
		formats are:

		- _json_ (default)
		- _yaml_

	*-p, --patch-method* _patch_method_
		Specify patch method for patch data. Supported methods are:

		- _rfc7396_ (default): RFC 7396 JSON Merge Patch
		- _rfc6902_: RFC 6902 JSON Patch
		- _keyval_: key=value format using dot notation for subkeys

	*--remove* _key_[[._subkey_]...]=_index_
		Remove value at _index_ from array field using an RFC 6902 remove
		operation. Only can be used with key/value patch flags (automatic if any of
		*--add*/*--remove*/*--set*/*--unset* are specified).

	*--set* _key_[[._subkey_]...]=_val_
		Set key with its value, overwriting any previous value and creating the
		key and any missing parent keys. Only can be used with key/value patch
		flags (automatic if any of *--add*/*--remove*/*--set*/*--unset* are
		specified).

		If *--add* or *--remove* is also passed, the parent of the key must already
		exist. A _val_ of _null_ then sets the key to null instead of removing it,
		so use *--unset* to remove a key.

	*--unset* _key_[[._subkey_]...]
		Unset key (and its value). A key that doesn't exist is ignored. Only can be
		used with key/value patch flags (automatic if any of
		*--add*/*--remove*/*--set*/*--unset* are specified).

		If *--add* or *--remove* is also passed, the key must already exist.

*set* [-e] [-f _format_] _uid_ < _file_++
*set* [-e] [-f _format_] -d @_file_ _uid_++
*set* [-e] [-f _format_] -d @- _uid_ < _file_++
*set* [-e] [-f _format_] -d _data_ _uid_
	Set the specification of a cluster defaults identified by _uid_. The entire
	specification for the cluster defaults is replaced with the specification
	that is passed.

	In the first and third forms of the command, data is read from standard
	input.

	In the second form of the command, a file containing the payload data is
	passed.

	In the fourth form of the command, the payload is passed raw on the command
	line.

	This command sends a PUT request to metadata-service's cluster defaults
	endpoint.

	This command accepts the following options:

	*-e, --envelope*
		Use the envelope (advanced) API, preserving metadata, labels, and
		annotations, instead of the simple API. Without this
		flag, only the spec is sent and labels/annotations cannot be
		specified. See *SIMPLE VERSUS ADVANCED API* for details.

	*-d, --data* (_data_ | @_path_ | @-)
		Specify raw _data_ to send, the _path_ to a file to read payload data
		from, or to read the data from standard input (@-). The format of data
		read in any of these forms is JSON by default unless *-f* is specified
		to change it.

	*-f, --format-input* _format_
		Format of raw data being used by *-d* as the payload. Supported formats
		are:

		- _json_ (default)
		- _yaml_

## group

Manage cloud-init group templates in the metadata service.

Subcommands for this command are as follows:

*add* [-e] [--update-existing] [-f _format_] < _file_++
*add* [-e] [--update-existing] [-f _format_] -d @_file_++
*add* [-e] [--update-existing] [-f _format_] -d @- < _file_++
*add* [-e] [--update-existing] [-f _format_] -d _data_
	Add one or more groups to metadata-service.

	In the first and third forms of the command, data is read from standard
	input.

	In the second form of the command, a file containing the payload data is
	passed.

	In the fourth form of the command, the payload is passed raw on the command
	line.

	This command sends one or more POST requests to metadata-service's group
	endpoint.

	This command accepts the following flags:

	*-e, --envelope*
		Use the envelope (advanced) API, preserving metadata, labels, and
		annotations, instead of the simple API. Without this
		flag, only the spec is sent and labels/annotations cannot be
		specified. See *SIMPLE VERSUS ADVANCED API* for details.

	*--update-existing*
		When a group with the same name already exists, update it instead
		of creating a new group. This prevents duplicate entries by first
		listing existing groups, then updating matches via their UID while
		only adding new groups. Works with both simple and envelope APIs.

	*-d, --data* (_data_ | @_path_ | @-)
		Specify raw _data_ to send, the _path_ to a file to read payload data
		from, or to read the data from standard input (@-). The format of data
		read in any of these forms is JSON by default unless *-f* is specified
		to change it.

	*-f, --format-input* _format_
		Format of raw data being used by stdin/*-d* as the payload. Supported
		formats are:

		- _json_ (default)
		- _json-pretty_
		- _yaml_

	Examples:

	```
	# Add group with cloud-init template from YAML file
	ochami metadata group add -d @compute-group.yaml -f yaml

	# Add group with inline multi-line template (YAML via stdin)
	ochami metadata group add -f yaml -d - <<'EOF'
	metadata:
	  name: compute-group
	spec:
	  template: |
	    #cloud-config
	    package_update: true
	    packages:
	      - nfs-common
	      - chrony
	  metaData:
	    role: compute
	EOF

	# Add group using JSON
	ochami metadata group add -d '{
	  "metadata": {
	    "name": "storage-group"
	  },
	  "spec": {
	    "template":"#cloud-config\npackages:\n  - vim\n",
	    "metaData":{"role":"storage"}
	  }
	}'

	# Add multiple groups using JSON array of resource envelopes
	ochami metadata group add -d '[
	  {
	    "metadata": {
	      "name": "nfs-client-group"
	    },
	    "spec": {
	      "template":"#cloud-config\npackages:\n  - nfs-common\n"
	    }
	  },
	  {
	    "metadata": {
	      "name": "nfs-server-group"
	    },
	    "spec": {
	      "template":"#cloud-config\npackages:\n  - nfs-server\n"
	    }
	  }
	]'

	# Add multiple groups using YAML array of resource envelopes
	ochami metadata group add -f yaml -d - <<'EOF'
	- metadata:
	    name: nfs-client-group
	  spec:
	    template: |
	      #cloud-config
	      packages:
	        - nfs-common
	- metadata:
	    name: nfs-server-group
	  spec:
	    template: |
	      #cloud-config
	      packages:
	        - nfs-server
	EOF

	# Add multiple groups from file
	ochami metadata group add -d @groups.json
	```

		# Update existing groups instead of creating duplicates
		ochami metadata group add --update-existing -d '{
		  "name": "compute-group",
		  "template": "#cloud-config\npackages:\n  - nfs-common\n"
		}'

		# Update existing groups with envelope API (preserves labels/annotations)
		ochami metadata group add --update-existing -e -d '{
		  "metadata": {
		    "name": "compute-group"
		  },
		  "spec": {
		    "template": "#cloud-config\npackages:\n  - nfs-common\n"
		  }
		}'

*delete* [--no-confirm] _uid_...
	Delete one or more groups identified by _uid_. Unless *--no-confirm* is
	passed, the user is asked to confirm deletion.

	If any _uid_ is blank, is "." or "..", contains "/", "?", or "#", in plain
	or percent-encoded form, or contains a malformed percent-escape, nothing is
	deleted and the command exits with a usage error.

	This command sends one or more DELETE requests to metadata-service's group
	endpoint.

	This command accepts the following options:

	*--no-confirm*
		Do not ask the user to confirm deletion. Use with caution.

	Examples:

	```
	# Delete a group
	ochami metadata group delete group-d614b918

	# Delete multiple groups
	ochami metadata group delete group-d614b918 group-82c40109

	# Don't confirm deletion
	ochami metadata group delete --no-confirm group-d614b918
	```

*get* [-F _format_] _uid_
	Get details for a group identified by _uid_.

	This command sends a GET to metadata-service's group endpoint.

	This command accepts the following options:

	*-F, --format-output* _format_
		Output response data in specified _format_. Supported values are:

		- _json_ (default)
		- _json-pretty_
		- _yaml_

	Examples:

	```
	# Get info about a group
	ochami metadata group get group-773d99bf

	# Get group in YAML format
	ochami metadata group get group-773d99bf -F yaml
	```

*list* [-F _format_]
	List groups known to metadata-service.

	This command sends a GET to metadata-service's group endpoint.

	This command accepts the following options:

	*-F, --format-output* _format_
		Output response data in specified _format_. Supported values are:

		- _json_ (default)
		- _json-pretty_
		- _yaml_

	Examples:

	```
	# List all groups
	ochami metadata group list

	# List groups in YAML format
	ochami metadata group list -F yaml
	```

*patch* ([--add _key_=_val_]... | [--remove _key_=_index_]... | [--set _key_=_val_]... | [--unset _key_]...) _uid_++
*patch* [-f _format_] [-p _patch_method_] -d @_file_ _uid_++
*patch* [-f _format_] [-p _patch_method_] -d @- _uid_ < _file_++
*patch* [-f _format_] [-p _patch_method_] _uid_ < _file_
	Using various patch methods, patch the specification for an existing group
	identified by _uid_.

	*IMPORTANT:* Only the spec portion of the resource can be patched.  Metadata
	(name, labels, annotations) and status are managed by the API.  Attempts to
	patch metadata or status fields will be ignored.

	In the first form of the command, at least one of *--add*, *--remove*,
	*--set*, or *--unset* is passed. Each of these flags can be specified more
	than once, but at least one of them must be passed in this form. This method
	uses add/remove/set/unset flags to perform the patch. For _key_, dot
	notation is used for subkeys (e.g. _key.subkey_).

	With only *--set* and *--unset*, the flags are sent as an RFC 7396 JSON Merge
	Patch. If *--add* or *--remove* is also passed, all of the flags are sent
	together as an RFC 6902 JSON Patch, which applies as a whole: if any operation
	fails, the service rejects the patch and changes nothing. A field left empty
	is usually absent from the stored spec, so it counts as missing.

	In the second through fourth forms of the command, patch data is supplied
	along with an optional *--patch-method* flag to specify the patch method.

	This command sends a PATCH request to metadata-service's group endpoint.

	This command accepts the following options:

	*--add* _key_[[._subkey_]...]=_val_
		Append value to an existing array field using an RFC 6902 add operation.
		Only can be used with key/value patch flags (automatic if any of
		*--add*/*--remove*/*--set*/*--unset* are specified).

		The array must already exist, and an empty array is usually absent from the
		stored spec. To add the first value, use *--set* with a JSON array instead
		(e.g. _key_='["_val_"]'). *--set* replaces the whole array, so only use it
		this way when the array is empty.

	*-d, --data* (_data_ | @_path_ | @-)
		Specify raw _data_ to send, the _path_ to a file to read payload data
		from, or to read the data from standard input (@-). The format of data
		read in any of these forms is JSON by default unless *-f* is specified
		to change it.

	*-f, --format-input* _format_
		Format of raw data being used by stdin/*-d* as the payload. Supported
		formats are:

		- _json_ (default)
		- _yaml_

	*-p, --patch-method* _patch_method_
		Specify patch method for patch data. Supported methods are:

		- _rfc7396_ (default): RFC 7396 JSON Merge Patch
		- _rfc6902_: RFC 6902 JSON Patch
		- _keyval_: key=value format using dot notation for subkeys

	*--remove* _key_[[._subkey_]...]=_index_
		Remove value at _index_ from array field using an RFC 6902 remove
		operation. Only can be used with key/value patch flags (automatic if any of
		*--add*/*--remove*/*--set*/*--unset* are specified).

	*--set* _key_[[._subkey_]...]=_val_
		Set key with its value, overwriting any previous value and creating the
		key and any missing parent keys. Only can be used with key/value patch
		flags (automatic if any of *--add*/*--remove*/*--set*/*--unset* are
		specified).

		If *--add* or *--remove* is also passed, the parent of the key must already
		exist. A _val_ of _null_ then sets the key to null instead of removing it,
		so use *--unset* to remove a key.

	*--unset* _key_[[._subkey_]...]
		Unset key (and its value). A key that doesn't exist is ignored. Only can be
		used with key/value patch flags (automatic if any of
		*--add*/*--remove*/*--set*/*--unset* are specified).

		If *--add* or *--remove* is also passed, the key must already exist.

	Examples:

	```
	# Patch using JSON patch (RFC 6902)
	ochami metadata group patch group-d614b918 --patch-method rfc6902 --data '[
	  {"op":"replace","path":"/osVersion","value":"ubuntu-24.04"}
	]'

	# Patch using JSON merge patch (RFC 7396)
	ochami metadata group patch group-d614b918 --patch-method rfc7396 --data '{"osVersion":"ubuntu-24.04"}'

	# Patch using dot notation (keyval)
	ochami metadata group patch group-d614b918 --patch-method keyval --set osVersion='ubuntu-24.04'

	# Patch using payload file
	ochami metadata group patch group-d614b918 -d @payload.json
	```

*set* [-e] [-f _format_] _uid_ < _file_++
*set* [-e] [-f _format_] -d @_file_ _uid_++
*set* [-e] [-f _format_] -d @- _uid_ < _file_++
*set* [-e] [-f _format_] -d _data_ _uid_
	Set the specification of a group identified by _uid_. The entire
	specification for the group is replaced with the specification that is
	passed.

	In the first and third forms of the command, data is read from standard
	input.

	In the second form of the command, a file containing the payload data is
	passed.

	In the fourth form of the command, the payload is passed raw on the command
	line.

	This command sends a PUT request to metadata-service's group endpoint.

	This command accepts the following options:

	*-e, --envelope*
		Use the envelope (advanced) API, preserving metadata, labels, and
		annotations, instead of the simple API. Without this
		flag, only the spec is sent and labels/annotations cannot be
		specified. See *SIMPLE VERSUS ADVANCED API* for details.

	*-d, --data* (_data_ | @_path_ | @-)
		Specify raw _data_ to send, the _path_ to a file to read payload data
		from, or to read the data from standard input (@-). The format of data
		read in any of these forms is JSON by default unless *-f* is specified
		to change it.

	*-f, --format-input* _format_
		Format of raw data being used by *-d* as the payload. Supported formats
		are:

		- _json_ (default)
		- _yaml_

	Examples:

	```
	# Set group details using YAML file
	ochami metadata group set group-d614b918 -d @group.yaml -f yaml

	# Set group details using JSON
	ochami metadata group set group-d614b918 -d '{
	  "metadata": {
	    "name": "compute-group"
	  },
	  "spec": {
	    "template":"#cloud-config\npackages:\n  - vim\n",
	    "metaData":{"role":"compute"}
	  }
	}'
	```

## instance

Manage instance information in the metadata service.

Subcommands for this command are as follows:

*add* [-e] [--update-existing] [-f _format_] < _file_++
*add* [-e] [--update-existing] [-f _format_] -d @_file_++
*add* [-e] [--update-existing] [-f _format_] -d @- < _file_++
*add* [-e] [--update-existing] [-f _format_] -d _data_
	Add one or more instance infos to metadata-service.

	In the first and third forms of the command, data is read from standard
	input.

	In the second form of the command, a file containing the payload data is
	passed.

	In the fourth form of the command, the payload is passed raw on the command
	line.

	This command sends one or more POST requests to metadata-service's instance
	info endpoint.

	This command accepts the following flags:

	*-e, --envelope*
		Use the envelope (advanced) API, preserving metadata, labels, and
		annotations, instead of the simple API. Without this
		flag, only the spec is sent and labels/annotations cannot be
		specified. See *SIMPLE VERSUS ADVANCED API* for details.

	*--update-existing*
		When an instance with the same name already exists, update it instead
		of creating a new instance. This prevents duplicate entries by first
		listing existing instances, then updating matches via their UID while
		only adding new instances. Works with both simple and envelope APIs.

	*-d, --data* (_data_ | @_path_ | @-)
		Specify raw _data_ to send, the _path_ to a file to read payload data
		from, or to read the data from standard input (@-). The format of data
		read in any of these forms is JSON by default unless *-f* is specified
		to change it.

	*-f, --format-input* _format_
		Format of raw data being used by stdin/*-d* as the payload. Supported
		formats are:

		- _json_ (default)
		- _json-pretty_
		- _yaml_

	Examples:

	```
	# Add instance info using JSON
	ochami metadata instance add -d '{
	  "metadata": {
	    "name": "x1000c0s0b0n0-instance"
	  },
	  "spec": {
	    "instance_id": "x1000c0s0b0n0",
	    "hostname": "nid001000.demo.cluster",
	    "local_hostname": "nid001000"
	  }
	}'

	# Add multiple instance infos using JSON array of resource envelopes
	ochami metadata instance add -d '[
	  {
	    "metadata": {
	      "name": "x1000c0s0b0n0-instance"
	    },
	    "spec": {
	      "instance_id": "x1000c0s0b0n0"
	    }
	  },
	  {
	    "metadata": {
	      "name": "x1000c0s0b0n1-instance"
	    },
	    "spec": {
	      "instance_id": "x1000c0s0b0n1"
	    }
	  }
	]'

	# Add multiple instance infos using YAML array of resource envelopes
	ochami metadata instance add -f yaml -d - <<'EOF'
	- metadata:
	    name: x1000c0s0b0n0-instance
	  spec:
	    instance_id: "x1000c0s0b0n0"
	- metadata:
	    name: x1000c0s0b0n1-instance
	  spec:
	    instance_id: "x1000c0s0b0n1"
	EOF

	# Add instance from YAML file
	ochami metadata instance add -d @instance.yaml -f yaml

	# Add multiple instances from file
	ochami metadata instance add -d @instances.json

	# Update existing instances instead of creating duplicates
	ochami metadata instance add --update-existing -d '{
	  "name": "x1000c0s0b0n0-instance",
	  "instance_id": "x1000c0s0b0n0",
	  "hostname": "nid001000.demo.cluster"
	}'

	# Update existing instances with envelope API (preserves labels/annotations)
	ochami metadata instance add --update-existing -e -d '{
	  "metadata": {
	    "name": "x1000c0s0b0n0-instance"
	  },
	  "spec": {
	    "instance_id": "x1000c0s0b0n0",
	    "hostname": "nid001000.demo.cluster"
	  }
	}'
	```

*delete* [--no-confirm] _uid_...
	Delete one or more instance infos identified by _uid_. Unless *--no-confirm*
	is passed, the user is asked to confirm deletion.

	If any _uid_ is blank, is "." or "..", contains "/", "?", or "#", in plain
	or percent-encoded form, or contains a malformed percent-escape, nothing is
	deleted and the command exits with a usage error.

	This command sends one or more DELETE requests to metadata-service's instance
	info endpoint.

	This command accepts the following options:

	*--no-confirm*
		Do not ask the user to confirm deletion. Use with caution.

	Examples:

	```
	# Delete an instance info
	ochami metadata instance delete instanceinfo-d614b918

	# Delete multiple instance infos
	ochami metadata instance delete instanceinfo-d614b918 instanceinfo-82c40109

	# Don't confirm deletion
	ochami metadata instance delete --no-confirm instanceinfo-d614b918
	```

*get* [-F _format_] _uid_
	Get details for an instance info identified by _uid_.

	This command sends a GET to metadata-service's instance info endpoint.

	This command accepts the following options:

	*-F, --format-output* _format_
		Output response data in specified _format_. Supported values are:

		- _json_ (default)
		- _json-pretty_
		- _yaml_

	Examples:

	```
	# Get info about an instance
	ochami metadata instance get instanceinfo-773d99bf

	# Get instance info in YAML format
	ochami metadata instance get instanceinfo-773d99bf -F yaml
	```

*list* [-F _format_]
	List instance infos known to metadata-service.

	This command sends a GET to metadata-service's instance info endpoint.

	This command accepts the following options:

	*-F, --format-output* _format_
		Output response data in specified _format_. Supported values are:

		- _json_ (default)
		- _json-pretty_
		- _yaml_

	Examples:

	```
	# List all instance infos
	ochami metadata instance list

	# List instance infos in YAML format
	ochami metadata instance list -F yaml
	```

*patch* ([--add _key_=_val_]... | [--remove _key_=_index_]... | [--set _key_=_val_]... | [--unset _key_]...) _uid_++
*patch* [-f _format_] [-p _patch_method_] -d @_file_ _uid_++
*patch* [-f _format_] [-p _patch_method_] -d @- _uid_ < _file_++
*patch* [-f _format_] [-p _patch_method_] _uid_ < _file_
	Using various patch methods, patch the specification for an existing instance
	info identified by _uid_.

	*IMPORTANT:* Only the spec portion of the resource can be patched.  Metadata
	(name, labels, annotations) and status are managed by the API.  Attempts to
	patch metadata or status fields will be ignored.

	In the first form of the command, at least one of *--add*, *--remove*,
	*--set*, or *--unset* is passed. Each of these flags can be specified more
	than once, but at least one of them must be passed in this form. This method
	uses add/remove/set/unset flags to perform the patch. For _key_, dot
	notation is used for subkeys (e.g. _key.subkey_).

	With only *--set* and *--unset*, the flags are sent as an RFC 7396 JSON Merge
	Patch. If *--add* or *--remove* is also passed, all of the flags are sent
	together as an RFC 6902 JSON Patch, which applies as a whole: if any operation
	fails, the service rejects the patch and changes nothing. A field left empty
	is usually absent from the stored spec, so it counts as missing.

	In the second through fourth forms of the command, patch data is supplied
	along with an optional *--patch-method* flag to specify the patch method.

	This command sends a PATCH request to metadata-service's instance info
	endpoint.

	This command accepts the following options:

	*--add* _key_[[._subkey_]...]=_val_
		Append value to an existing array field using an RFC 6902 add operation.
		Only can be used with key/value patch flags (automatic if any of
		*--add*/*--remove*/*--set*/*--unset* are specified).

		The array must already exist, and an empty array is usually absent from the
		stored spec. To add the first value, use *--set* with a JSON array instead
		(e.g. _key_='["_val_"]'). *--set* replaces the whole array, so only use it
		this way when the array is empty.

	*-d, --data* (_data_ | @_path_ | @-)
		Specify raw _data_ to send, the _path_ to a file to read payload data
		from, or to read the data from standard input (@-). The format of data
		read in any of these forms is JSON by default unless *-f* is specified
		to change it.

	*-f, --format-input* _format_
		Format of raw data being used by stdin/*-d* as the payload. Supported
		formats are:

		- _json_ (default)
		- _yaml_

	*-p, --patch-method* _patch_method_
		Specify patch method for patch data. Supported methods are:

		- _rfc7396_ (default): RFC 7396 JSON Merge Patch
		- _rfc6902_: RFC 6902 JSON Patch
		- _keyval_: key=value format using dot notation for subkeys

	*--remove* _key_[[._subkey_]...]=_index_
		Remove value at _index_ from array field using an RFC 6902 remove
		operation. Only can be used with key/value patch flags (automatic if any of
		*--add*/*--remove*/*--set*/*--unset* are specified).

	*--set* _key_[[._subkey_]...]=_val_
		Set key with its value, overwriting any previous value and creating the
		key and any missing parent keys. Only can be used with key/value patch
		flags (automatic if any of *--add*/*--remove*/*--set*/*--unset* are
		specified).

		If *--add* or *--remove* is also passed, the parent of the key must already
		exist. A _val_ of _null_ then sets the key to null instead of removing it,
		so use *--unset* to remove a key.

	*--unset* _key_[[._subkey_]...]
		Unset key (and its value). A key that doesn't exist is ignored. Only can be
		used with key/value patch flags (automatic if any of
		*--add*/*--remove*/*--set*/*--unset* are specified).

		If *--add* or *--remove* is also passed, the key must already exist.

	Examples:

	```
	# Patch using JSON patch (RFC 6902)
	ochami metadata instance patch instanceinfo-d614b918 --patch-method rfc6902 --data '[
	  {"op":"replace","path":"/hostname","value":"nid002000.demo.cluster"}
	]'

	# Patch using JSON merge patch (RFC 7396)
	ochami metadata instance patch instanceinfo-d614b918 --patch-method rfc7396 --data '{"hostname":"nid002000.demo.cluster"}'

	# Patch using dot notation (keyval)
	ochami metadata instance patch instanceinfo-d614b918 --set hostname='nid002000.demo.cluster'

	# Patch using payload file
	ochami metadata instance patch instanceinfo-d614b918 -d @payload.yaml -f yaml
	```

*set* [-e] [-f _format_] _uid_ < _file_++
*set* [-e] [-f _format_] -d @_file_ _uid_++
*set* [-e] [-f _format_] -d @- _uid_ < _file_++
*set* [-e] [-f _format_] -d _data_ _uid_
	Set the specification of an instance info identified by _uid_. The entire
	specification for the instance info is replaced with the specification that
	is passed.

	In the first and third forms of the command, data is read from standard
	input.

	In the second form of the command, a file containing the payload data is
	passed.

	In the fourth form of the command, the payload is passed raw on the command
	line.

	This command sends a PUT request to metadata-service's instance info endpoint.

	This command accepts the following options:

	*-e, --envelope*
		Use the envelope (advanced) API, preserving metadata, labels, and
		annotations, instead of the simple API. Without this
		flag, only the spec is sent and labels/annotations cannot be
		specified. See *SIMPLE VERSUS ADVANCED API* for details.

	*-d, --data* (_data_ | @_path_ | @-)
		Specify raw _data_ to send, the _path_ to a file to read payload data
		from, or to read the data from standard input (@-). The format of data
		read in any of these forms is JSON by default unless *-f* is specified
		to change it.

	*-f, --format-input* _format_
		Format of raw data being used by *-d* as the payload. Supported formats
		are:

		- _json_ (default)
		- _yaml_

	Examples:

	```
	# Set instance info using YAML file
	ochami metadata instance set instanceinfo-d614b918 -d @instance.yaml -f yaml

	# Set instance info using JSON
	ochami metadata instance set instanceinfo-d614b918 -d '{
	  "metadata": {
	    "name": "x1000c0s0b0n0-instance"
	  },
	  "spec": {
	    "instance_id": "x1000c0s0b0n0",
	    "hostname": "nid001000.demo.cluster"
	  }
	}'
	```

## peer

Manage WireGuard peer configurations in the metadata service.

Subcommands for this command are as follows:

*add* [-e] [-f _format_] < _file_++
*add* [-e] [-f _format_] -d @_file_++
*add* [-e] [-f _format_] -d @- < _file_++
*add* [-e] [-f _format_] -d _data_
	Add one or more WireGuard peers to metadata-service.

	In the first and third forms of the command, data is read from standard
	input.

	In the second form of the command, a file containing the payload data is
	passed.

	In the fourth form of the command, the payload is passed raw on the command
	line.

	This command sends one or more POST requests to metadata-service's WireGuard
	peer endpoint.

	This command accepts the following flags:

	*-e, --envelope*
		Use the envelope (advanced) API, preserving metadata, labels, and
		annotations, instead of the simple API. Without this
		flag, only the spec is sent and labels/annotations cannot be
		specified. See *SIMPLE VERSUS ADVANCED API* for details.

	*-d, --data* (_data_ | @_path_ | @-)
		Specify raw _data_ to send, the _path_ to a file to read payload data
		from, or to read the data from standard input (@-). The format of data
		read in any of these forms is JSON by default unless *-f* is specified
		to change it.

	*-f, --format-input* _format_
		Format of raw data being used by stdin/*-d* as the payload. Supported
		formats are:

		- _json_ (default)
		- _json-pretty_
		- _yaml_

	Examples:

	```
	# Add WireGuard peer using JSON
	ochami metadata peer add -d '{
	  "metadata": {
	    "name": "peer-nid001000"
	  },
	  "spec": {
	    "public_key": "xTIBA5rboUvnH4htodjb6e697QjLERt1NAB4mZqp8Dg=",
	    "allowed_ip": "10.42.1.1/32",
	    "description": "Peer for nid001000"
	  }
	}'

	# Add peer from YAML
	ochami metadata peer add -f yaml -d - <<'EOF'
	metadata:
	  name: peer-nid001000
	spec:
	  public_key: xTIBA5rboUvnH4htodjb6e697QjLERt1NAB4mZqp8Dg=
	  allowed_ip: 10.42.1.1/32
	  description: Compute node peer
	EOF

	# Add multiple WireGuard peers using JSON array of resource envelopes
	ochami metadata peer add -d '[
	  {
	    "metadata": {
	      "name": "peer-nid001000"
	    },
	    "spec": {
	      "public_key": "xTIBA5rboUvnH4htodjb6e697QjLERt1NAB4mZqp8Dg=",
	      "allowed_ip": "10.42.1.1/32"
	    }
	  },
	  {
	    "metadata": {
	      "name": "peer-nid001001"
	    },
	    "spec": {
	      "public_key": "yUJCB6sbcpVwoI5iupekc7f798RkMFSu2OBC5nArq9Eh=",
	      "allowed_ip": "10.42.1.2/32"
	    }
	  }
	]'

	# Add multiple WireGuard peers using YAML array of resource envelopes
	ochami metadata peer add -f yaml -d - <<'EOF'
	- metadata:
	    name: peer-nid001000
	  spec:
	    public_key: "xTIBA5rboUvnH4htodjb6e697QjLERt1NAB4mZqp8Dg="
	    allowed_ip: "10.42.1.1/32"
	- metadata:
	    name: peer-nid001001
	  spec:
	    public_key: "yUJCB6sbcpVwoI5iupekc7f798RkMFSu2OBC5nArq9Eh="
	    allowed_ip: "10.42.1.2/32"
	EOF

	# Add multiple peers from file
	ochami metadata peer add -d @peers.json
	```

*delete* [--no-confirm] _uid_...
	Delete one or more WireGuard peers identified by _uid_. Unless *--no-confirm*
	is passed, the user is asked to confirm deletion.

	If any _uid_ is blank, is "." or "..", contains "/", "?", or "#", in plain
	or percent-encoded form, or contains a malformed percent-escape, nothing is
	deleted and the command exits with a usage error.

	This command sends one or more DELETE requests to metadata-service's WireGuard
	peer endpoint.

	This command accepts the following options:

	*--no-confirm*
		Do not ask the user to confirm deletion. Use with caution.

	Examples:

	```
	# Delete a WireGuard peer
	ochami metadata peer delete wireguardpeer-d614b918

	# Delete multiple WireGuard peers
	ochami metadata peer delete wireguardpeer-d614b918 wireguardpeer-82c40109

	# Don't confirm deletion
	ochami metadata peer delete --no-confirm wireguardpeer-d614b918
	```

*get* [-F _format_] _uid_
	Get details for a WireGuard peer identified by _uid_.

	This command sends a GET to metadata-service's WireGuard peer endpoint.

	This command accepts the following options:

	*-F, --format-output* _format_
		Output response data in specified _format_. Supported values are:

		- _json_ (default)
		- _json-pretty_
		- _yaml_

	Examples:

	```
	# Get info about a WireGuard peer
	ochami metadata peer get wireguardpeer-773d99bf

	# Get WireGuard peer in YAML format
	ochami metadata peer get wireguardpeer-773d99bf -F yaml
	```

*list* [-F _format_]
	List WireGuard peers known to metadata-service.

	This command sends a GET to metadata-service's WireGuard peer endpoint.

	This command accepts the following options:

	*-F, --format-output* _format_
		Output response data in specified _format_. Supported values are:

		- _json_ (default)
		- _json-pretty_
		- _yaml_

	Examples:

	```
	# List all WireGuard peers
	ochami metadata peer list

	# List WireGuard peers in YAML format
	ochami metadata peer list -F yaml
	```

*patch* ([--add _key_=_val_]... | [--remove _key_=_index_]... | [--set _key_=_val_]... | [--unset _key_]...) _uid_++
*patch* [-f _format_] [-p _patch_method_] -d @_file_ _uid_++
*patch* [-f _format_] [-p _patch_method_] -d @- _uid_ < _file_++
*patch* [-f _format_] [-p _patch_method_] _uid_ < _file_
	Using various patch methods, patch the specification for an existing WireGuard
	peer identified by _uid_.

	*IMPORTANT:* Only the spec portion of the resource can be patched.  Metadata
	(name, labels, annotations) and status are managed by the API.  Attempts to
	patch metadata or status fields will be ignored.

	In the first form of the command, at least one of *--add*, *--remove*,
	*--set*, or *--unset* is passed. Each of these flags can be specified more
	than once, but at least one of them must be passed in this form. This method
	uses add/remove/set/unset flags to perform the patch. For _key_, dot
	notation is used for subkeys (e.g. _key.subkey_).

	With only *--set* and *--unset*, the flags are sent as an RFC 7396 JSON Merge
	Patch. If *--add* or *--remove* is also passed, all of the flags are sent
	together as an RFC 6902 JSON Patch, which applies as a whole: if any operation
	fails, the service rejects the patch and changes nothing. A field left empty
	is usually absent from the stored spec, so it counts as missing.

	In the second through fourth forms of the command, patch data is supplied
	along with an optional *--patch-method* flag to specify the patch method.

	This command sends a PATCH request to metadata-service's WireGuard peer
	endpoint.

	This command accepts the following options:

	*--add* _key_[[._subkey_]...]=_val_
		Append value to an existing array field using an RFC 6902 add operation.
		Only can be used with key/value patch flags (automatic if any of
		*--add*/*--remove*/*--set*/*--unset* are specified).

		The array must already exist, and an empty array is usually absent from the
		stored spec. To add the first value, use *--set* with a JSON array instead
		(e.g. _key_='["_val_"]'). *--set* replaces the whole array, so only use it
		this way when the array is empty.

	*-d, --data* (_data_ | @_path_ | @-)
		Specify raw _data_ to send, the _path_ to a file to read payload data
		from, or to read the data from standard input (@-). The format of data
		read in any of these forms is JSON by default unless *-f* is specified
		to change it.

	*-f, --format-input* _format_
		Format of raw data being used by stdin/*-d* as the payload. Supported
		formats are:

		- _json_ (default)
		- _yaml_

	*-p, --patch-method* _patch_method_
		Specify patch method for patch data. Supported methods are:

		- _rfc7396_ (default): RFC 7396 JSON Merge Patch
		- _rfc6902_: RFC 6902 JSON Patch
		- _keyval_: key=value format using dot notation for subkeys

	*--remove* _key_[[._subkey_]...]=_index_
		Remove value at _index_ from array field using an RFC 6902 remove
		operation. Only can be used with key/value patch flags (automatic if any of
		*--add*/*--remove*/*--set*/*--unset* are specified).

	*--set* _key_[[._subkey_]...]=_val_
		Set key with its value, overwriting any previous value and creating the
		key and any missing parent keys. Only can be used with key/value patch
		flags (automatic if any of *--add*/*--remove*/*--set*/*--unset* are
		specified).

		If *--add* or *--remove* is also passed, the parent of the key must already
		exist. A _val_ of _null_ then sets the key to null instead of removing it,
		so use *--unset* to remove a key.

	*--unset* _key_[[._subkey_]...]
		Unset key (and its value). A key that doesn't exist is ignored. Only can be
		used with key/value patch flags (automatic if any of
		*--add*/*--remove*/*--set*/*--unset* are specified).

		If *--add* or *--remove* is also passed, the key must already exist.

	Examples:

	```
	# Patch using JSON patch (RFC 6902)
	ochami metadata peer patch wireguardpeer-d614b918 --patch-method rfc6902 --data '[
	  {"op":"replace","path":"/allowed_ip","value":"10.42.2.1/32"}
	]'

	# Patch using JSON merge patch (RFC 7396)
	ochami metadata peer patch wireguardpeer-d614b918 --patch-method rfc7396 --data '{"allowed_ip":"10.42.2.1/32"}'

	# Patch using dot notation (keyval)
	ochami metadata peer patch wireguardpeer-d614b918 --set allowed_ip='10.42.2.1/32'

	# Patch using payload file
	ochami metadata peer patch wireguardpeer-d614b918 -d @payload.json
	```

*set* [-e] [-f _format_] _uid_ < _file_++
*set* [-e] [-f _format_] -d @_file_ _uid_++
*set* [-e] [-f _format_] -d @- _uid_ < _file_++
*set* [-e] [-f _format_] -d _data_ _uid_
	Set the specification of a WireGuard peer identified by _uid_. The entire
	specification for the WireGuard peer is replaced with the specification that
	is passed.

	In the first and third forms of the command, data is read from standard
	input.

	In the second form of the command, a file containing the payload data is
	passed.

	In the fourth form of the command, the payload is passed raw on the command
	line.

	This command sends a PUT request to metadata-service's WireGuard peer endpoint.

	This command accepts the following options:

	*-e, --envelope*
		Use the envelope (advanced) API, preserving metadata, labels, and
		annotations, instead of the simple API. Without this
		flag, only the spec is sent and labels/annotations cannot be
		specified. See *SIMPLE VERSUS ADVANCED API* for details.

	*-d, --data* (_data_ | @_path_ | @-)
		Specify raw _data_ to send, the _path_ to a file to read payload data
		from, or to read the data from standard input (@-). The format of data
		read in any of these forms is JSON by default unless *-f* is specified
		to change it.

	*-f, --format-input* _format_
		Format of raw data being used by *-d* as the payload. Supported formats
		are:

		- _json_ (default)
		- _yaml_

	Examples:

	```
	# Set WireGuard peer using YAML file
	ochami metadata peer set wireguardpeer-d614b918 -d @peer.yaml -f yaml

	# Set WireGuard peer using JSON
	ochami metadata peer set wireguardpeer-d614b918 -d '{
	  "metadata": {
	    "name": "peer-nid001000"
	  },
	  "spec": {
	    "public_key": "xTIBA5rboUvnH4htodjb6e697QjLERt1NAB4mZqp8Dg=",
	    "allowed_ip": "10.42.1.1/32"
	  }
	}'
	```

## service

Manage and check metadata-service itself.

Subcommands for this command are as follows:

*status* [-F _format_]
	Display status of the metadata service.

	This command sends a GET to metadata-service's health endpoint.

	This command accepts the following options:

	*-F, --format-output* _format_
		Output response data in specified _format_. Supported values are:

		- _json_ (default)
		- _json-pretty_
		- _yaml_

# AUTHOR

Written by Devon T. Bautista and maintained by the OpenCHAMI developers.

# SEE ALSO

*ochami*(1)

; Vim modeline settings
; vim: set tw=80 noet sts=4 ts=4 sw=4 syntax=scdoc:
