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

// getResourceParams specifies a single namespaced resource.
type getResourceParams struct {
	Cluster   string `json:"cluster" jsonschema:"the name or ID of the Harvester cluster to query"`
	Namespace string `json:"namespace,omitempty" jsonschema:"the namespace of the resource; may be omitted when name is given as <namespace>/<name>"`
	Name      string `json:"name" jsonschema:"the name of the resource, or <namespace>/<name>"`
}

// namespacedName resolves "<namespace>/<name>" or separate fields.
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

// getResource fetches one resource of the given kind and returns it as an MCP response.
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

	mcpResponse, err := response.CreateMcpResponse([]*unstructured.Unstructured{obj}, params.Cluster)
	if err != nil {
		zap.L().Error("failed to create mcp response", zap.String("tool", tool), zap.Error(err))
		return nil, nil, err
	}
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: mcpResponse}}}, nil, nil
}

// getVirtualMachine retrieves a single KubeVirt VirtualMachine.
func (t *Tools) getVirtualMachine(ctx context.Context, _ *mcp.CallToolRequest, params getResourceParams) (*mcp.CallToolResult, any, error) {
	return t.getResource(ctx, "getVirtualMachine", "virtualmachine", params)
}

// getVirtualMachineNetwork retrieves a single NetworkAttachmentDefinition.
func (t *Tools) getVirtualMachineNetwork(ctx context.Context, _ *mcp.CallToolRequest, params getResourceParams) (*mcp.CallToolResult, any, error) {
	return t.getResource(ctx, "getVirtualMachineNetwork", "networkattachmentdefinition", params)
}
