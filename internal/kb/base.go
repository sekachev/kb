// Package kb reads plain Markdown trees. Paths inside a base always use '/'.
package kb

import (
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"golang.org/x/text/unicode/norm"
)

type Heading struct {
	Level      int    `json:"level"`
	Line       int    `json:"line"`
	Title      string `json:"title"`
	Start, End int    `json:"-"`
}

type Document struct {
	Path, ID, Title, Summary, Body string
	BodyLine                       int // first line after the front matter (one-based)
	Meta                           map[string]any
	Headings                       []Heading
	Links                          []string
}

type Base struct {
	Docs     []*Document
	About    map[string]*Document
	Warnings []string
}

func Strings(v any) []string {
	switch a := v.(type) {
	case nil, map[string]any:
		return nil
	case []string:
		return a
	case []any:
		var items []string
		for _, item := range a {
			items = append(items, Strings(item)...)
		}
		return items
	default:
		return []string{fmt.Sprint(a)}
	}
}

func Fold(s string) string { return strings.ToLower(norm.NFC.String(s)) }

func Folder(s string) string {
	s = path.Clean(strings.ReplaceAll(s, "\\", "/"))
	if s == "." {
		return ""
	}
	return s
}

func (b *Base) Scope(folder string) ([]*Document, error) {
	folder = Folder(folder)
	if folder == "" {
		return b.Docs, nil
	}
	var docs []*Document
	for _, d := range b.Docs {
		if strings.HasPrefix(d.Path, folder+"/") {
			docs = append(docs, d)
		}
	}
	if len(docs) == 0 && b.About[folder] == nil {
		return nil, fmt.Errorf("раздел не найден: %s", folder)
	}
	return docs, nil
}

// Load reads regular files only. A malformed document must not make unrelated
// knowledge inaccessible, but incomplete results are reported to the caller.
func Load(root string) (*Base, error) {
	st, err := os.Stat(root)
	if err != nil {
		return nil, err
	}
	if !st.IsDir() {
		return nil, fmt.Errorf("ожидалась папка: %s", root)
	}
	b := &Base{About: map[string]*Document{}}
	ids := map[string]string{}
	err = fs.WalkDir(os.DirFS(root), ".", func(name string, ent fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if ent.IsDir() {
			if name != "." && (strings.HasPrefix(ent.Name(), ".") || ent.Name() == "node_modules") {
				return fs.SkipDir
			}
			return nil
		}
		if !ent.Type().IsRegular() || strings.HasPrefix(ent.Name(), ".") || !strings.EqualFold(path.Ext(name), ".md") {
			return nil
		}
		raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(name)))
		if err != nil {
			return err
		}
		d, err := parse(name, raw)
		if err != nil {
			b.Warnings = append(b.Warnings, err.Error())
			return nil
		}
		if ent.Name() == "_about.md" {
			b.About[Folder(path.Dir(name))] = d
			return nil
		}
		if d.ID != "" {
			key := Fold(d.ID)
			if other, ok := ids[key]; ok {
				b.Warnings = append(b.Warnings, fmt.Sprintf("повтор ID %q: %s, %s", d.ID, other, name))
			} else {
				ids[key] = name
			}
		}
		b.Docs = append(b.Docs, d)
		return nil
	})
	return b, err
}

func (b *Base) Resolve(ref string) (*Document, error) {
	key := Fold(Folder(ref))
	if key == "" {
		return nil, fmt.Errorf("пустая ссылка на документ")
	}
	if path.Base(key) == "_about.md" {
		if d := b.About[Folder(path.Dir(Folder(ref)))]; d != nil {
			return d, nil
		}
	}
	var candidates [3][]*Document
	for _, d := range b.Docs {
		stem := strings.TrimSuffix(d.Path, path.Ext(d.Path))
		switch {
		case Fold(d.Path) == key || Fold(stem) == key && strings.Contains(key, "/"):
			candidates[0] = append(candidates[0], d)
		case Fold(d.ID) == key:
			candidates[1] = append(candidates[1], d)
		default:
			for _, v := range append([]string{path.Base(stem), d.Title}, Strings(d.Meta["aliases"])...) {
				if Fold(v) == key {
					candidates[2] = append(candidates[2], d)
					break
				}
			}
		}
	}
	for _, group := range candidates {
		if len(group) == 1 {
			return group[0], nil
		}
		if len(group) > 1 {
			names := []string{}
			for _, d := range group {
				names = append(names, d.Path)
			}
			sort.Strings(names)
			return nil, fmt.Errorf("неоднозначное имя %q, укажите путь: %s", ref, strings.Join(names, ", "))
		}
	}
	return nil, fmt.Errorf("документ не найден: %s", ref)
}

// Field resolves a top-level key or a dotted path through YAML mappings.
// A literal key wins so existing metadata with dots stays addressable.
func (d *Document) Field(name string) (any, bool) {
	m := d.Meta
	for {
		if v, ok := m[name]; ok {
			return v, true
		}
		key, rest, ok := strings.Cut(name, ".")
		if !ok {
			return nil, false
		}
		m, ok = m[key].(map[string]any)
		if !ok {
			return nil, false
		}
		name = rest
	}
}
