package virtualization

import (
	"context"
	"fmt"
	"strings"

	"github.com/harvester/harvester-mcp-server/internal/middleware"
	"github.com/harvester/harvester-mcp-server/pkg/client"
	"github.com/harvester/harvester-mcp-server/pkg/response"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"go.uber.org/zap"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

const clusterNetworkLabel = "network.harvesterhci.io/clusternetwork"

// getResourceParams specifies a single namespaced resource.
type getResourceParams struct {
	Cluster   string `json:"cluster" jsonschema:"the name or ID of the Harvester cluster to query"`
	Namespace string `json:"namespace,omitempty" jsonschema:"the namespace of the resource; may be omitted when name is given as <namespace>/<name>"`
	Name      string `json:"name" jsonschema:"the name of the resource, or <namespace>/<name>"`
}

// namespacedName resolves "<namespace>/<name>" or the separate fields.
func (p getResourceParams) namespacedName() (string, string, error) {
	ns, name := p.Namespace, p.Name
	if n, rest, ok := strings.Cut(name, "/"); ok {
		ns, name = n, rest
	}
	if ns == "" || name == "" {
		return "", "", fmt.Errorf("namespace and name are required (or pass name as <namespace>/<name>)")
	}
	return ns, name, nil
}

// getResource fetches one namespaced resource of the given kind and returns it as an MCP response.
func (t *Tools) getResource(ctx context.Context, tool, kind string, params getResourceParams) (*mcp.CallToolResult, any, error) {
	ns, name, err := params.namespacedName()
	if err != nil {
		return nil, nil, err
	}
	zap.L().Debug(tool+" called", zap.String("cluster", params.Cluster), zap.String("namespace", ns), zap.String("name", name))

	obj, err := t.client.GetResource(ctx, client.GetParams{
		Cluster:   params.Cluster,
		Kind:      kind,
		Namespace: ns,
		Name:      name,
		Token:     middleware.Token(ctx),
	})
	if err != nil {
		zap.L().Error("failed to get resource", zap.String("tool", tool), zap.Error(err))
		return nil, nil, err
	}

	return mcpResult([]*unstructured.Unstructured{obj}, params.Cluster, tool)
}

// getVirtualMachine retrieves a single KubeVirt VirtualMachine.
func (t *Tools) getVirtualMachine(ctx context.Context, _ *mcp.CallToolRequest, params getResourceParams) (*mcp.CallToolResult, any, error) {
	return t.getResource(ctx, "getVirtualMachine", "virtualmachine", params)
}

// getVirtualMachineInstance retrieves the running instance (VMI) of a VirtualMachine.
func (t *Tools) getVirtualMachineInstance(ctx context.Context, _ *mcp.CallToolRequest, params getResourceParams) (*mcp.CallToolResult, any, error) {
	return t.getResource(ctx, "getVirtualMachineInstance", "virtualmachineinstance", params)
}

// getVirtualMachineNetwork retrieves a single NetworkAttachmentDefinition.
func (t *Tools) getVirtualMachineNetwork(ctx context.Context, _ *mcp.CallToolRequest, params getResourceParams) (*mcp.CallToolResult, any, error) {
	return t.getResource(ctx, "getVirtualMachineNetwork", "networkattachmentdefinition", params)
}

// listVlanStatusesParams specifies the parameters needed to list VlanStatus resources.
type listVlanStatusesParams struct {
	Cluster        string `json:"cluster" jsonschema:"the name or ID of the Harvester cluster to query"`
	ClusterNetwork string `json:"clusterNetwork,omitempty" jsonschema:"only return the VlanStatuses of this ClusterNetwork (e.g. the network.harvesterhci.io/clusternetwork label of a VM network)"`
}

// listVlanStatuses retrieves the per-node VlanStatus resources, which show whether a
// VlanConfig has set up a ClusterNetwork's bridge and uplink on each node.
func (t *Tools) listVlanStatuses(ctx context.Context, _ *mcp.CallToolRequest, params listVlanStatusesParams) (*mcp.CallToolResult, any, error) {
	zap.L().Debug("listVlanStatuses called", zap.String("cluster", params.Cluster), zap.String("clusterNetwork", params.ClusterNetwork))

	var selector string
	if params.ClusterNetwork != "" {
		selector = clusterNetworkLabel + "=" + params.ClusterNetwork
	}
	objs, err := t.client.GetResources(ctx, client.ListParams{
		Cluster:       params.Cluster,
		Kind:          "vlanstatus",
		LabelSelector: selector,
		Token:         middleware.Token(ctx),
	})
	if err != nil {
		zap.L().Error("failed to list vlan statuses", zap.String("tool", "listVlanStatuses"), zap.Error(err))
		return nil, nil, err
	}

	var notes []string
	if len(objs) == 0 && params.ClusterNetwork != "" && params.ClusterNetwork != "mgmt" {
		notes = append(notes, fmt.Sprintf("No VlanStatus exists for ClusterNetwork %q: no VlanConfig covers any node, so VMs on this network have no uplink.", params.ClusterNetwork))
	}
	return mcpResult(objs, params.Cluster, "listVlanStatuses", notes...)
}

func mcpResult(objs []*unstructured.Unstructured, cluster, tool string, notes ...string) (*mcp.CallToolResult, any, error) {
	text, err := response.CreateMcpResponse(objs, cluster, notes...)
	if err != nil {
		zap.L().Error("failed to create mcp response", zap.String("tool", tool), zap.Error(err))
		return nil, nil, err
	}
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: text}}}, nil, nil
}
