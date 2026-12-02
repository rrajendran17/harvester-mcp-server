---
name: cluster-network-health
description: Check the health of Harvester ClusterNetworks, VM networks and node network coverage, e.g. when a cluster network is not ready or VMs cannot be scheduled on a network.
tags: [network, clusternetwork, health, uplink, vlanconfig, schedule]
tools: [listClusterNetworks, listVirtualMachineNetworks, listNodes, getVirtualMachine]
---

# Cluster network health

1. `listClusterNetworks`: for each ClusterNetwork report the ready condition (with
   reason/message when not ready) and the MTU.
2. `listNodes`: report nodes that are not Ready and, for each non-mgmt
   ClusterNetwork, which nodes carry `network.harvesterhci.io/<clusternetwork>: "true"`
   (covered by a VlanConfig). A ClusterNetwork with no labelled node cannot host VMs.
3. `listVirtualMachineNetworks`: for each NAD report its ClusterNetwork, VLAN ID,
   type, and `connectivity` from the `network.harvesterhci.io/route` annotation.
   Flag NADs whose ClusterNetwork does not exist or is not ready, and NADs whose
   connectivity is not `"true"`.
4. If the question is about one VM that will not start on a network, use
   `getVirtualMachine` and the `vm-not-running` skill.
5. VlanConfig/VlanStatus and host link state are not available through the tools.
   If needed ask for `kubectl get vlanconfig,vlanstatus -o yaml` and the host commands in
   `getSkillFile(skill="vm-network-connectivity", path="references/host-commands.md")`.

Summarise as a table: ClusterNetwork -> ready, MTU, covered nodes, VM networks
(VLAN, connectivity).
