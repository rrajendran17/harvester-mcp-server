// Package troubleshooting exposes the troubleshooting skills (playbooks) to
// MCP clients, as tools that work in every client and as MCP prompts for
// clients that support prompts.
package troubleshooting

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/harvester/harvester-mcp-server/pkg/response"
	"github.com/harvester/harvester-mcp-server/pkg/skills"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"go.uber.org/zap"
)

const (
	toolsSet    = "troubleshooting"
	toolsSetAnn = "toolset"
)

// usageRules is prepended to every skill handed to an agent.
const usageRules = `How to use this skill:
- Pass the "cluster" argument to every tool. If you do not know the cluster, call listClusters first and ask the user when more than one could be meant.
- Follow the procedure step by step and stop at the first step that explains the problem.
- Base every finding on tool results. Never invent resource names, IP addresses, VLAN IDs or states.
- The tools are read-only. Recommend changes; do not try to make them.
- When a check needs data no tool provides, tell the user the exact command to run instead of guessing.
- Answer with: Summary, Findings (each with the evidence it is based on), Likely root cause (with confidence), Suggested remediation, Missing evidence / next steps.`

// Tools serves the skill library.
type Tools struct {
	lib *skills.Library
}

// NewTools returns the troubleshooting toolset.
func NewTools(lib *skills.Library) *Tools {
	return &Tools{lib: lib}
}

type listSkillsParams struct{}

type getSkillParams struct {
	Name string `json:"name" jsonschema:"the skill name, as returned by listSkills"`
}

type getSkillFileParams struct {
	Skill string `json:"skill" jsonschema:"the skill name"`
	Path  string `json:"path" jsonschema:"a file listed in the skill's files, e.g. references/host-commands.md"`
}

// skillSummary is what listSkills returns per skill.
type skillSummary struct {
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Tags        []string `json:"tags,omitempty"`
}

// AddTools registers the skill tools and one prompt per skill.
func (t *Tools) AddTools(s *mcp.Server) {
	readOnly := &mcp.ToolAnnotations{ReadOnlyHint: true}
	meta := map[string]any{toolsSetAnn: toolsSet}

	mcp.AddTool(s, &mcp.Tool{
		Name:        "listSkills",
		Meta:        meta,
		Annotations: readOnly,
		Description: `Lists the troubleshooting skills: step-by-step procedures for diagnosing problems on a
Harvester / SUSE Virtualization cluster (e.g. a VM without an IP address, VM connectivity, a VM that does not
start, volume health). Call this first when the user reports a problem, pick the skill that matches, and load
it with getSkill.`,
	}, t.listSkills)

	mcp.AddTool(s, &mcp.Tool{
		Name:        "getSkill",
		Meta:        meta,
		Annotations: readOnly,
		Description: `Returns a troubleshooting skill: the procedure to follow, the tools it uses and its
supporting files. Follow the procedure step by step using the other tools.`,
	}, t.getSkill)

	mcp.AddTool(s, &mcp.Tool{
		Name:        "getSkillFile",
		Meta:        meta,
		Annotations: readOnly,
		Description: `Returns a supporting file of a troubleshooting skill (reference notes, command lists),
as listed in the "files" of getSkill.`,
	}, t.getSkillFile)

	for _, sk := range t.lib.List() {
		sk := sk
		args := []*mcp.PromptArgument{{
			Name:        "cluster",
			Description: "Name or ID of the Harvester cluster (optional; discovered with listClusters when omitted)",
		}}
		for _, a := range sk.Arguments {
			args = append(args, &mcp.PromptArgument{Name: a.Name, Description: a.Description, Required: a.Required})
		}
		s.AddPrompt(&mcp.Prompt{Name: sk.Name, Description: sk.Description, Arguments: args},
			func(_ context.Context, req *mcp.GetPromptRequest) (*mcp.GetPromptResult, error) {
				var values map[string]string
				if req != nil && req.Params != nil {
					values = req.Params.Arguments
				}
				return &mcp.GetPromptResult{
					Description: sk.Description,
					Messages: []*mcp.PromptMessage{{
						Role:    "user",
						Content: &mcp.TextContent{Text: renderPrompt(sk, values)},
					}},
				}, nil
			})
	}
}

func (t *Tools) listSkills(_ context.Context, _ *mcp.CallToolRequest, _ listSkillsParams) (*mcp.CallToolResult, any, error) {
	var out []skillSummary
	for _, sk := range t.lib.List() {
		out = append(out, skillSummary{Name: sk.Name, Description: sk.Description, Tags: sk.Tags})
	}
	return textResult(map[string]any{"skills": out})
}

func (t *Tools) getSkill(_ context.Context, _ *mcp.CallToolRequest, p getSkillParams) (*mcp.CallToolResult, any, error) {
	sk, ok := t.lib.Get(p.Name)
	if !ok {
		return nil, nil, fmt.Errorf("unknown skill %q; available: %s", p.Name, strings.Join(t.lib.Names(), ", "))
	}
	zap.L().Debug("getSkill called", zap.String("skill", sk.Name))
	return textResult(map[string]any{
		"name":         sk.Name,
		"description":  sk.Description,
		"tools":        sk.Tools,
		"files":        sk.Files,
		"usage":        usageRules,
		"instructions": sk.Body,
	})
}

func (t *Tools) getSkillFile(_ context.Context, _ *mcp.CallToolRequest, p getSkillFileParams) (*mcp.CallToolResult, any, error) {
	sk, ok := t.lib.Get(p.Skill)
	if !ok {
		return nil, nil, fmt.Errorf("unknown skill %q; available: %s", p.Skill, strings.Join(t.lib.Names(), ", "))
	}
	content, err := sk.ReadFile(p.Path)
	if err != nil {
		return nil, nil, err
	}
	return textResult(map[string]any{"skill": sk.Name, "path": p.Path, "content": content})
}

func textResult(data any) (*mcp.CallToolResult, any, error) {
	text, err := response.CreateMcpResponseAny(data)
	if err != nil {
		return nil, nil, err
	}
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: text}}}, nil, nil
}

// renderPrompt builds the user message for a skill started as an MCP prompt.
func renderPrompt(sk *skills.Skill, values map[string]string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Troubleshoot a Harvester / SUSE Virtualization problem using the skill %q.\n\n", sk.Name)
	keys := make([]string, 0, len(values))
	for k, v := range values {
		if strings.TrimSpace(v) != "" {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	if len(keys) > 0 {
		b.WriteString("Inputs:\n")
		for _, k := range keys {
			fmt.Fprintf(&b, "- %s: %s\n", k, values[k])
		}
		b.WriteString("\n")
	}
	b.WriteString(usageRules)
	b.WriteString("\n\n")
	b.WriteString(sk.Body)
	if len(sk.Files) > 0 {
		fmt.Fprintf(&b, "\n\nSupporting files (read with getSkillFile): %s\n", strings.Join(sk.Files, ", "))
	}
	return b.String()
}
