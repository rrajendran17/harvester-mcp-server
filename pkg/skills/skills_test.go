package skills

import (
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBuiltin(t *testing.T) {
	lib, err := Builtin()
	require.NoError(t, err)
	require.NotEmpty(t, lib.List())
	for _, s := range lib.List() {
		assert.NotEmpty(t, s.Body, s.Name)
		assert.NotEmpty(t, s.Tools, s.Name)
		assert.NotEmpty(t, s.Description, s.Name)
	}
	s, ok := lib.Get("vm-network-connectivity")
	require.True(t, ok)
	assert.Contains(t, s.Files, "references/host-commands.md")
	content, err := s.ReadFile("references/host-commands.md")
	require.NoError(t, err)
	assert.Contains(t, content, "bridge vlan show")
}

func TestReadFileRejectsTraversal(t *testing.T) {
	lib := MustBuiltin()
	s, _ := lib.Get("vm-network-connectivity")
	for _, p := range []string{"../vm-no-ip-address/SKILL.md", "SKILL.md", "/", "missing.md"} {
		_, err := s.ReadFile(p)
		assert.Error(t, err, p)
	}
}

func TestLoad(t *testing.T) {
	lib, err := Load(fstest.MapFS{
		"a/SKILL.md": {Data: []byte("---\nname: a\ndescription: d\ntools: [x]\narguments:\n  - name: vm\n    required: true\n---\n# Body\n")},
		"b/SKILL.md": {Data: []byte("---\ndescription: unnamed\n---\nbody")},
	})
	require.NoError(t, err)
	a, ok := lib.Get("a")
	require.True(t, ok)
	assert.Equal(t, "# Body", a.Body)
	assert.Equal(t, []Argument{{Name: "vm", Required: true}}, a.Arguments)
	_, ok = lib.Get("b")
	assert.True(t, ok, "name defaults to the directory")

	for name, data := range map[string]string{
		"no frontmatter": "# x",
		"unterminated":   "---\nname: x\n",
		"no description": "---\nname: x\n---\nbody",
	} {
		_, err := Load(fstest.MapFS{"x/SKILL.md": {Data: []byte(data)}})
		assert.Error(t, err, name)
	}
	_, err = Load(fstest.MapFS{
		"x/SKILL.md": {Data: []byte("---\nname: dup\ndescription: d\n---\n")},
		"y/SKILL.md": {Data: []byte("---\nname: dup\ndescription: d\n---\n")},
	})
	assert.ErrorContains(t, err, "duplicate")
}
