package virtualization

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/harvester/harvester-mcp-server/pkg/client"
	"github.com/harvester/harvester-mcp-server/pkg/skills"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/dynamic"
	"k8s.io/client-go/kubernetes"
)

type fakeClient struct {
	got     client.GetParams
	gotList client.ListParams
	list    []*unstructured.Unstructured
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
func (f *fakeClient) GetResources(_ context.Context, p client.ListParams) ([]*unstructured.Unstructured, error) {
	f.gotList = p
	return f.list, nil
}
func (f *fakeClient) CreateClientSet(context.Context, string, string) (kubernetes.Interface, error) {
	return nil, nil
}
func (f *fakeClient) GetClusterID(context.Context, string, string) (string, error) { return "", nil }

func llm(t *testing.T, res *mcp.CallToolResult) any {
	t.Helper()
	var env struct {
		LLM any `json:"llm"`
	}
	require.NoError(t, json.Unmarshal([]byte(res.Content[0].(*mcp.TextContent).Text), &env))
	return env.LLM
}

func TestGetVirtualMachineNetwork(t *testing.T) {
	fc := &fakeClient{}
	tools := NewTools(fc, true)

	res, _, err := tools.getVirtualMachineNetwork(context.Background(), &mcp.CallToolRequest{},
		getResourceParams{Cluster: "harv-lab", Name: "default/vlan2022"})
	require.NoError(t, err)
	assert.Equal(t, client.GetParams{Cluster: "harv-lab", Kind: "networkattachmentdefinition", Namespace: "default", Name: "vlan2022"}, fc.got)
	objs := llm(t, res).([]any)
	require.Len(t, objs, 1)
	assert.Equal(t, "vlan2022", objs[0].(map[string]any)["metadata"].(map[string]any)["name"])

	_, _, err = tools.getVirtualMachineNetwork(context.Background(), &mcp.CallToolRequest{}, getResourceParams{Cluster: "c", Name: "no-namespace"})
	assert.Error(t, err)
}

func TestGetVirtualMachineInstance(t *testing.T) {
	fc := &fakeClient{}
	_, _, err := NewTools(fc, true).getVirtualMachineInstance(context.Background(), &mcp.CallToolRequest{},
		getResourceParams{Cluster: "c", Namespace: "default", Name: "vm1"})
	require.NoError(t, err)
	assert.Equal(t, "virtualmachineinstance", fc.got.Kind)
	assert.Equal(t, "vm1", fc.got.Name)
}

func TestListVlanStatuses(t *testing.T) {
	fc := &fakeClient{}
	tools := NewTools(fc, true)

	res, _, err := tools.listVlanStatuses(context.Background(), &mcp.CallToolRequest{},
		listVlanStatusesParams{Cluster: "c", ClusterNetwork: "data"})
	require.NoError(t, err)
	assert.Equal(t, "vlanstatus", fc.gotList.Kind)
	assert.Equal(t, "network.harvesterhci.io/clusternetwork=data", fc.gotList.LabelSelector)
	assert.Contains(t, llm(t, res).(map[string]any)["note"], "no VlanConfig covers any node")

	_, _, err = tools.listVlanStatuses(context.Background(), &mcp.CallToolRequest{}, listVlanStatusesParams{Cluster: "c"})
	require.NoError(t, err)
	assert.Empty(t, fc.gotList.LabelSelector)
}

func TestNamespacedName(t *testing.T) {
	ns, name, err := getResourceParams{Namespace: "default", Name: "vm-test"}.namespacedName()
	require.NoError(t, err)
	assert.Equal(t, []string{"default", "vm-test"}, []string{ns, name})
	ns, name, err = getResourceParams{Namespace: "ignored", Name: "other/vlan1"}.namespacedName()
	require.NoError(t, err)
	assert.Equal(t, []string{"other", "vlan1"}, []string{ns, name})
}

func TestGetSkill(t *testing.T) {
	tools := NewTools(&fakeClient{}, true)

	res, _, err := tools.listSkills(context.Background(), &mcp.CallToolRequest{}, listSkillsParams{})
	require.NoError(t, err)
	assert.Contains(t, res.Content[0].(*mcp.TextContent).Text, `"vm-no-ip-address"`)

	res, _, err = tools.getSkill(context.Background(), &mcp.CallToolRequest{}, getSkillParams{Name: "vm-no-ip-address"})
	require.NoError(t, err)
	out := llm(t, res).(map[string]any)
	assert.Contains(t, out["instructions"], "# VM interface has no IP address")
	assert.Contains(t, out["usage"], "stop at the first step")

	_, _, err = tools.getSkill(context.Background(), &mcp.CallToolRequest{}, getSkillParams{Name: "nope"})
	assert.ErrorContains(t, err, "vm-no-ip-address")
}

// Every tool a skill tells the agent to use must be registered, also in read-only
// mode, and in the virtualization toolset that the Rancher AI agent uses.
func TestSkillToolsAreRegistered(t *testing.T) {
	for _, readOnly := range []bool{true, false} {
		server := mcp.NewServer(&mcp.Implementation{Name: "test"}, nil)
		NewTools(&fakeClient{}, readOnly).AddTools(server)

		st, ct := mcp.NewInMemoryTransports()
		ctx := context.Background()
		_, err := server.Connect(ctx, st, nil)
		require.NoError(t, err)
		session, err := mcp.NewClient(&mcp.Implementation{Name: "c"}, nil).Connect(ctx, ct, nil)
		require.NoError(t, err)
		list, err := session.ListTools(ctx, nil)
		require.NoError(t, err)
		_ = session.Close()

		registered := map[string]*mcp.Tool{}
		for _, tool := range list.Tools {
			registered[tool.Name] = tool
		}
		for _, sk := range skills.MustBuiltin().List() {
			for _, name := range append([]string{"listSkills", "getSkill"}, sk.Tools...) {
				tool, ok := registered[name]
				if assert.True(t, ok, "skill %s uses unregistered tool %s (readOnly=%v)", sk.Name, name, readOnly) {
					assert.Equal(t, toolsSet, tool.Meta[toolsSetAnn], name)
				}
			}
		}
	}
}
