package toolsets

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/harvester/harvester-mcp-server/pkg/client"
	"github.com/harvester/harvester-mcp-server/pkg/skills"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAllToolSets(t *testing.T) {
	c, err := client.NewClient(true, "https://fake-url")
	require.NoError(t, err)
	toolsets := allToolSets(c, false)

	assert.NotNil(t, toolsets)
	assert.Len(t, toolsets, 2, "should have the virtualization and troubleshooting toolsets")
}

// connect starts a server with all tools and returns a connected client session.
func connect(t *testing.T, readOnly bool) *mcp.ClientSession {
	t.Helper()
	c, err := client.NewClient(true, "https://fake-url")
	require.NoError(t, err)
	server := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "v0"}, nil)
	AddAllTools(c, server, readOnly)

	serverT, clientT := mcp.NewInMemoryTransports()
	ctx := context.Background()
	_, err = server.Connect(ctx, serverT, nil)
	require.NoError(t, err)
	session, err := mcp.NewClient(&mcp.Implementation{Name: "test-client", Version: "v0"}, nil).Connect(ctx, clientT, nil)
	require.NoError(t, err)
	t.Cleanup(func() { _ = session.Close() })
	return session
}

func toolNames(t *testing.T, s *mcp.ClientSession) map[string]bool {
	t.Helper()
	res, err := s.ListTools(context.Background(), nil)
	require.NoError(t, err)
	names := map[string]bool{}
	for _, tool := range res.Tools {
		names[tool.Name] = true
	}
	return names
}

func TestSkillsReferenceExistingReadOnlyTools(t *testing.T) {
	// Skills must work in read-only mode, so every tool they use must be read-only.
	names := toolNames(t, connect(t, true))
	for _, sk := range skills.MustBuiltin().List() {
		for _, tool := range sk.Tools {
			assert.True(t, names[tool], "skill %s uses tool %q, which is not registered in read-only mode", sk.Name, tool)
		}
	}
	for _, n := range []string{"listSkills", "getSkill", "getSkillFile", "getVirtualMachine", "getVirtualMachineNetwork"} {
		assert.True(t, names[n], n)
	}
}

func callText(t *testing.T, s *mcp.ClientSession, name string, args map[string]any) (map[string]any, bool) {
	t.Helper()
	res, err := s.CallTool(context.Background(), &mcp.CallToolParams{Name: name, Arguments: args})
	require.NoError(t, err)
	text := res.Content[0].(*mcp.TextContent).Text
	if res.IsError {
		return map[string]any{"error": text}, true
	}
	var env struct {
		LLM map[string]any `json:"llm"`
	}
	require.NoError(t, json.Unmarshal([]byte(text), &env))
	return env.LLM, false
}

func TestSkillTools(t *testing.T) {
	s := connect(t, false)

	list, isErr := callText(t, s, "listSkills", nil)
	require.False(t, isErr)
	assert.Len(t, list["skills"], len(skills.MustBuiltin().List()))

	sk, isErr := callText(t, s, "getSkill", map[string]any{"name": "vm-no-ip-address"})
	require.False(t, isErr)
	assert.Contains(t, sk["instructions"], "getVirtualMachineNetwork")
	assert.Contains(t, sk["usage"], "cluster")

	bad, isErr := callText(t, s, "getSkill", map[string]any{"name": "nope"})
	assert.True(t, isErr)
	assert.Contains(t, bad["error"], "available: ")

	file, isErr := callText(t, s, "getSkillFile", map[string]any{"skill": "vm-network-connectivity", "path": "references/host-commands.md"})
	require.False(t, isErr)
	assert.Contains(t, file["content"], "bridge vlan show")
}

func TestSkillPrompts(t *testing.T) {
	s := connect(t, true)
	ctx := context.Background()

	res, err := s.ListPrompts(ctx, nil)
	require.NoError(t, err)
	assert.Len(t, res.Prompts, len(skills.MustBuiltin().List()))

	got, err := s.GetPrompt(ctx, &mcp.GetPromptParams{
		Name:      "vm-no-ip-address",
		Arguments: map[string]string{"vm": "vm-test", "namespace": "default", "interface": "default", "cluster": "harv-lab"},
	})
	require.NoError(t, err)
	require.Len(t, got.Messages, 1)
	text := got.Messages[0].Content.(*mcp.TextContent).Text
	assert.Contains(t, text, "- vm: vm-test")
	assert.Contains(t, text, "- cluster: harv-lab")
	assert.Contains(t, text, "# VM interface has no IP address")
}
