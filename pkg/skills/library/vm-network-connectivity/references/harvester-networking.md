# Harvester networking reference

- **ClusterNetwork** (`network.harvesterhci.io/v1beta1`, cluster scoped): a
  logical L2 domain backed by a Linux bridge `<name>-br` on each node. `mgmt` is
  built in and uses the management interface.
- **VlanConfig** (cluster scoped): attaches a ClusterNetwork to physical NICs
  on a set of nodes (node selector), creating bond `<clusternetwork>-bo` and
  enslaving it to `<clusternetwork>-br`. Nodes it covers get the label
  `network.harvesterhci.io/<clusternetwork>: "true"`.
- **VlanStatus**: per node/VlanConfig status of that setup.
- **VM network** = Multus **NetworkAttachmentDefinition**. Types:
  - `L2VlanNetwork`: bridge CNI with `vlan: <id>` on `<clusternetwork>-br`.
  - `UntaggedNetwork`: bridge CNI without a VLAN tag.
  - `OverlayNetwork`: Kube-OVN logical switch (`type: kube-ovn`), routed by OVN,
    not by the physical switch VLAN.
- NAD annotation `network.harvesterhci.io/route` holds the DHCP/manual route
  config and the result of Harvester's gateway connectivity check.
- VMs referencing a non-mgmt ClusterNetwork get node affinity to nodes labelled
  for that ClusterNetwork.
- KubeVirt interface bindings: `bridge` (VM gets an L2 port on the network, used
  for VM networks) and `masquerade` (NAT behind the pod IP, used for the pod network).
