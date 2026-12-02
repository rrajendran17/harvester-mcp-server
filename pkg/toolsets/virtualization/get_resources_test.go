package virtualization

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/harvester/harvester-mcp-server/pkg/client"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/kubernetes"
)

type fakeClient struct {
	got client.GetParams
}

func (f *fakeClient) GetResource(_ context.Context, p client.GetParams) (*unstructured.Unstructured, error) {
	f.got = p
	obj := &unstructured.Unstructured{}
	obj.SetAPIVersion("k8s.cni.cncf.io/v1")
	obj.SetKind("NetworkAttachmentDefinition")
	obj.SetNamespace(p.Namespace)
	obj.SetName(p.Name)
	return obj, nil
}
func (f *fakeClient) GetResourceInterface(context.Context, string, string, string, schema.GroupVersionResource) (dynamic.ResourceInterface, error) {
	return nil, nil
}
func (f *fakeClient) GetResources(context.Context, client.ListParams) ([]*unstructured.Unstructured, error) {
	return nil, nil
}
func (f *fakeClient) CreateClientSet(context.Context, string, string) (kubernetes.Interface, error) {
	return nil, nil
}
func (f *fakeClient) GetClusterID(context.Context, string, string) (string, error) { return "", nil }
func (f *fakeClient) ListClusters(context.Context, string, bool) (*client.ClustersResult, error) {
	return nil, nil
}

func TestGetVirtualMachineNetwork(t *testing.T) {
	fc := &fakeClient{}
	tools := NewTools(fc, true)

	res, _, err := tools.getVirtualMachineNetwork(context.Background(), &mcp.CallToolRequest{},
		getResourceParams{Cluster: "harv-lab", Name: "default/vlan2022-cn"})
	require.NoError(t, err)
	assert.Equal(t, client.GetParams{Cluster: "harv-lab", Kind: "networkattachmentdefinition", Namespace: "default", Name: "vlan2022-cn"}, fc.got)

	var env struct {
		LLM []map[string]any `json:"llm"`
	}
	require.NoError(t, json.Unmarshal([]byte(res.Content[0].(*mcp.TextContent).Text), &env))
	require.Len(t, env.LLM, 1)
	assert.Equal(t, "vlan2022-cn", env.LLM[0]["metadata"].(map[string]any)["name"])

	_, _, err = tools.getVirtualMachineNetwork(context.Background(), &mcp.CallToolRequest{}, getResourceParams{Cluster: "c", Name: "no-namespace"})
	assert.Error(t, err)
}

func TestNamespacedName(t *testing.T) {
	ns, name, err := getResourceParams{Namespace: "default", Name: "vm-test"}.namespacedName()
	require.NoError(t, err)
	assert.Equal(t, []string{"default", "vm-test"}, []string{ns, name})
	ns, name, err = getResourceParams{Namespace: "ignored", Name: "other/vlan1"}.namespacedName()
	require.NoError(t, err)
	assert.Equal(t, []string{"other", "vlan1"}, []string{ns, name})
}
