---
name: volume-health
description: Check the health of a Harvester VM volume (PVC and its Longhorn volume) - pending, degraded, faulted, detached or unschedulable replicas.
tags: [storage, volume, disk, pvc, longhorn, degraded, faulted, replica]
tools: [inspectVolume, listVolumes, getVirtualMachine, listNodes]
arguments:
  - name: volume
    description: PVC name, or a VM name whose disks should be checked
    required: true
  - name: namespace
    description: Namespace of the PVC or VM
    required: true
---

# Volume health

## 1. Find the volume(s)
- Given a PVC name: use it.
- Given a VM: call `getVirtualMachine` and take every
  `spec.template.spec.volumes[].persistentVolumeClaim.claimName`. Check each one.
- Unknown: `listVolumes` in the namespace.

## 2. Inspect each volume
Call `inspectVolume` with the namespace and PVC name. It returns the PVC, its
StorageClass and, for Longhorn (`driver.longhorn.io`), the Longhorn Volume.

### PVC
- `status.phase`: `Bound` is healthy. `Pending`: not provisioned - check that the
  StorageClass exists and is a Longhorn class; report it.
- `spec.resources.requests.storage` versus `status.capacity.storage`: a difference
  means a resize is in progress or failed.

### Longhorn Volume
- `status.state`: `attached` while the VM runs; `detached` is normal for a stopped VM.
- `status.robustness`:
  - `healthy`: all replicas are healthy.
  - `degraded`: fewer healthy replicas than `spec.numberOfReplicas`. Compare with the
    number of schedulable nodes from `listNodes`: a StorageClass asking for 3 replicas
    on a cluster with fewer than 3 nodes (or fewer than 3 nodes with free disk) is
    **always** degraded - report it as a configuration mismatch, not a failure.
  - `faulted`: no healthy replica; the data may be unavailable. Report it as urgent
    and ask the operator to check the volume in the Longhorn UI.
  - `unknown`: usually detached; check `status.state`.
- `status.conditions`: a `Scheduled` condition with `status: "False"` means replicas
  cannot be placed - quote its `reason`/`message` (typically not enough disk space or
  not enough nodes or disks matching the replica rules).

## 3. Evidence the tools cannot provide
Replica-level details (which node holds each replica, rebuild progress) and disk
usage per node are not exposed. If needed ask for
`kubectl -n longhorn-system get replicas.longhorn.io -l longhornvolume=<volume>` and
`kubectl -n longhorn-system get nodes.longhorn.io -o yaml`.

## 4. Report
Per volume: PVC phase, Longhorn state and robustness, replica count versus nodes,
and the condition that explains any problem.
