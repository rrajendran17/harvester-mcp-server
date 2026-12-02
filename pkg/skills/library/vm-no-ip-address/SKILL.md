---
name: vm-no-ip-address
description: Diagnose why an interface of a Harvester VM gets no IP address (DHCP failure, wrong static IP, cluster network, guest OS) by following that one interface to the VM network it uses.
tags: [network, dhcp, ip, address, interface, static]
tools: [getVirtualMachine, getVirtualMachineNetwork, listClusterNetworks, listNodes]
arguments:
  - name: vm
    description: Name of the virtual machine
    required: true
  - name: namespace
    description: Namespace of the virtual machine
    required: true
  - name: interface
    description: Interface name (for example "default"); omit to check every interface
---

# VM interface has no IP address

## Rules
- Work on **one interface at a time**, and only on the VM network (NAD) that this
  interface uses. Do **not** list, compare or report on other NADs.
- Use `getVirtualMachine` and `getVirtualMachineNetwork`, not the list tools.
- Follow the steps **in order** and **stop at the first step that explains the
  problem**. Only continue when the current step is healthy.

## 1. Identify the VM and the interface
- From the question take the VM name, its namespace and the interface name
  (for example `default`).
- Call `getVirtualMachine` with `namespace` and `name`.
- If `status.printableStatus` is not `Running`, stop: the VM is not running, so no
  interface can get an address. Report the status (the `vm-not-running` skill
  covers that case).
- Which interface:
  - the question names one: use it;
  - not named and the VM has one interface: use it;
  - not named and the VM has several: run steps 2-5 for each interface separately.

## 2. Map the interface to its network
In the VM spec:
- `spec.template.spec.domain.devices.interfaces[]`: the entry whose `name` is the
  interface. Record its binding (`bridge` or `masquerade`) and `macAddress`.
- `spec.template.spec.networks[]`: the entry with the **same `name`**.
  - `multus.networkName: <namespace>/<nad>`: this is the VM network. Without a `/`,
    the NAD is in the VM's namespace. Go to step 3 with exactly this NAD.
  - `pod: {}`: the management (pod) network with `masquerade`; KubeVirt gives the
    guest its address. Skip to step 5.
  - no entry with that name: **root cause**: VM misconfiguration. Stop.

## 3. Check that one VM network (NAD)
Call `getVirtualMachineNetwork` with `name: "<namespace>/<nad>"`.
- Not found: **root cause**: the VM references a VM network that does not exist. Stop.

Record from the NAD:
- `spec.config` (JSON string): `type`, `bridge` (`<clusternetwork>-br`), `vlan`
- labels `network.harvesterhci.io/clusternetwork`, `network.harvesterhci.io/ready`
- annotation `network.harvesterhci.io/route` (JSON): `mode`, `cidr`, `gateway`, `connectivity`

### 3a. `mode: auto` (DHCP)
- `connectivity: "true"` (shown as **Active** in the UI): DHCP works on this
  network. Go to step 4.
- `connectivity: "DHCP failed"` (or `DHCPFailed`): **root cause found**. Harvester
  itself got no DHCP reply on VLAN `<vlan>` through ClusterNetwork
  `<clusternetwork>`, so the VM cannot either. Typical reasons, most likely first:
  1. VLAN `<vlan>` is not allowed (trunked) on the switch ports of the ClusterNetwork uplink;
  2. wrong VLAN ID in the NAD;
  3. no DHCP server, or no DHCP relay, for that VLAN.
  Stop here.
- `connectivity: "PingGatewayFailed"` or `"false"`: DHCP is answered but the gateway
  does not reply to ping; this rarely stops the VM getting an address. Note it, go to step 4.
- no `connectivity` or no route annotation: never checked by Harvester. Note it, go to step 4.

### 3b. `mode: manual` (static IP)
There is no DHCP; the guest needs a static address, normally from cloud-init
network data. The tools cannot read it (the VM only references
`networkDataSecretRef`), so ask the operator for the configured address, prefix
and gateway, e.g.
`kubectl get secret <networkDataSecretRef> -n <namespace> -o jsonpath='{.data.networkdata}' | base64 -d`
(the key may be `networkData`), or `ip addr` and `ip route` inside the guest.

The static configuration is correct only if:
- the IP is inside the NAD `cidr` and the prefix length matches it;
- the gateway equals the NAD `gateway`;
- the IP is not the gateway address and is not used by another VM.

Any of these wrong: **root cause**: wrong static IP configuration. Stop. All correct: step 4.

## 4. Check the ClusterNetwork (only if step 3 was healthy)
- The ClusterNetwork is the NAD label `network.harvesterhci.io/clusternetwork`
  (or the bridge name without `-br`).
- `listClusterNetworks`: that ClusterNetwork must be ready, and the NAD label
  `network.harvesterhci.io/ready` must be `"true"`.
- For a ClusterNetwork other than `mgmt`, `listNodes`: nodes that can carry it have
  the label `network.harvesterhci.io/<clusternetwork>: "true"`. If no Ready node has
  it, no VlanConfig covers the network.
- The tools do not show which node runs the VM; if needed ask for
  `kubectl get vmi <vm> -n <namespace> -o wide` and check that node has the label.
- A problem here is the **root cause**. Stop.

## 5. Check the guest OS (only if steps 3 and 4 were healthy)
Ask the operator for:
- `kubectl get vmi <vm> -n <namespace> -o jsonpath='{.status.interfaces}'`
  (the IP KubeVirt reports for the interface, from the guest agent)
- inside the guest: `ip addr`, `ip link`, and the network service logs
  (`journalctl -u NetworkManager` or `journalctl -u systemd-networkd`)

Interpretation:
- An IP is present on the Harvester side (VMI status, or a DHCP lease for the
  interface's `macAddress`) but not seen inside the VM: **guest OS issue**
  (interface down, DHCP client not running, wrong interface in the guest config,
  cloud-init network config not applied).
- No IP anywhere while the network is healthy: the guest does not request one
  (DHCP client not configured or not running), or the DHCP server rejects the MAC
  (stale or wrong reservation for `macAddress`).

## 6. Report
State the interface and the NAD you examined, the step where the problem was
found, and the evidence (field and value). Do not discuss NADs this interface does not use.
