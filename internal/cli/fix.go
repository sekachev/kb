package cli

import (
	"bytes"
	"fmt"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/sekachev/kb/internal/kb"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/text"
)

type change struct {
	Path          string `json:"path"`
	Links         int    `json:"links"`
	before, after []byte
}

func fix(b *kb.Base, o options) (result, error) {
	if len(b.Warnings) > 0 {
		return result{}, fmt.Errorf("сначала устраните ошибки загрузки через kb doctor")
	}
	from, to := filepath.ToSlash(o.from), filepath.ToSlash(o.to)
	for _, p := range []string{from, to} {
		if !filepath.IsLocal(p) || path.Clean(p) != p || strings.ContainsAny(p, "\\:") || !strings.EqualFold(path.Ext(p), ".md") {
			return result{}, fmt.Errorf("нужен относительный путь к Markdown внутри базы: %s", p)
		}
	}
	if _, err := os.Lstat(filepath.Join(o.root, from)); !os.IsNotExist(err) {
		return result{}, fmt.Errorf("исходный путь занят или недоступен: %s", from)
	}
	docs := slices.Clone(b.Docs)
	for _, d := range b.About {
		docs = append(docs, d)
	}
	if !slices.ContainsFunc(docs, func(d *kb.Document) bool { return d.Path == to }) {
		return result{}, fmt.Errorf("целевая карточка не найдена: %s", to)
	}
	slices.SortFunc(docs, func(a, b *kb.Document) int { return strings.Compare(a.Path, b.Path) })
	changes := []change{}
	for _, d := range docs {
		if len(d.Links) == 0 {
			continue
		}
		body, count := rewrite(d, from, to)
		if count == 0 {
			continue
		}
		original, err := os.ReadFile(filepath.Join(o.root, d.Path))
		if err != nil {
			return result{}, err
		}
		if !bytes.HasSuffix(original, []byte(d.Body)) {
			return result{}, fmt.Errorf("файл изменён: %s", d.Path)
		}
		n := len(original) - len(d.Body)
		changes = append(changes, change{d.Path, count, original, append(original[:n:n], body...)})
	}
	var report strings.Builder
	fmt.Fprintf(&report, "%s → %s, файлов: %d, запись: %t\n", from, to, len(changes), o.apply)
	for i, c := range changes {
		fmt.Fprintf(&report, "%s (%d)\n", c.Path, c.Links)
		if o.apply {
			if err := c.save(o.root); err != nil {
				return result{}, fmt.Errorf("записано файлов %d из %d, остановка на %s: %w", i, len(changes), c.Path, err)
			}
		}
	}
	return result{map[string]any{"from": from, "to": to, "apply": o.apply, "changes": changes}, report.String()}, nil
}

// Only edit inline links with an exact source span. References, images,
// formatted labels and code examples must never be guessed from text.
func rewrite(d *kb.Document, from, to string) ([]byte, int) {
	body := []byte(d.Body)
	tree := goldmark.DefaultParser().Parse(text.NewReader(body))
	var out bytes.Buffer
	last, count := 0, 0
	dir := path.Dir(d.Path)
	rel, err := filepath.Rel(filepath.FromSlash(dir), filepath.FromSlash(to))
	if err != nil {
		return nil, 0
	}
	replacement := (&url.URL{Path: filepath.ToSlash(rel)}).EscapedPath()
	ast.Walk(tree, func(node ast.Node, enter bool) (ast.WalkStatus, error) {
		link, ok := node.(*ast.Link)
		if !enter || !ok {
			return ast.WalkContinue, nil
		}
		label, ok := link.FirstChild().(*ast.Text)
		if !ok || label != link.LastChild() {
			return ast.WalkContinue, nil
		}
		raw := string(link.Destination)
		end := label.Segment.Stop
		if !bytes.HasPrefix(body[end:], []byte("]("+raw+")")) {
			return ast.WalkContinue, nil
		}
		u, err := url.Parse(raw)
		if err != nil || u.IsAbs() || u.Host != "" || u.Path == "" || path.IsAbs(u.Path) || path.Join(dir, u.Path) != from {
			return ast.WalkContinue, nil
		}
		size := len(raw)
		if i := strings.IndexAny(raw, "?#"); i >= 0 {
			size = i
		}
		out.Write(body[last : end+2])
		out.WriteString(replacement)
		last = end + 2 + size
		count++
		return ast.WalkContinue, nil
	})
	if count == 0 {
		return nil, 0
	}
	out.Write(body[last:])
	return out.Bytes(), count
}

func (c change) save(root string) error {
	name := filepath.Join(root, c.Path)
	info, err := os.Lstat(name)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(name), ".kb-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err = tmp.Write(c.after); err == nil {
		err = tmp.Chmod(info.Mode().Perm())
	}
	closeErr := tmp.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	current, err := os.ReadFile(name)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() || !bytes.Equal(current, c.before) {
		return fmt.Errorf("файл изменён: %s", c.Path)
	}
	return os.Rename(tmp.Name(), name)
}
