OCHAMI-DISCOVER(1) "OpenCHAMI" "Manual Page for ochami-discover"

# NAME

ochami-discover - Populate SMD using a file

# SYNOPSIS

ochami discover static [--overwrite] [-d (_data_ | @_path_)] [-f _format_]

# DESCRIPTION

The *discover* command is a metacommand for discovering nodes and populating SMD
with the data.

# DATA STRUCTURE

The format of the data for *static* discovery is a document containing a *bmcs*
array and, optionally, a *nodes* array. One or more nodes are mapped to a BMC
via its xname. An example of such an array containing one node mapped to one BMC
in YAML format is as follows:

```
bmcs:
- name: bmc01
  xname: x1000c1s0b0
  mac: de:ca:fc:0f:ee:ee
  ip: 172.16.0.101
  fqdn: x1000c1s0b0.openchami.cluster

nodes:
- name: node01
  nid: 1
  xname: x1000c1s0b0n0
  groups:
  - compute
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
  bmc: x1000c1s0b0
```

## BMC Keys

- *name* (OPTIONAL) - A short name identifying the BMC. Can be used by a node to map it to a BMC.
- *xname* - Unique xname for the BMC. By default, this is used by nodes to map them to a BMC. This must be a BMC xname (see *XNAMES*) and not a node xname.
- *mac* - MAC address of BMC.
- *ip* - Desired IP address of BMC.
- *fqdn* (OPTIONAL) - Desired fully-qualified domain name for BMC. By default, the xname is used.

## Node Keys

- *name* - A short name identifying the node. This is used as the
RedfishEndpoint name and is used to generate a short description of the node for
the description field in EthernetInterfaces it creates.
- *nid* - The node ID number unique to the node. This used in the NID field in
the Component that is created for the node.
- *xname* - The xname unique to the node. It is important that this is a node
xname (see *XNAMES*) because this is used to calculate a BMC xname for the
RedfishEndpoint and Component structures created for the BMC for the node. This
is used as the unique identifier for the node within the Component that gets
created for node.
- *bmc* (OPTIONAL) - The value of  a *name* or *xname* field of an entry in the
*bmcs* array to map this node to. If this is not specified, the *xname* field
will be used to determine the BMC xname to map to by truncating the node portion
(e.g. *n0*). Multiple nodes can map to a single BMC.
- *groups* (OPTIONAL) - List of groups to add node to. These will get created
during discovery if they do not exist.
- *interfaces* - A list of network interfaces for the node.
    - *mac_addr* - MAC address of network interface.
    - *ip_addrs* - List of IP addresses assigned to interface.
        - *name* - Short name identifying the network for the IP address.
        - *ip_addr* - IP address for interface.

# OLD DATA STRUCTURE (DEPRECATED)

The following is the old format for static discovery that is now deprecated. To
convert the old format to the new one, use *ochami-discover-old2new* (see
*Migrating to New Format*).

```
nodes:
- name: node01
  nid: 1
  xname: x1000c1s0b0n0
  bmc_mac: de:ca:fc:0f:ee:ee
  bmc_ip: 172.16.0.101
  bmc_fqdn: x1000c1s0b0.openchami.cluster
  groups:
  - compute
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
```

The keys are the same as the keys in the new *nodes* structure except that *bmc* is replaced by the *bmc_\** keys below.

- *bmc_mac* - MAC address of node's BMC.
- *bmc_ip* - Desired IP address of node's BMC.
- *bmc_fqdn* - FQDN of node's BMC. If omitted, SMD sets this equal to the xname.
- *group* - *DEPRECATED.* Use *groups* instead. *group* will be removed in a
future release.

## Migrating to New Format

A Python script is provided for migrating to the new discovery format. It is
located at */usr/libexec/ochami/ochami-discovery-old2new.py*. It will convert
between YAML and JSON, but PyYAML is needed for YAML processing. To use the
script:

```
# Prepare Python venv with PyYAML
python3 -m venv ochami-venv
source ochami-venv/bin/activate
pip install pyyaml

# Run conversion script
/usr/libexec/ochami/ochami-discovery-old2new.py < /path/to/old/nodes.yaml > /path/to/new/nodes.yaml

# Deactivate venv
deactivate
```

# COMMANDS

## static

Populate SMD using static data from a file or standard input. This command
takes no positional arguments. Pass a file with *-d* @_path_.

The format of this command is:

*static* [--overwrite] [-d (_data_ | @_path_)] [-f _format_]

The *static* subcommand provides a way to use structured data (from standard
input or a file) to emulate the SMD discovery process in a reproducible way
without performing dynamic discovery via Redfish. Sometimes, discovery via
Redfish may not be possible or feasible using dynamic methods (e.g. no Redfish
support), or storing node data in a user-friendly file that can be used to
populate SMD is preferred.

If any xname, group name, or derived interface ID in the payload is blank, is
"." or "..", contains "/", "?", or "#", in plain or percent-encoded form, or
contains a malformed percent-escape, nothing is sent and the command exits with
a usage error.

If *-d* is not specified, then the data is read from standard input. The format
of the input data is JSON by default, but *-f* can be used to specify a
different format.

The data should contain a list of "nodes", each with its own configuration (see
*DATA STRUCTURE*). The *static* command reads this data and creates the SMD
RedfishEndpoints, EthernetInterfaces, Components, and groups data in SMD
corresponding to each node. It also creates Components corresponding to each
node's BMC which corresponds to each RedfishEndpoint created.

The *--discovery-version* sets which discovery method to use when running the
*static* subcommand. If the version is set to 1, an additional request is made
to create the EthernetInterfaces separately in SMD. If set to 2 (the default),
the EthernetInterfaces are created with the first discovery request and then
updated with the complete address list from the static payload. This preserves
multiple addresses and network labels on an interface. This flag is only for
backward compatibility with earlier versions of SMD and may be deprecated in a
later version of ochami.

Version 2 first PATCHes the EthernetInterface that SMD creates while processing
the RedfishEndpoint. If that interface does not exist (HTTP 404), it falls back
to creating it. The static payload's complete address list replaces the
interface's existing address mappings. The RedfishEndpoint and EthernetInterface
requests are separate, so a request failure after the RedfishEndpoint succeeds
can temporarily leave only the first interface address in SMD. Rerun static
discovery with *--overwrite* to repair it.

This command accepts the following options:

*-d, --data* (_data_ | @_path_ | @-)
	Specify raw _data_ to send, the _path_ to a file to read payload data from,
	or to read the data from standard input (@-). The format of data read in any
	of these forms is JSON by default unless *-f* is specified to change it.

*--discovery-version*
	Set the version of the discovery method to use for static discovery.

	Possible values are:
	- _1_
	- _2_ (default)

*-f, --format-input* _format_
	Format of the input data. If unspecified, the payload format is _json_ by
	default. Supported formats are:

	- _json_ (default)
	- _json-pretty_
	- _yaml_

*--overwrite*
	Instead of failing if data already exists, overwrite it with new data
	contained in the payload.

*--discovery-version*
	Set the version of the discovery method to use for static discovery.

	Possible values are:
	- _1_
	- _2_ (default)

# XNAMES

An *xname* is a structured and succinct way to identify a node based on its type
and location. Information goes from general to specific from left to right. Each
of the letters in an xname identify a type while the number to the right of each
character identifies the number of that type. For instance:

```
x1000c1s7b0n0
^    ^ ^ ^ ^
|    | | | `- Node 0
|    | | +--- BMC 0
|    | +----- Compute Module 7
|    +------- Chassis 1
+------------ Cabinet 1000
```

The only important parts as far as the *discover* command is concerned are the
*b* (BMC) and *n* (node) segments. If an xname ends with an *n* segment, it is a
node xname. If an xname ends with a *b* segment, it is a BMC xname.

The concepts of xnames comes from HPE/Cray. See the following for more
information on xnames: https://github.com/Cray-HPE/hms-xname

# AUTHOR

Written by Devon T. Bautista and maintained by the OpenCHAMI developers.

# SEE ALSO

*ochami*(1)

; Vim modeline settings
; vim: set tw=80 noet sts=4 ts=4 sw=4 syntax=scdoc:
