package kb

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadAndResolve(t *testing.T) {
	dir := t.TempDir()
	for p, body := range map[string]string{
		"_about.md":              "# Описание",
		"А Б/atlas.md":           "---\nid: a\naliases: [Друг]\n---\n# Атлас",
		"b/atlas.md":             "---\nid: B\n---\n# Второй",
		"c.md":                   "# Без YAML",
		"broken.md":              "---\nfield: [\n---\n",
		".hidden.md":             "# Скрыто",
		".git/example.md":        "# Internal",
		"node_modules/unused.md": "# Dependency",
	} {
		name := filepath.Join(dir, p)
		if err := os.MkdirAll(filepath.Dir(name), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(name, []byte(body), 0644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(filepath.Join(dir, "c.md"), filepath.Join(dir, "linked.md")); err != nil {
		t.Log(err)
	}
	b, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(b.Docs) != 3 || len(b.Warnings) != 1 || !strings.Contains(b.Warnings[0], "broken.md") {
		t.Fatalf("%+v", b)
	}
	for name, title := range map[string]string{"_about.md": "Описание", "дРуГ": "Атлас", "А Б\\atlas.md": "Атлас", "b": "Второй", "Без YAML": "Без YAML"} {
		d, err := b.Resolve(name)
		if err != nil || d.Title != title {
			t.Errorf("%s: %v %v", name, d, err)
		}
	}
	if _, err := b.Resolve("atlas"); err == nil || !strings.Contains(err.Error(), "b/atlas.md") {
		t.Fatal(err)
	}
}

func TestNestedFencesAndYAML(t *testing.T) {
	raw := "---\nsummary: >-\n  Две\n  строки\nextra:\n  enabled: true\n---\nТема\n====\n~~~~markdown\n```\n# Пример\n```\n~~~~\n## **Итог**\n[цель][x]\n\n[x]: a.md#part\n"
	d, err := parse("x.md", []byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	if d.Summary != "Две строки" || len(d.Headings) != 2 || d.Headings[1].Title != "Итог" || d.Headings[1].Line != 15 || len(d.Links) != 1 || d.Links[0] != "a.md#part" {
		t.Fatalf("%+v", d)
	}
}
