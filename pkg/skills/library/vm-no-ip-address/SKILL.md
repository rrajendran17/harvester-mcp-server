---
name: vm-no-ip-address
description: Diagnose why an interface of a Harvester VM has no IP address (guest agent missing, DHCP failure on the VLAN, wrong static IP, ClusterNetwork/VlanConfig not set up on the VM's node, guest OS) by following that one interface to the VM network it uses.
tags: [network, dhcp, ip, address, interface, static, vlan, harvester]
tools:
  - getVirtualMachine
  - getVirtualMachineInstance
  - getVirtualMachineNetwork
  - listClusterNetworks
  - listVlanStatuses
---

# VM interface has no IP address

## Rules
- Work on **one interface at a time**, and only on the VM network
  (NetworkAttachmentDefinition, NAD) that this interface uses. Do **not** list,
  compare or report on other VM networks.
- Use `getVirtualMachine`, `getVirtualMachineInstance` and
  `getVirtualMachineNetwork`, not the list tools.
- Follow the steps **in order** and **stop at the first step that explains the
  problem**. Only continue when the current step is healthy.

## 1. Identify the VM and the interface
- From the question take the VM name, its namespace and the interface name
  (for example `default` or `nic-1`). If the namespace is not given, use
  `default`; if the VM is not found there, ask the user.
- Call `getVirtualMachine` with `namespace` and `name`.
- If `status.printableStatus` is not `Running`, stop: the VM is not running, so
  no interface can get an address. Report the status and its conditions.
- Which interface:
  - the question names one: use it;
  - not named and the VM has one interface: use it;
  - not named and the VM has several: run steps 2-6 for each interface
    separately, one at a time.

## 2. Map the interface to its network
In the VM spec:
- `spec.template.spec.domain.devices.interfaces[]`: the entry whose `name` is the
  interface. Record its binding (`bridge` or `masquerade`) and `macAddress`.
- `spec.template.spec.networks[]`: the entry with the **same `name`**.
  - `multus.networkName: <namespace>/<nad>`: this is the VM network. If there is
    no `/`, the NAD is in the VM's namespace. Use exactly this NAD.
  - `pod: {}`: the management (pod) network with `masquerade`; KubeVirt gives
    the guest its address by DHCP from the pod. Skip steps 4 and 5.
  - no entry with that name: **root cause**: VM misconfiguration (the
    interface has no network). Stop.

## 3. What Harvester sees for the interface
Call `getVirtualMachineInstance` with the same `namespace` and `name`.
- Record `status.nodeName` (the node running the VM).
- Find the entry of `status.interfaces[]` whose `name` is the interface (or whose
  `mac` equals `macAddress`). Record `ipAddress`, `ipAddresses`,
  `interfaceName` (the name inside the guest) and `infoSource`.
- Check the condition `AgentConnected` in `status.conditions`.

Interpretation:
- The interface has an IP address: Harvester does see an address. The problem
  is not "no IP" but reachability, or the user looks at the wrong interface.
  Report the address and stop.
- No IP and `AgentConnected` is missing or not `True`, and the binding is
  `bridge`: for bridge interfaces KubeVirt only learns the guest IP from the
  **QEMU guest agent**. Without it, the UI shows no IP even if the guest has
  one. Say so, recommend installing and starting `qemu-guest-agent` in the
  guest (and checking `ip addr` in the console), then continue with step 4 so
  the network side is checked too.
- No IP and `AgentConnected` is `True`: the guest really has no address on that
  interface. Continue with step 4.

## 4. Check that one VM network (NAD)
Call `getVirtualMachineNetwork` with `name: "<namespace>/<nad>"`.
- Not found: **root cause**: the VM references a VM network that does not
  exist. Stop.

Record from the NAD:
- `spec.config` (JSON string): `type`, `bridge` (`<clusternetwork>-br`), `vlan`
- labels `network.harvesterhci.io/clusternetwork`, `network.harvesterhci.io/ready`
- annotation `network.harvesterhci.io/route` (JSON): `mode`, `cidr`, `gateway`,
  `connectivity`

If `type` is `kube-ovn` this is an overlay network: addresses come from the
Kube-OVN subnet, not from an external DHCP server. Report that this skill
covers bridge (VLAN / untagged) networks and stop.

### 4a. `mode: auto` (DHCP)
`connectivity` is the result of Harvester's own check on this network:
- `"true"`: Harvester got a DHCP reply and the gateway answers ping, so DHCP
  works on this VLAN. Go to step 5.
- `"DHCP failed"`: **root cause found**. Harvester itself got no DHCP reply on
  VLAN `<vlan>` through ClusterNetwork `<clusternetwork>`, so the VM cannot
  either. Typical reasons, most likely first:
  1. VLAN `<vlan>` is not allowed (trunked) on the switch ports of the
     ClusterNetwork uplink;
  2. wrong VLAN ID in the NAD;
  3. no DHCP server, or no DHCP relay, for that VLAN.
  Stop here; do not check further layers. (The check runs when the network is
  created or changed; if the switch or DHCP server was fixed since, the value
  may be stale.)
- `"false"`: DHCP answered, but the gateway does not reply to ping. This rarely
  stops the VM getting an address. Note it and go to step 5.
- `"ping failed"`: Harvester could not run the gateway ping. Note it and go to
  step 5.
- no `connectivity` field, or no route annotation at all: the network was never
  checked by Harvester. Note it and go to step 5.

### 4b. `mode: manual` (static IP)
There is no DHCP; the guest must have a static address, normally from cloud-init
network data. In the VM, look at the `cloudInitNoCloud` (or `cloudInitConfigDrive`)
volume in `spec.template.spec.volumes[]`:
- `networkData` inline: read the address, prefix and gateway from it.
- `networkDataSecretRef`: the tools cannot read secrets. Ask the user for the
  configured address, prefix and gateway, for example:
  `kubectl get secret <networkDataSecretRef> -n <namespace> -o jsonpath='{.data.networkdata}' | base64 -d`
  (the key may be `networkData`), or `ip addr` and `ip route` inside the guest.
- neither: **root cause**: the network is static but the VM has no network
  data, so the guest never gets an address. Stop.

The static configuration is correct only if:
- the IP is inside the NAD `cidr` and the prefix length matches it;
- the gateway equals the NAD `gateway`;
- the IP is not the gateway address and is not used by another VM;
- the network data targets the right guest interface (its MAC or the
  `interfaceName` from step 3).

If any of these is wrong: **root cause**: wrong static IP configuration. Stop.
If all are correct: go to step 5.

## 5. Check the ClusterNetwork on the VM's node
- The ClusterNetwork is the NAD label `network.harvesterhci.io/clusternetwork`
  (or the bridge name without `-br`).
- Call `listClusterNetworks` and check that this ClusterNetwork exists and is
  ready. Also check that the NAD label `network.harvesterhci.io/ready` is
  `"true"`.
- For a ClusterNetwork other than `mgmt`, call `listVlanStatuses` with
  `clusterNetwork`. Find the VlanStatus whose `status.node` is the
  `status.nodeName` from step 3:
  - none for that node: **root cause**: no VlanConfig covers the node running
    the VM, so the interface has no uplink there. Recommend adding the node to
    a VlanConfig of this ClusterNetwork (or scheduling the VM on a covered node).
  - its `ready` condition is not `True`: **root cause**: the bridge or uplink is
    not set up on that node; report the condition `reason` and `message`.
  - ready, but no entry of `status.localAreas[]` has `vlanID` equal to the
    NAD `vlan` (only for VLAN networks, `vlan` other than 0): the VLAN is not
    set up on the node's bridge yet; note it as the likely cause.
- Any problem here is the root cause. Stop.

## 6. Check the guest OS (only if steps 4 and 5 were healthy)
The network side is healthy, so look at the guest. Ask the user to run, in the
VM console:
- `ip addr` and `ip link` (is the interface with MAC `macAddress` up?)
- the network service logs: `journalctl -u NetworkManager` or
  `journalctl -u systemd-networkd` (or `wicked` on SLES)
- `cloud-init status --long` when the address should come from cloud-init

Interpretation:
- The guest has an address but step 3 showed none: guest agent issue (step 3).
- The interface is down, or no DHCP client runs on it, or the guest
  configuration targets another interface name: **guest OS issue**.
- DHCP requests are sent but not answered while the NAD reports
  `connectivity: "true"`: the DHCP server ignores this MAC (wrong or stale
  reservation for `macAddress`, or the pool is exhausted).

## 7. Report
State the interface and the VM network you examined, the node the VM runs on,
the step where the problem was found and the evidence (field and value). Do not
discuss VM networks this interface does not use.
