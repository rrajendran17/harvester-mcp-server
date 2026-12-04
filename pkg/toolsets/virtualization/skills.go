package virtualization

import (
	"context"
	"fmt"
	"strings"

	"github.com/harvester/harvester-mcp-server/pkg/response"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"go.uber.org/zap"
)

// skillUsageRules is handed to the agent together with every skill.
const skillUsageRules = `How to use this skill:
- Pass the same "cluster" argument to every tool.
- Follow the procedure step by step and stop at the first step that explains the problem.
- Base every finding on tool results. Never invent resource names, IP addresses, VLAN IDs or states.
- These tools are read-only. Recommend changes; do not try to make them.
- When a check needs data no tool provides, give the user the exact command to run instead of guessing.
- Answer with: Summary, Findings (each with the field and value it is based on), Likely root cause, Suggested remediation, Missing evidence / next steps.`

type listSkillsParams struct{}

type getSkillParams struct {
	Name string `json:"name" jsonschema:"the skill name, as returned by listSkills (e.g. vm-no-ip-address)"`
}

type skillSummary struct {
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Tags        []string `json:"tags,omitempty"`
}

func (t *Tools) listSkills(_ context.Context, _ *mcp.CallToolRequest, _ listSkillsParams) (*mcp.CallToolResult, any, error) {
	out := []skillSummary{}
	for _, sk := range t.skills.List() {
		out = append(out, skillSummary{Name: sk.Name, Description: sk.Description, Tags: sk.Tags})
	}
	return textResult(map[string]any{"skills": out})
}

func (t *Tools) getSkill(_ context.Context, _ *mcp.CallToolRequest, p getSkillParams) (*mcp.CallToolResult, any, error) {
	sk, ok := t.skills.Get(p.Name)
	if !ok {
		return nil, nil, fmt.Errorf("unknown skill %q; available: %s", p.Name, strings.Join(t.skills.Names(), ", "))
	}
	zap.L().Debug("getSkill called", zap.String("skill", sk.Name))
	return textResult(map[string]any{
		"name":         sk.Name,
		"description":  sk.Description,
		"tools":        sk.Tools,
		"usage":        skillUsageRules,
		"instructions": sk.Body,
	})
}

func textResult(data any) (*mcp.CallToolResult, any, error) {
	text, err := response.CreateMcpResponseAny(data)
	if err != nil {
		return nil, nil, err
	}
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: text}}}, nil, nil
}
