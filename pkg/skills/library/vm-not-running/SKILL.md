---
name: vm-not-running
description: Diagnose why a Harvester VM does not start or is stuck (Stopped, Starting, ErrorUnschedulable, volume or image errors, CrashLoopBackOff).
tags: [vm, start, stuck, schedule, unschedulable, pending, crash, boot]
tools: [getVirtualMachine, listNodes, inspectVolume, getVirtualMachineNetwork]
arguments:
  - name: vm
    description: Name of the virtual machine
    required: true
  - name: namespace
    description: Namespace of the virtual machine
    required: true
---

# VM does not start

## 1. Get the VM
Call `getVirtualMachine`. Record `status.printableStatus`, `status.conditions`
(type, status, reason, message), `spec.runStrategy` (or `spec.running`), the
resources in `spec.template.spec.domain` (CPU cores, memory), and
`spec.template.spec.affinity`.

Then follow the branch for the printable status. The condition `message` usually
names the cause: quote it.

## 2. Branches

### `Stopped` / `Stopping`
- `spec.runStrategy: Halted` (or `spec.running: false`): the VM is stopped by its
  configuration, not by a failure. Report that it must be started.
- Another run strategy but still stopped: look at the conditions for the reason
  (e.g. a failure with `RerunOnFailure`), then continue with the matching branch below.

### `ErrorUnschedulable` (or a `PodScheduled` condition with reason `Unschedulable`)
No node can run the VM. From the condition message and `listNodes`:
- **Not enough CPU or memory**: compare the VM's requests with the nodes'
  `status.allocatable` (and metrics, when present). Report the node with the most
  free capacity versus what the VM needs.
- **Network affinity**: VMs on a non-mgmt VM network are pinned to nodes labelled
  `network.harvesterhci.io/<clusternetwork>: "true"`. Find the ClusterNetwork from the
  VM's NAD (`getVirtualMachineNetwork` on its `multus.networkName`) and check which
  nodes have the label. None: no VlanConfig covers that ClusterNetwork.
- **Other affinity / node selector** in `spec.template.spec.affinity` or `nodeSelector`
  that no node matches.
- **Nodes not schedulable**: `spec.unschedulable: true` (cordoned / maintenance mode)
  or taints the VM does not tolerate.

### `WaitingForVolumeBinding`, `ErrorPvcNotFound`, `DataVolumeError`, or stuck `Provisioning`
A disk is not ready. For each `spec.template.spec.volumes[]` with
`persistentVolumeClaim.claimName`, call `inspectVolume` (namespace + claim name):
- PVC not found: the VM references a missing volume.
- PVC `status.phase: Pending`: the volume is not provisioned. Use the `volume-health`
  skill for the Longhorn side.
- Longhorn volume `status.robustness: faulted`: no healthy replica; the disk cannot attach.

### `ErrImagePull` / `ImagePullBackOff`
A container disk image cannot be pulled (rare on Harvester, which uses PVC disks
from VM images). Report the image and ask the operator to check registry access.

### `CrashLoopBackOff`, or `Starting` for a long time
The VM's launcher pod fails or the guest does not boot. The tools do not expose pods
or events; ask the operator for:
- `kubectl get vmi <vm> -n <namespace> -o yaml` (status, conditions)
- `kubectl get pods -n <namespace> -l vm.kubevirt.io/name=<vm>` and
  `kubectl logs -n <namespace> <virt-launcher-pod> -c compute`
- `kubectl get events -n <namespace> --field-selector involvedObject.name=<vm>`
Also check the volumes as in the volume branch: a degraded or detached disk can
stall the start.

### `Running`
The VM runs. If the user means it is unreachable or has no address, switch to the
`vm-network-connectivity` or `vm-no-ip-address` skill.

## 3. Report
State the printable status, the condition message, the branch you followed and the
evidence that identifies the cause.
