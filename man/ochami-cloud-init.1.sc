OCHAMI-CLOUD-INIT(1) "OpenCHAMI" "Manual Page for ochami-cloud-init"

# NAME

ochami-cloud-init - Communicate with the cloud-init server

# SYNOPSIS

ochami cloud-init defaults get [OPTIONS]++
ochami cloud-init defaults set [OPTIONS]++
ochami cloud-init group add [OPTIONS]++
ochami cloud-init group delete [OPTIONS] ([-d (_data_ | @_path_)] [-f _format_]) | _group_...++
ochami cloud-init group get [OPTIONS] raw [_id_...]++
ochami cloud-init group get [OPTIONS] config [_id_...]++
ochami cloud-init group get [OPTIONS] meta-data [_id_...]++
ochami cloud-init group render [OPTIONS] _group_ _id_++
ochami cloud-init render --template _file_ [--node _id_ | --metadata _file_] [OPTIONS]++
ochami cloud-init render --group _group_ [--node _id_] [--metadata _file_] [OPTIONS]++
ochami cloud-init render --full --node _id_ [OPTIONS]++
ochami cloud-init render --bundle _dir_ [OPTIONS]++
ochami cloud-init group set [OPTIONS]++
ochami cloud-init node get group [OPTIONS] _group_ _id_...++
ochami cloud-init node get meta-data [OPTIONS] _id_...++
ochami cloud-init node get user-data [OPTIONS] _id_...++
ochami cloud-init node get vendor-data [OPTIONS] _id_...++
ochami cloud-init node set [OPTIONS]++
ochami cloud-init service status [OPTIONS]++
ochami cloud-init service version [OPTIONS]

# DATA STRUCTURE

cloud-init uses different data structures in its API, depending on the endpoint.

## CLUSTER DEFAULTS

Certain values can be set to be used as fallback (default) values if not set by
any group or node. This structure is used with the
*/cloud-init/admin/cluster-defaults* endpoint.

An example of a structure of default values in JSON format is:

```
{
  "availability-zone": "string",
  "base-url": "http://demo.openchami.cluster:8081/cloud-init",
  "boot-subnet": "string",
  "cloud_provider": "string",
  "cluster-name": "demo",
  "nid-length": 3,
  "public-keys": [
    "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIMLtQNuzGcMDatF+YVMMkuxbX2c5v2OxWftBhEVfFb+U user1@demo-head",
    "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIB4vVRvkzmGE5PyWX2fuzJEgEfET4PRLHXCnD1uFZ8ZL user2@demo-head"
  ],
  "region": "string",
  "short-name": "nid",
  "wg-subnet": "string"
}
```

## GROUP DATA

Group data contains, unsurprisingly, data for a group.

This structure is used for the */cloud-init/admin/groups* family of endpoints.

It has a *name* and *description* describing the group itself. There is also
*file* which contains the cloud-init configuration file for the group, which can
either be encoded plainly (*"encoding": "plain"*) or via base64 (*"encoding":
"base64"*). *content* contains the actual cloud-init configuration contents,
formatted as the value of *encoding*. *meta-data* contains key-value pairs
representing variables for the group that can be used in cloud-init configs if
it uses Jinja2 templating.

An example of a group data structure in JSON format:

```
{
  "description": "The compute group",
  "file": {
    "content": "IyMgdGVtcGxhdGU6IGppbmphCiNjbG91ZC1jb25maWcKbWVyZ2VfaG93OgotIG5hbWU6IGxpc3QKICBzZXR0aW5nczogW2FwcGVuZF0KLSBuYW1lOiBkaWN0CiAgc2V0dGluZ3M6IFtub19yZXBsYWNlLCByZWN1cnNlX2xpc3RdCnVzZXJzOgogIC0gbmFtZTogcm9vdAogICAgc3NoX2F1dGhvcml6ZWRfa2V5czoge3sgZHMubWV0YV9kYXRhLmluc3RhbmNlX2RhdGEudjEucHVibGljX2tleXMgfX0KZGlzYWJsZV9yb290OiBmYWxzZQo=",
    "encoding": "base64",
    "filename": "cloud-config.yaml"
  },
  "meta-data": {
    "foo": "bar"
  },
  "name": "compute"
}
```

## NODE META-DATA

Node-specific meta-data is used with the
*/cloud-init/impersonation/{id}/meta-data* and */cloud-init/meta-data*
endpoints. The structure represents all of the cloud-init meta-data for a
specific node, aggregated from group- and node-specific configs.

An example in JSON format is:

```
{
  "cluster-name": "demo",
  "hostname": "compute-1.demo.openchami.cluster",
  "instance-data": {
    "v1": {
      "availability-zone": "string",
      "cloud-name": "string",
      "cloud-provider": "string",
      "hostname": "string",
      "instance-id": "string",
      "instance-type": "string",
      "local-hostname": "string",
      "local-ipv4": "string",
      "public-keys": [
        "AAA[..snip...] user1@demo.openchami.cluster"
      ],
      "region": "string",
      "vendor-data": {
        "cabinet": "string",
        "cloud-init-base-url": "string",
        "cluster_name": "demo",
        "groups": {
          "compute": {
            "description": "The compute group"
          },
        },
        "location": "string",
        "nid": 0,
        "rack": "string",
        "role": "string",
        "sub-role": "string",
        "version": "string"
      }
    }
  },
  "instance-id": "string",
  "local-hostname": "compute-1"
}
```

## NODE USER-DATA

Node-specific user-data is used with the
*/cloud-init/impersonation/{id}/user-data* and */cloud-init/user-data*
endpoints. In the OpenCHAMI cloud-init server, user-data is always empty and is
not used.

For example, any node that requests its user-data will get the following back:

```
#cloud-config
```

## NODE VENDOR-DATA

Node-specific vendor-data is used with the
*/cloud-init/impersonation/{id}/vendor-data* and */cloud-init/vendor-data*
endpoints. In the OpenCHAMI cloud-init server, the purpose of vendor-data is to
generate a list of group data to include for the node.

For instance, if a node is a member of the *compute* and *slurm* groups and it
requests its vendor-data, the following cloud-init data is returned:

```
#include
http://172.16.0.254:8081/cloud-init/compute.yaml
http://172.16.0.254:8081/cloud-init/slurm.yaml
```

# GLOBAL FLAGS

The *cloud-init* command accepts the following global flags:

*--uri* _uri_
	Specify either the absolute base URI for the service (e.g.
	_https://foobar.openchami.cluster:8443/hsm/v2_) or a relative base path for
	the service (e.g. _/hsm/v2_). If an absolute URI is specified, this
	completely overrides any value set with the *--cluster-uri* flag or
	*cluster.uri* in the config file for the cluster. If using an absolute URI,
	it should contain the desired service's base path. If a relative path is
	specified (with or without the leading forward slash), then this value
	overrides the service's default base path and is appended to the cluster's
	base URI (set with the *--cluster-uri* flag or the *cluster.uri* cluster
	config option), which is required to be set if a relative path is used here.

	See *ochami*(1) for *--cluster-uri* and *ochami-config*(5) for details on
	cluster configuration options.

# COMMANDS

## defaults

Get and set cloud-init cluster-wide defaults. See *CLUSTER DEFAULTS* for details
on the data structure used with this command.

Subcommands for this command are as follows:

*get* [-F _format_]
	Aliases: *list*

	Get cluster-wide default meta-data.

	This command accepts the following options:

	*-F, --format-output* _format_
		Format the response output as _format_.

		Supported values are:

		- _json_ (default)
		- _json-pretty_
		- _yaml_

*set* [-f _format_] < _file_++
*set* [-f _format_] -d @_file_++
*set* [-f _format_] -d @- < _file_++
*set* [-f _format_] -d _data_
	Set cluster-wide default meta-data, overwriting and previously set values.

	In the first and third forms of the command, data is read from standard
	input.

	In the second form of the command, a file containing the payload data is
	passed.

	In the fourth form of the command, the payload is passed raw on the command
	line.

	This command sends a POST to the *cloud-init/admin/cluster-defaults*
	endpoint.

	This command accepts the following flags:

	*-d, --data* (_data_ | @_path_ | @-)
		Specify raw _data_ to send, the _path_ to a file to read payload data
		from, or to read the data from standard input (@-). The format of data
		read in any of these forms is JSON by default unless *-f* is specified
		to change it.

	*-f, --format-input* _format_
		Format of raw data being used by *-d* as the payload. Supported formats
		are:

		- _json_ (default)
		- _json-pretty_
		- _yaml_

## group

Get and manage cloud-init group data.

Subcommands for this command are as follows:

*add* [-f _format_] < _file_
*add* [-f _format_] -d @_file_++
*add* [-f _format_] -d @- < _file_++
*add* [-f _format_] -d _data_
	Add one or more new cloud-init groups. This command only accepts an array of
	group data (see *GROUP DATA*) and uses the *name* field to determine how to
	name the new group.

	In the first and third forms of the command, data is read from standard
	input.

	In the second form of the command, a file containing the payload data is
	passed.

	In the fourth form of the command, the payload is passed raw on the command
	line.

	If the *name* field of any group is blank, is "." or "..", contains "/",
	"?", or "#", in plain or percent-encoded form, or contains a malformed
	percent-escape, nothing is sent and the command exits with a usage error.

	This command sends a POST to the */cloud-init/admin/groups* endpoint.

	This command accepts the following flags:

	*-d, --data* (_data_ | @_path_ | @-)
		Specify raw _data_ to send, the _path_ to a file to read payload data
		from, or to read the data from standard input (@-). The format of data
		read in any of these forms is JSON by default unless *-f* is specified
		to change it.

	*-f, --format-input* _format_
		Format of raw data being used by *-d* as the payload. Supported formats
		are:

		- _json_ (default)
		- _json-pretty_
		- _yaml_

*delete* [--no-confirm] _group_name_...++
*delete* [--no-confirm] [-f _format_] -d @_file_++
*delete* [--no-confirm] [-f _format_] -d @- < _file_++
*delete* [--no-confirm] [-f _format_] -d _data_
	Delete one or more cloud-init groups, identified by one or more _group_name_
	arguments or *name* fields in payload data.

	In the first form of the command, the groups to delete are specified by
	their names on the command line.

	In the second form of the command, a file containing the payload data is
	passed.

	In the third form of the command, the payload data is read from standard
	input.

	In the fourth form of the command, the payload is passed raw on the command
	line.

	If any group name, whether from the payload or the command line, is blank,
	is "." or "..", contains "/", "?", or "#", in plain or percent-encoded form,
	or contains a malformed percent-escape, nothing is deleted and the command
	exits with a usage error.

	This command sends one or more DELETE requests to the
	*/cloud-init/admin/groups* endpoint.

	This command accepts the following flags:

	*-d, --data* (_data_ | @_path_ | @-)
		Specify raw _data_ to send, the _path_ to a file to read payload data
		from, or to read the data from standard input (@-). The format of data
		read in any of these forms is JSON by default unless *-f* is specified
		to change it.

		Cannot be used with _group_name_ arguments.

	*--no-confirm*
		Do not ask the user to confirm deletion. Use with caution.

	*-f, --format-input* _format_
		Format of raw data being used by *-d* as the payload. Supported formats
		are:

		- _json_ (default)
		- _json-pretty_
		- _yaml_

*get*
	Aliases: *list*

	Get cloud-init group data.

	If any _group_name_ is blank, is "." or "..", contains "/", "?", or "#", in
	plain or percent-encoded form, or contains a malformed percent-escape,
	nothing is requested and the command exits with a usage error.

	Commands under this one send one or more GET requests to the
	*/cloud-init/admin/groups* or */cloud-init/admin/groups/{id}* endpoints.

	This command has the following subcommands:

	*config* [--header _when_] [_group_name_...]
		Print the cloud-init config file for one or more groups, identified by
		one or more _group_name_ arguments. If none are passed, the
		configurations for all known groups are printed.

		If more than one is printed, a header is printed for each that
		identifies which ID each belongs to, as well as how many configs are
		being printed. This behavior can be modified with the *--header* flag.
		An example of the header is:

		```
		(1/5) group=compute
		```

		*1* is the index being printed, *5* is the total that are being printed,
		and *compute* is the id of the group being printed.

		This command accepts the following flags:

		*--header* _when_
			When to print headers. Supported values are:

			- _always_
			- _multiple_ (default)
			- _never_

			A value of _multiple_  means that the headers will only be printed
			when there are more than one items in the output.

	*meta-data* [-F _format_] [_group_name_...]
		Print the meta-data keys and values for one or more groups, identified
		by one or more _group_name_ arguments. If none are passed, the meta-data
		for all known groups is printed.

		The output is an array of objects each with two keys: *name* and
		*meta-data*, for example, in JSON format:

		```
		[
			{
				"name": "group1",
				"meta-data": {
					"foo": "bar"
				}
			},
			...
		]
		```

		This command accepts the following flags:

		*-F, --format-output* _format_
			Format the response output as _format_.

			Supported values are:

			- _json_ (default)
			- _json-pretty_
			- _yaml_

	*raw* [-F _format_] [_group_name_...]
		Print the raw group data for one or more groups, identified by one or
		more _group_name_ arguments. If none are passed, the raw data for all
		known groups is printed. The data returned is an array of group data
		objects (see *GROUP DATA*).

		This command accepts the following flags:

		*-F, --format-output* _format_
			Format the response output as _format_.

			Supported values are:

			- _json_ (default)
			- _json-pretty_
			- _yaml_

*render* _group_name_ _node_id_
	Compatibility form of *ochami cloud-init render --group* _group_name_
	*--node* _node_id_. Prefer the top-level *render* command for new usage.
	Requires both positional arguments and fetches both the node-specific group
	template and node metadata from the service. Retains the original
	*--extra-vars* and *--format-input* options. New source-selection flags
	(*--template*, *--metadata*, *--group*, and *--node*) belong only to
	*ochami cloud-init render*. Both commands use the gojinja rendering profile
	documented below.

*set* [-f _format_] < _file_++
*set* [-f _format_] -d @_file_++
*set* [-f _format_] -d @- < _file_++
*set* [-f _format_] -d _data_
	Set cloud-init group data for one or more groups, creating the group if
	non-existent or overwriting group data if the group exists. This command
	only accepts an array of group data (see *GROUP DATA*) and uses the *name*
	field to determine which groups to update.

	In the first and third forms of the command, data is read from standard
	input.

	In the second form of the command, a file containing the payload data is
	passed. This is convenient for dealing with many cloud-init configurations
	at once.

	In the fourth form of the command, the payload is passed raw on the command
	line. This data is passed raw to the server.

	If the *name* field of any group is blank, is "." or "..", contains "/",
	"?", or "#", in plain or percent-encoded form, or contains a malformed
	percent-escape, nothing is sent and the command exits with a usage error.

	This command sends a PUT to the */cloud-init/admin/groups* endpoint.

	This command accepts the following options:

	*-d, --data* (_data_ | @_path_ | @-)
		Specify raw _data_ to send, the _path_ to a file to read payload data
		from, or to read the data from standard input (@-). The format of data
		read in any of these forms is JSON by default unless *-f* is specified
		to change it.

	*-f, --format-input* _format_
		Format of raw data being used by *-d* as the payload. Supported formats
		are:

		- _json_ (default)
		- _json-pretty_
		- _yaml_

## node

Get and manage cloud-init node data.

Subcommands for this command are as follows:

*get*
	Aliases: *list*

	Get cloud-init node data.

	If any _node_id_ or _group_name_ is blank, is "." or "..", contains "/",
	"?", or "#", in plain or percent-encoded form, or contains a malformed
	percent-escape, nothing is requested and the command exits with a usage
	error.

	This command has the following subcommands:

	*group* [--header _when_] _node_id_ _group_name_...
		Print the cloud-init group data for _node_id_ for each group
		_group_name_ that it is a member of.

		If more than one is printed, a header is printed for each that
		identifies which group and node ID combination is being printed, as well
		as how many configs are being printed. This behavior can be modified
		with the *--header* flag. An example of the header
		is:

		```
		--- (1/5) node=x3000c0s0b0n0 group=compute
		```

		*1* is the index being printed and *5* is the total that are being
		printed. *node=x3000c0s0b0n0 group=compute* means that the config being
		printed is the group *compute* config for node *x3000c0s0b0n0*.

		This command accepts the following flags:

		*--header* _when_
			When to print headers. Supported values are:

			- _always_
			- _multiple_ (default)
			- _never_

			A value of _multiple_  means that the headers will only be printed
			when there are more than one items in the output.

	*meta-data* [-F _format_] _node_id_...
		Print the meta-data keys and values for one or more nodes, identified by
		_node_id_. At least one _node_id_ is required. The result of this
		command is an array of node meta-data structures (see *NODE META-DATA*).

		This command sends a GET to the
		*/cloud-init/admin/impersonation/{id}/meta-data* endpoint.

		This command accepts the following flags:

		*-F, --format-output* _format_
			Format the response output as _format_.

			Supported values are:

			- _json_ (default)
			- _json-pretty_
			- _yaml_

	*user-data* [--header _when_] _node_id_...
		Print the user-data for one or more nodes, identified by _node_id_. At
		least one _node_id_ is required. The result of this command is
		cloud-init user-data (see *NODE USER-DATA*).

		If more than one is printed, a header is printed for each that
		identifies which ID each belongs to, as well as how many configs are
		being printed. This behavior can be modified with the *--header* flag.
		An example of the header is:

		```
		(1/5) node=x3000c0s0b0n0
		```

		*1* is the index being printed, *5* is the total that are being printed,
		and *x3000c0s0b0n0* is the id of the node being printed.

		This command accepts the following flags:

		*--header* _when_
			When to print headers. Supported values are:

			- _always_
			- _multiple_ (default)
			- _never_

			A value of _multiple_  means that the headers will only be printed
			when there are more than one items in the output.

	*vendor-data* [--header _when_] _node_id_...
		Print the vendor-data for one or more nodes, identified by _node_id_. At
		least one _node_id_ is required. The result of this command is
		cloud-init user-data (see *NODE VENDOR-DATA*).

		If more than one is printed, a header is printed for each that
		identifies which ID each belongs to, as well as how many configs are
		being printed. This behavior can be modified with the *--header* flag.
		An example of the header is:

		```
		(1/5) node=x3000c0s0b0n0
		```

		*1* is the index being printed, *5* is the total that are being printed,
		and *x3000c0s0b0n0* is the id of the node being printed.

		This command accepts the following flags:

		*--header* _when_
			When to print headers. Supported values are:

			- _always_
			- _multiple_ (default)
			- _never_

			A value of _multiple_  means that the headers will only be printed
			when there are more than one items in the output.

*set* [-f _format_] < _file_++
*set* [-f _format_] -d @_file_++
*set* [-f _format_] -d @- < _file_++
*set* [-f _format_] -d _data_
	Set node-specific meta-data for one or more nodes. This command only accepts
	an array of instance info (see *INSTANCE INFO*) and uses the *id* field to
	determine which nodes whose data to set.

	In the first and third forms of the command, data is read from standard
	input.

	In the second form of the command, a file containing the payload data is
	passed. This is convenient for dealing with many cloud-init node instance
	info at once.

	In the fourth form of the command, the payload is passed raw on the command
	line. This data is passed raw to the server.

	If the *id* field of any item is blank, is "." or "..", contains "/", "?",
	or "#", in plain or percent-encoded form, or contains a malformed
	percent-escape, nothing is sent and the command exits with a usage error.

	This command sends a PUT to the */cloud-init/admin/instance-info/{id}*
	endpoint for each *{id}*.

	This command accepts the following options:

	*-d, --data* (_data_ | @_path_ | @-)
		Specify raw _data_ to send, the _path_ to a file to read payload data
		from, or to read the data from standard input (@-). The format of data
		read in any of these forms is JSON by default unless *-f* is specified
		to change it.

	*-f, --format-input* _format_
		Format of raw data being used by *-d* as the payload. Supported formats
		are:

		- _json_ (default)
		- _json-pretty_
		- _yaml_

## render

*render* (--template _file_ | --group _group_ [--node _node_] | --full --node _node_ | --bundle _dir_) [OPTIONS]
	Render cloud-init data locally: one template from a file or the service,
	or with *--full*, everything a node receives. This command is a
	troubleshooting tool. It accepts no positional arguments.

	Select exactly one template source: *--template* or *--group*. A local
	template can use *--metadata* _file_, *--node* _node_ for live metadata,
	or empty metadata when both are omitted. With a local template, *--node*
	and *--metadata* cannot be combined.

	With *--group* and no *--node*, fetch the raw stored template through
	*/cloud-init/admin/groups/{group}*. Its *file.content* is used directly for
	*plain* encoding or decoded once for *base64*. Unsupported encodings and
	malformed content return _CodePayload_. A group without template content
	returns successfully with a warning. Rendering metadata comes from
	*--metadata* or an empty mapping. Stored group metadata is not merged.

	With *--group* and *--node*, select the impersonated group configuration for
	that node. By default, node metadata is also fetched. Specifying *--metadata*
	replaces the rendering variables and skips that metadata request. The node
	still selects the template. The node must be a member of the group.

	Metadata files contain a YAML or JSON mapping without a *ds* wrapper. The
	renderer exposes it as *ds.meta_data*. Entirely local mode does not construct
	a service client, resolve service URIs, handle tokens, or send HTTP requests.
	Global configuration and logging still apply. Use *--ignore-config* for an
	isolated test. An empty local template renders normally.

	Raw group selection does not establish membership or applicability to a
	node. Endpoint selection depends only on *--node*: metadata never infers a
	node, and failed impersonation requests never fall back to stored content.

	Only one template is rendered per invocation. Its directory does not become
	a loader root for includes or imports.

	Templates are rendered with gojinja using cloud-init's Jinja profile, as
	cloud-init 26.2 renders a template part on a node. cloud-init renders only
	parts that begin with *## template: jinja*. That header line is removed
	before rendering, and syntax errors report lines of the original template.
	A template without the header is still rendered, with a warning that a node
	would use it verbatim. Other header types, such as *basic*, are rejected.

	The environment is sandboxed, without HTML autoescaping. Block trimming
	(*trim_blocks*) is enabled, newlines are LF, and the final source newline is
	kept. Only the *do* extension is available, so *break* and *continue* are
	syntax errors, as on a node. An undefined variable prints as
	*CI_MISSING_JINJA_VAR/*_name_, and a warning lists the undefined names. A
	template that fails to render would be skipped by cloud-init on a node.
	Host environment access is disabled and no filesystem template loader is
	configured. Compatibility is tested against the supported cloud-init
	template corpus, rather than every Jinja2 feature. Older cloud-init
	releases can render differently.

	Variables follow cloud-init's instance data. Metadata is exposed as
	*ds.meta_data*, and the standardized *v1* keys that cloud-init's NoCloud
	datasource derives from metadata are added, such as *v1.instance_id*,
	*v1.local_hostname*, *v1.cloud_name*, *v1.availability_zone*, *v1.region*,
	and *v1.public_ssh_keys*. Keys that only a booted node knows, such as
	*v1.distro* and *sys_info*, are absent. Pass a node's own
	*/run/cloud-init/instance-data-sensitive.json* with *--instance-data* to
	render with all of them. Every mapping is ordered by sorted keys, including
	nested mappings and mappings inside lists. A key
	containing a Jinja operator also has an alias with underscores, so
	*ds.meta_data.local_hostname* reads *local-hostname*. The children of a
	version key such as *v1* are copied to the enclosing mapping. JSON integer
	and floating-point values remain distinct. Extra variables replace top-level
	values without deep merging. An extra variable called *ds* replaces the
	complete metadata wrapper.

	Empty or null variable documents are empty mappings. Other documents must
	be mappings. YAML is read as cloud-init reads it, with PyYAML's YAML 1.1
	rules: *yes*, *on*, and *off* are booleans, *0644* is octal, *1:20* is base
	60, and dates are timestamps. Duplicate keys keep the last value, and tabs
	are rejected where PyYAML rejects them. Scalar keys become strings, so a
	*yes* key reads as *true*. Recursive aliases, custom YAML tags, multiple
	documents, and integers outside signed 64-bit range are rejected. YAML
	aliases and merge keys are resolved, with explicit keys overriding merged
	values.

	Output is written verbatim after rendering succeeds. Template errors do
	not print partial configuration. Compared with the former Gonja renderer,
	whitespace, undefined values, and Jinja2 operations can produce different
	output. Template failures and output write errors return _CodePayload_.

	*Full rendering.* With *--full* and *--node*, fetch the node's vendor-data,
	user-data, and metadata through the impersonation API, and process them as
	cloud-init does on the node. Each vendor-data include of the form
	_base_*/*_group_*.yaml* is fetched as the node's impersonated group
	template, because the node's own requests identify it by address. Other
	include URLs are reported as unresolved and skipped. Jinja template parts
	are rendered, cloud-config parts are merged with cloud-init's mergers and
	any *merge_how* setting, and user cloud-config is merged over vendor
	cloud-config. *vendor_data.enabled* and *vendor_data.disabled_handlers* in
	user-data are honored. A failed include makes cloud-init abort processing
	that data, which is reported, as are parts a node would skip. Shell
	scripts and boothooks are listed, not run. The output is the merged
	cloud-config, without the node's system configuration. *--user-data* and
	*--instance-data* replace the node's user-data and metadata.

	ochami's engine does not process MIME multipart data, cloud-config
	archives, JSON patches, or part handlers, and reports them as unsupported.
	The cloud-init engine processes them, apart from part handlers, which load
	Python code from the data and are never run.

	*Engines.* ochami renders with its internal engine by default. It follows
	cloud-init 26.2 and is checked against it. To render with a real cloud-init
	instead, pass *--engine cloud-init*, *--cloud-init* _path_, or
	*--cloud-init-python* _path_, or set *cloud-init.delegate-render* (see
	*ochami-config*(5)). Templates are rendered with *cloud-init devel render*,
	run from a private directory with relative file arguments. _path_ can be a
	wrapper that accepts cloud-init's arguments, such as a script that runs
	cloud-init in the image a node boots:

	```
	#!/bin/sh
	exec podman run --rm -v "$PWD:$PWD:Z" -w "$PWD" registry.example/compute:latest cloud-init "$@"
	```

	A full render runs entirely in cloud-init when a Python interpreter that
	imports cloud-init is found, from *--cloud-init-python*, the configuration,
	or the shebang of *--cloud-init*. Otherwise cloud-init renders each template
	and ochami merges the parts, with a warning. A template without the
	*## template: jinja* header is printed unchanged by the cloud-init engine,
	as a node uses it.

	When cloud-init is requested by a flag and cannot run, the command fails
	with _CodeConfig_ before reading any input. When it is requested only by the
	environment or configuration, ochami warns and uses its internal engine.

	*Comparison.* *--compare* renders with both engines and prints cloud-init's
	output. When the results differ, a unified diff is written to standard
	error and the command fails with _CodeGeneric_. A full render compares the
	merged configuration by value and type, and each part's status unless a
	part is unsupported or unresolved. Both engines render the same gathered
	inputs.

	*Bundles.* *--export-bundle* _dir_ writes the gathered inputs to a new
	directory: the template or the node's data and fetched includes, the
	instance data, a manifest, and *ochami_render.py* with *run.sh*, which render
	the bundle with cloud-init's own code wherever cloud-init and python3 are
	installed, such as on a node. *--no-render* stops after writing it.
	*--bundle* _dir_ renders a bundle again without contacting the service, with
	either engine. The directory is created with mode 0700 and its files with
	mode 0600.

	Bundles can contain sensitive node metadata and extra variables, such as SSH
	keys. They never contain tokens or other credentials.

	Service inputs use GET requests to these endpoints as needed:

	- */cloud-init/admin/groups/{group}* for raw stored template selection without *--node*.
	- */cloud-init/admin/impersonation/{id}/{group}.yaml* for group selection with *--node*, and for each include with *--full*.
	- */cloud-init/admin/impersonation/{id}/meta-data* when *--node* supplies live metadata.
	- */cloud-init/admin/impersonation/{id}/vendor-data* and */cloud-init/admin/impersonation/{id}/user-data* with *--full*.

	See *RENDERING EXAMPLES* for example usage.

	This command accepts the following options:

	*--bundle* _dir_
		Render a bundle written by *--export-bundle*. Mutually exclusive with
		the other input options and *--extra-vars*.

	*--cloud-init* _path_
		Run this cloud-init executable or wrapper. Selects the cloud-init
		engine. Defaults to *OCHAMI_CLOUD_INIT_PATH* or *cloud-init.path*.

	*--cloud-init-python* _path_
		Use this Python interpreter, which must import cloud-init, for exact full
		rendering. Selects the cloud-init engine. Defaults to
		*OCHAMI_CLOUD_INIT_PYTHON* or *cloud-init.python*.

	*--compare*
		Render with both engines, print cloud-init's output, and fail with a
		diff when they differ. Requires a cloud-init. Mutually exclusive with
		*--engine*.

	*--engine* (_internal_ | _cloud-init_)
		Choose the rendering engine. The default is _cloud-init_ when
		*cloud-init.delegate-render* is true, and otherwise _internal_.

	*-e, --extra-vars* (_extra-vars_ | @_path_ | @-)
		Specify _extra-vars_ to be passed to the template, the _path_ to a
		file to read extra variables from, or to read the extra variables from
		standard input (@-). The format of the extra variables read in any of
		these forms is JSON by default unless *-f* is specified to change it.

		For example, given the following cloud-init template and assuming that
		node *x3000c0s0b100n0* belongs to a *test* SMD group:

		```
		## template: jinja
		#cloud-config
		# v1.variant={{ v1.variant }}
		{% if v1.variant == 'suse' %}
		{% set def_dir = '/foo' %}
		{% else %}
		{% set def_dir = '/bar' %}
		{% endif %}
		write_files:
		  - content: |
			   my stuff
			path: {{ def_dir }}/myfile
			permissions: '0644'
			owner: 'root:root'
		```

		Running

		```
		ochami cloud-init render -e '{"v1":{"variant":"suse"}}' --group test --node x3000c0s0b100n0
		```

		will render:

		```
		#cloud-config
		# v1.variant=suse
		write_files:
		  - content: |
			   my stuff
			path: /foo/myfile
			permissions: '0644'
			owner: 'root:root'
		```

		while running

		```
		ochami cloud-init render -e '{"v1":{"variant":"rhel"}}' --group test --node x3000c0s0b100n0
		```

		will render:

		```
		#cloud-config
		# v1.variant=rhel
		write_files:
		  - content: |
			   my stuff
			path: /bar/myfile
			permissions: '0644'
			owner: 'root:root'
		```

	*--export-bundle* _dir_
		Also write the gathered inputs to the new or empty directory _dir_.

	*-f, --format-input* _format_
		Format of the extra variables being used by *-e*. Supported formats are:

		- _json_ (default)
		- _json-pretty_
		- _yaml_

	*--full*
		Render everything the node selected by *--node* receives, or the full
		bundle given by *--bundle*. Mutually exclusive with *--template* and
		*--group*.

	*--group* _group_
		Select the stored group template, or the node's impersonated template
		when *--node* is supplied. Mutually exclusive with *--template*.

	*--instance-data* (_path_ | -)
		Render with a node's complete instance data, such as
		*/run/cloud-init/instance-data-sensitive.json*, instead of metadata.
		Mutually exclusive with *--metadata*. Extra variables still apply.

	*--metadata* (_path_ | -)
		Read rendering metadata from a local YAML or JSON file, or stdin when
		_path_ is *-*. Accepted with either template source. Metadata is always
		read as YAML (which accepts JSON), independently of *--format-input*.

	*--no-render*
		With *--export-bundle*, write the bundle without rendering.

	*--node* _node_
		Select the node's group template and, unless *--metadata* replaces it,
		fetch node metadata. With *--template*, fetch metadata only.

	*--template* (_path_ | -)
		Read a local template verbatim, or stdin when _path_ is *-*. Mutually
		exclusive with *--group*. Metadata defaults to an empty mapping.

	*--user-data* (_path_ | -)
		With *--full*, use this user-data instead of the node's.

	At most one of *--template -*, *--metadata -*, *--instance-data -*,
	*--user-data -*, and *--extra-vars @-* may read stdin. Invalid
	combinations return _CodeUsage_. Input-file, decoding, and template errors
	return _CodePayload_.

## service

Manage and check cloud-init itself.

Subcommands for this command are as follows:

*status* [-F _format_] [-q | --api]
	Get cloud-init's status.

	Without *--api*, prints that cloud-init is running to stdout if it is, or an
	error to stdout if not. If *-q* is passed, no output is printed to stdout
	and the command exits with a status code of 0 if cloud-init is running, 6 if
	it responds unsuccessfully, and 7 if it can't be reached.

	Passing *--api* will print the cloud-init server's version and OpenAPI
	specification, respectively. These flags cannot be passed along with *-q*.

	This command sends a GET to status endpoints under cloud-init.

	This command accepts the following options:

	*--api*
		Print out cloud-init's OpenAPI specification.

		This flag is mutually exclusive with *-q*.

	*-F, --format-output* _format_
		Output response data in specified _format_. Supported values are:

		- _json_ (default)
		- _yaml_

	*-q, --quiet*
		Do not print any output. Exit with an exit status of 0 if cloud-init is
		running, 6 if it responds unsuccessfully, and 7 if it can't be reached.
		*ochami* determines if cloud-init is running by sending a GET to
		cloud-init's version endpoint and checking if the response was
		successful (< 400).

		This flag is mutually exclusive with *--api*.

*version* [-F _format_]
	Get cloud-init's version.

	This command sends a GET to cloud-init's version endpoint.

	This command accepts the following options:

	*-F, --format-output* _format_
		Output response data in specified _format_. Supported values are:

		- _json_ (default)
		- _yaml_

# RENDERING EXAMPLES

The following examples inspect cloud-init data without changing service state.
Use *--ignore-config* for entirely local commands. Service-backed commands use
the ordinary cluster configuration and authentication, or explicit global
flags such as *--uri*, *--token*, and *--cacert*.

## Local template

Render a Jinja template with a YAML or JSON metadata mapping. The mapping is
available at *ds.meta_data*, and ochami derives the usual NoCloud *v1* values:

```
ochami --ignore-config cloud-init render \
  --template template.j2 \
  --metadata metadata.yaml
```

The template should begin with *## template: jinja* to match cloud-init's Jinja
processing. A template without that header is rendered with a warning because a
node would normally use it verbatim. Pass *--extra-vars* to overlay top-level
variables:

```
ochami --ignore-config cloud-init render \
  --template template.j2 \
  --metadata metadata.yaml \
  --extra-vars '{"role":"compute"}'
```

*--template -*, *--metadata -*, *--instance-data -*, *--user-data -*, and
*--extra-vars @-* each read standard input. Only one may be used per command.

## Group template

Render stored group content with a local metadata file:

```
ochami cloud-init render --group compute --metadata metadata.yaml
```

This reads the stored group template but does not check node membership or merge
group metadata. To render the group selected for a node, use impersonation:

```
ochami cloud-init render --group compute --node x1000c0s0b0n0
```

This fetches the node-specific group template and live metadata. Add
*--metadata* _file_ to replace only the rendering metadata while retaining
node-specific template selection. The compatibility form remains available:

```
ochami cloud-init group render compute x1000c0s0b0n0
```

## Full node configuration

Full rendering gathers vendor-data, user-data, metadata, and group includes,
then renders and merges cloud-config parts:

```
ochami cloud-init render --full --node x1000c0s0b0n0
```

The command reports unresolved includes, skipped parts, and unsupported content
on standard error. Shell scripts and boothooks are listed rather than run. Use
local replacements to investigate alternate user-data or complete instance data
without changing service data:

```
ochami cloud-init render --full --node x1000c0s0b0n0 \
  --user-data candidate-user-data.yaml \
  --instance-data /run/cloud-init/instance-data-sensitive.json
```

## Bundle replay

Export all gathered inputs into a new, empty directory. Bundles can contain
sensitive metadata and extra variables, but never credentials:

```
ochami cloud-init render --full --node x1000c0s0b0n0 \
  --export-bundle node.bundle --no-render
```

Render the same inputs later without a service connection:

```
ochami --ignore-config cloud-init render --bundle node.bundle
```

The bundle includes *README* and *run.sh*. On a host with Python and cloud-init,
run *./node.bundle/run.sh* to render it with cloud-init itself.

## Engine comparison

Ochami's internal renderer is the default. Select a cloud-init executable or a
wrapper that accepts cloud-init's arguments:

```
ochami cloud-init render --template template.j2 \
  --cloud-init /usr/bin/cloud-init
```

For full rendering, pass a Python interpreter that imports cloud-init to let
cloud-init process the entire input pipeline:

```
ochami cloud-init render --full --node x1000c0s0b0n0 \
  --engine cloud-init \
  --cloud-init-python /usr/bin/python3
```

*--compare* runs both engines. It prints cloud-init's output and exits nonzero
with a unified diff when results differ:

```
ochami cloud-init render --full --node x1000c0s0b0n0 \
  --compare --cloud-init /usr/bin/cloud-init
```

An explicit cloud-init selection fails when cloud-init cannot run. A selection
made only through configuration or environment variables warns and falls back
to the internal engine.

## Invalid input combinations

The command rejects conflicting input modes before reading files or contacting
a service. For example, these combinations are invalid:

```
ochami cloud-init render --template template.j2 --group compute
ochami cloud-init render --full --node x1000c0s0b0n0 --template template.j2
ochami cloud-init render --bundle node.bundle --node x1000c0s0b0n0
ochami cloud-init render --template - --metadata -
```

Run *ochami cloud-init render --help* for the full input and engine contract.

# AUTHOR

Written by Devon T. Bautista and maintained by the OpenCHAMI developers.

# SEE ALSO

*ochami*(1)

; Vim modeline settings
; vim: set tw=80 noet sts=4 ts=4 sw=4 syntax=scdoc:
