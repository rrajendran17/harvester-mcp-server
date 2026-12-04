// Package skills holds the troubleshooting skills served by the MCP server.
//
// A skill is a markdown playbook that tells an AI agent how to investigate one
// class of problem with this server's tools. Each skill is a directory under
// library/ with a SKILL.md file that starts with YAML frontmatter:
//
//	---
//	name: vm-no-ip-address
//	description: When to use the skill.
//	tags: [network, dhcp]
//	tools: [getVirtualMachine, getVirtualMachineNetwork]
//	---
//	# Procedure ...
package skills

import (
	"bytes"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"sort"
	"strings"

	"sigs.k8s.io/yaml"
)

//go:embed all:library
var libraryFS embed.FS

const fileName = "SKILL.md"

// Skill is a troubleshooting playbook.
type Skill struct {
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Tags        []string `json:"tags,omitempty"`
	// Tools are the MCP tools the procedure uses.
	Tools []string `json:"tools,omitempty"`
	// Body is the markdown after the frontmatter.
	Body string `json:"-"`
}

// Library is a set of skills.
type Library struct {
	skills map[string]*Skill
}

// Builtin returns the skills compiled into the server.
func Builtin() (*Library, error) {
	sub, err := fs.Sub(libraryFS, "library")
	if err != nil {
		return nil, err
	}
	return Load(sub)
}

// MustBuiltin is Builtin for initialisation; the built-in library is validated
// by tests, so an error is a programming error.
func MustBuiltin() *Library {
	lib, err := Builtin()
	if err != nil {
		panic(fmt.Sprintf("loading built-in skills: %v", err))
	}
	return lib
}

// Load reads every */SKILL.md in fsys.
func Load(fsys fs.FS) (*Library, error) {
	lib := &Library{skills: map[string]*Skill{}}
	err := fs.WalkDir(fsys, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || d.Name() != fileName {
			return err
		}
		raw, err := fs.ReadFile(fsys, p)
		if err != nil {
			return err
		}
		s, err := parse(raw, path.Base(path.Dir(p)))
		if err != nil {
			return fmt.Errorf("skill %s: %w", p, err)
		}
		if _, dup := lib.skills[s.Name]; dup {
			return fmt.Errorf("duplicate skill name %q", s.Name)
		}
		lib.skills[s.Name] = s
		return nil
	})
	return lib, err
}

// Get returns a skill by name.
func (l *Library) Get(name string) (*Skill, bool) {
	s, ok := l.skills[name]
	return s, ok
}

// List returns all skills sorted by name.
func (l *Library) List() []*Skill {
	out := make([]*Skill, 0, len(l.skills))
	for _, s := range l.skills {
		out = append(out, s)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// Names returns all skill names sorted.
func (l *Library) Names() []string {
	names := make([]string, 0, len(l.skills))
	for _, s := range l.List() {
		names = append(names, s.Name)
	}
	return names
}

// parse splits a SKILL.md into frontmatter and body. dir is the default name.
func parse(raw []byte, dir string) (*Skill, error) {
	raw = bytes.TrimLeft(raw, "\ufeff\r\n\t ")
	if !bytes.HasPrefix(raw, []byte("---")) {
		return nil, errors.New("missing YAML frontmatter")
	}
	end := bytes.Index(raw[3:], []byte("\n---"))
	if end < 0 {
		return nil, errors.New("unterminated YAML frontmatter")
	}
	front, body := raw[3:3+end], raw[3+end+4:]
	// drop the rest of the closing "---" line
	if i := bytes.IndexByte(body, '\n'); i >= 0 {
		body = body[i+1:]
	} else {
		body = nil
	}

	s := &Skill{}
	if err := yaml.Unmarshal(front, s); err != nil {
		return nil, fmt.Errorf("frontmatter: %w", err)
	}
	if s.Name == "" {
		s.Name = dir
	}
	if s.Description == "" {
		return nil, errors.New("description is required")
	}
	s.Body = strings.TrimSpace(string(body))
	return s, nil
}
