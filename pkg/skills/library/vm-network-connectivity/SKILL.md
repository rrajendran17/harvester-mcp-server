---
name: vm-network-connectivity
description: Diagnose why a Harvester VM cannot reach another VM, its gateway, or an external address over a VM network (VLAN, untagged or overlay).
tags: [network, connectivity, vlan, ping, reach, communicate, gateway]
tools: [getVirtualMachine, getVirtualMachineNetwork, listVirtualMachines, listClusterNetworks, listNodes]
arguments:
  - name: source
    description: Source VM as <namespace>/<name>
    required: true
  - name: destination
    description: Destination VM (<namespace>/<name>), IP address, or "gateway"
    required: true
---

# VM network connectivity

Goal: find the first layer at which the path between the source VM and the
destination breaks, and back every conclusion with evidence.

The path for a VLAN or untagged VM network is:

    VM interface -> NetworkAttachmentDefinition (VM network) -> ClusterNetwork
      -> bridge <clusternetwork>-br on the node -> VlanConfig / uplink bond on the node
      -> physical switch (the VLAN must be trunked) -> destination

Background: `getSkillFile(skill="vm-network-connectivity", path="references/harvester-networking.md")`.

## 1. Identify the endpoints
- Take the source VM, the destination (VM, IP or external host) and the namespaces
  from the question.
- Call `getVirtualMachine` for each VM you know; use `listVirtualMachines` only to
  find a VM whose name or namespace is unknown.
- For each VM record:
  - `status.printableStatus`, `status.ready`, conditions
  - `spec.template.spec.networks[]` (`multus.networkName` is `<namespace>/<nad>`;
    `pod: {}` means the management/pod network)
  - `spec.template.spec.domain.devices.interfaces[]` (`bridge` or `masquerade`, `macAddress`)
- A VM that is not Running or not Ready: the problem is the VM, not the network. Stop.

## 2. Compare the networks the VMs use
- Two VMs talk at L2 only on the same VM network (same NAD, or NADs with the same
  VLAN ID on the same ClusterNetwork).
- On different VLANs or subnets, traffic must be routed by an external router;
  check the gateway (step 3) and say routing is outside the cluster.
- A VM only on the management (`pod` / masquerade) network is NAT-ed behind its
  node and is not reachable from other VMs at its VM IP.

## 3. Inspect each VM network the VMs use (and only those)
Call `getVirtualMachineNetwork` with `name: "<namespace>/<nad>"` from the VM's
`multus.networkName`, and record:
- `spec.config` (JSON): `type` (`bridge` = VLAN/untagged, `kube-ovn` = overlay),
  `bridge` (`<clusternetwork>-br`), `vlan` (absent or 0 = untagged)
- labels `network.harvesterhci.io/clusternetwork`, `network.harvesterhci.io/type`
- annotation `network.harvesterhci.io/route` (JSON): `mode`, `cidr`, `gateway`, `connectivity`

`connectivity`:
- `"true"` (Active): Harvester reached the gateway on this network. Suspect the
  guest (IP config, firewall) or the destination.
- `"DHCP failed"` / `"PingGatewayFailed"` / `"false"`: the network is broken between
  the nodes and the gateway, most often the VLAN not trunked on the switch port or
  the uplink down. Go to step 4.
- absent: never checked.

A `multus.networkName` without a matching NAD is a misconfiguration.

## 4. Check the ClusterNetwork and nodes
- `listClusterNetworks`: the ClusterNetwork named by the NAD (`mgmt` is built in);
  check its ready condition and MTU.
- `listNodes`: every node Ready; nodes covered by a VlanConfig for a non-mgmt
  ClusterNetwork carry `network.harvesterhci.io/<clusternetwork>: "true"`. No
  labelled node means no VlanConfig covers the network.
- MTU: if small packets work but large ones fail, compare ClusterNetwork MTU,
  guest MTU and the physical network.

## 5. Evidence the tools cannot provide
VirtualMachineInstances (guest IPs, node placement), VlanConfig/VlanStatus and host
link state are not exposed. Ask the operator for exactly the data needed:
`getSkillFile(skill="vm-network-connectivity", path="references/host-commands.md")`.

## 6. Conclude
Report the first broken layer with evidence. Typical root causes, most frequent first:
1. VLAN not allowed/trunked on the uplink switch ports (connectivity failed).
2. VMs on different VLANs/subnets with no router between them.
3. The VM network's ClusterNetwork has no VlanConfig on the node running the VM.
4. Guest OS: no IP, wrong gateway, firewall (connectivity true, config correct).
5. MTU mismatch (small packets work, large fail).
