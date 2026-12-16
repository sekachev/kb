package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFix(t *testing.T) {
	root := t.TempDir()
	original := "\xef\xbb\xbf---\r\ntitle: '[a](old.md)'\r\n---\r\n[a](old.md?q#top) [b](./old.md)\r\n`[a](old.md)` ![b](old.md)\n~~~\n[a](old.md)\n~~~\n[a][ref]\n\n[ref]: old.md\n"
	for name, s := range map[string]string{"_about.md": original, "sub/item.md": "[old](../old.md)", "data/new file.md": "# Top"} {
		fn := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(fn), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(fn, []byte(s), 0600); err != nil {
			t.Fatal(err)
		}
	}
	read := func(name string) string {
		b, err := os.ReadFile(filepath.Join(root, name))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	run := func(code int, flags ...string) string {
		var buf bytes.Buffer
		if got := Run(append([]string{"--root", root, "fix"}, flags...), &buf, &buf); got != code {
			t.Fatalf("code %d: %s", got, buf.String())
		}
		return buf.String()
	}
	for _, p := range []string{"../bad.md", "sub/../bad.md", "_about.md", "/bad.md"} {
		run(1, "--from", p, "--to", "data/new file.md", "--apply")
	}
	run(1, "--from", "old.md", "--to", "missing.md", "--apply")
	run(2, "--apply")
	args := []string{"--from", "old.md", "--to", "data/new file.md", "--json"}
	if !strings.Contains(run(0, args...), `"links":2`) || read("_about.md") != original {
		t.Fatal("preview")
	}
	args = append(args, "--apply")
	run(0, args...)
	want := strings.Replace(original, "[a](old.md?q#top) [b](./old.md)", "[a](data/new%20file.md?q#top) [b](data/new%20file.md)", 1)
	if got := read("_about.md"); got != want || read("sub/item.md") != "[old](../data/new%20file.md)" {
		t.Fatalf("%q", got)
	}
	if !strings.Contains(run(0, args...), `"changes":[]`) {
		t.Fatal("second run")
	}
}

func TestFixRefusesChangedFile(t *testing.T) {
	root := t.TempDir()
	name := filepath.Join(root, "card.md")
	if err := os.WriteFile(name, []byte("edited"), 0600); err != nil {
		t.Fatal(err)
	}
	c := change{Path: "card.md", before: []byte("old"), after: []byte("new")}
	if err := c.save(root); err == nil {
		t.Fatal("overwrote user changes")
	}
	got, err := os.ReadFile(name)
	if err != nil || string(got) != "edited" {
		t.Fatal("concurrent change lost")
	}
}

func TestFixSkipsSymlinks(t *testing.T) {
	root := t.TempDir()
	outside := filepath.Join(t.TempDir(), "target.md")
	if err := os.WriteFile(outside, []byte("[link](old.md)"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(root, "alias.md")); err != nil {
		t.Skip(err)
	}
	if err := os.WriteFile(filepath.Join(root, "new.md"), []byte("# Moved"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name string
		code int
	}{{"alias.md", 1}, {"new.md", 0}} {
		var buf bytes.Buffer
		if code := Run([]string{"--root", root, "fix", "--from", "old.md", "--to", test.name, "--apply"}, &buf, &buf); code != test.code {
			t.Fatal(buf.String())
		}
	}
	if v, err := os.ReadFile(outside); err != nil || string(v) != "[link](old.md)" {
		t.Fatal("external file changed")
	}
}
