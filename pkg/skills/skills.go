// Package skills holds the troubleshooting skills served by the MCP server.
//
// A skill is a markdown playbook that tells an AI agent how to investigate one
// class of problem with this server's tools. Each skill is a directory under
// library/ containing a SKILL.md file with YAML frontmatter, plus optional
// supporting files (e.g. references/*.md):
//
//	---
//	name: vm-no-ip-address
//	description: When to use the skill.
//	tags: [network, dhcp]
//	tools: [getVirtualMachine, getVirtualMachineNetwork]
//	arguments:
//	  - name: vm
//	    description: VM name
//	    required: true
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

// Argument is a value the user supplies when starting a skill as an MCP prompt.
type Argument struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Required    bool   `json:"required,omitempty"`
}

// Skill is a troubleshooting playbook.
type Skill struct {
	Name        string     `json:"name"`
	Description string     `json:"description"`
	Tags        []string   `json:"tags,omitempty"`
	Tools       []string   `json:"tools,omitempty"`
	Arguments   []Argument `json:"arguments,omitempty"`

	// Body is the markdown after the frontmatter.
	Body string `json:"-"`
	// Files are supporting files, relative to the skill directory.
	Files []string `json:"files,omitempty"`

	fsys fs.FS
	dir  string
}

// ReadFile returns a supporting file of the skill.
func (s *Skill) ReadFile(name string) (string, error) {
	clean := path.Clean(strings.TrimPrefix(name, "/"))
	if clean == "." || clean == fileName || strings.HasPrefix(clean, "..") {
		return "", fmt.Errorf("invalid skill file %q", name)
	}
	b, err := fs.ReadFile(s.fsys, path.Join(s.dir, clean))
	if err != nil {
		return "", fmt.Errorf("skill %s has no file %q (files: %s)", s.Name, name, strings.Join(s.Files, ", "))
	}
	return string(b), nil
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

// MustBuiltin is Builtin for package initialisation; the built-in library is
// validated by tests, so an error is a programming error.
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
		s, err := parse(fsys, path.Dir(p))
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
	var names []string
	for _, s := range l.List() {
		names = append(names, s.Name)
	}
	return names
}

func parse(fsys fs.FS, dir string) (*Skill, error) {
	raw, err := fs.ReadFile(fsys, path.Join(dir, fileName))
	if err != nil {
		return nil, err
	}
	raw = bytes.TrimLeft(raw, "\ufeff\r\n\t ")
	if !bytes.HasPrefix(raw, []byte("---")) {
		return nil, errors.New("missing YAML frontmatter")
	}
	end := bytes.Index(raw[3:], []byte("\n---"))
	if end < 0 {
		return nil, errors.New("unterminated YAML frontmatter")
	}
	front, body := raw[3:3+end], raw[3+end+4:]
	if i := bytes.IndexByte(body, '\n'); i >= 0 {
		body = body[i+1:]
	} else {
		body = nil
	}

	s := &Skill{fsys: fsys, dir: dir}
	if err := yaml.Unmarshal(front, s); err != nil {
		return nil, fmt.Errorf("frontmatter: %w", err)
	}
	if s.Name == "" {
		s.Name = path.Base(dir)
	}
	if s.Description == "" {
		return nil, errors.New("description is required")
	}
	s.Body = strings.TrimSpace(string(body))
	s.Files = nil

	err = fs.WalkDir(fsys, dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel := strings.TrimPrefix(p, dir+"/")
		if rel != fileName {
			s.Files = append(s.Files, rel)
		}
		return nil
	})
	return s, err
}
