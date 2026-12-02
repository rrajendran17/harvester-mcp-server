# Commands to request from the operator

Ask only for the ones that answer an open question.

On the Harvester node running the VM (`ssh rancher@<node>`, then `sudo -i`):

| Question | Command |
|---|---|
| Bridge, bond and uplink exist and are UP | `ip -d link show <clusternetwork>-br`; `ip -d link show <clusternetwork>-bo`; `cat /proc/net/bonding/<clusternetwork>-bo` |
| VLAN allowed on bridge ports | `bridge vlan show` (the VM's tap/veth and the bond must both list the VLAN ID) |
| VM traffic leaves the node tagged | `tcpdump -nei <uplink-nic> vlan <id>` |
| MAC learned | `bridge fdb show br <clusternetwork>-br \| grep -i <vm-mac>` |
| VlanConfig/VlanStatus | `kubectl get vlanconfig,vlanstatus -o wide` |
| VM IP and node | `kubectl get vmi -A -o wide` |

Inside the guest VM:

| Question | Command |
|---|---|
| IP / gateway | `ip addr`; `ip route` |
| L2 reachability | `ping <gateway>`; `arp -n` / `ip neigh` |
| MTU | `ping -M do -s 1472 <dest>` (1500 MTU) |
| Firewall | `iptables -S` / `nft list ruleset` / `firewall-cmd --list-all` |

On the physical switch: confirm the VLAN is allowed (tagged) on every port
connected to the ClusterNetwork uplink NICs.
