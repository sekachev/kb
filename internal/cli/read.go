package cli

import (
	"fmt"
	"net/url"
	"path"
	"sort"
	"strings"

	"github.com/sekachev/kb/internal/kb"
	"go.yaml.in/yaml/v3"
)

func read(b *kb.Base, o options) (result, error) {
	if o.command == "get" && len(o.args) == 2 && o.section == "" {
		o.section = o.args[1]
		o.args = o.args[:1]
	}
	var out strings.Builder
	rows := make([]map[string]any, 0, len(o.args))
	for _, ref := range o.args {
		d, err := b.Resolve(ref)
		if err != nil {
			return result{}, err
		}
		row := map[string]any{"path": d.Path}
		switch o.command {
		case "get":
			body, err := extract(d, o.section)
			if err != nil {
				return result{}, err
			}
			row["content"] = body
			if len(o.args) > 1 {
				fmt.Fprintf(&out, "— %s —\n", d.Path)
			}
			fmt.Fprintln(&out, strings.TrimRight(body, "\r\n"))
		case "meta":
			meta := d.Meta
			if len(o.fields) > 0 {
				meta = map[string]any{}
				for _, field := range o.fields {
					if val, ok := d.Field(field); ok {
						meta[field] = val
					}
				}
			}
			row["meta"] = meta
			if !o.json {
				y, err := yaml.Marshal(meta)
				if err != nil {
					return result{}, err
				}
				fmt.Fprintf(&out, "— %s —\n%s", d.Path, y)
			}
		case "outline":
			fmt.Fprintln(&out, d.Path)
			for _, h := range d.Headings {
				fmt.Fprintf(&out, "L%d  %s%s\n", h.Line, strings.Repeat("  ", h.Level-1), h.Title)
			}
			return result{map[string]any{"path": d.Path, "headings": append([]kb.Heading{}, d.Headings...)}, out.String()}, nil
		case "links":
			in, outgoing := relations(b, d)
			fmt.Fprintln(&out, d.Path)
			for _, v := range outgoing {
				fmt.Fprintln(&out, "  →", v)
			}
			for _, v := range in {
				fmt.Fprintln(&out, "  ←", v)
			}
			return result{map[string]any{"path": d.Path, "incoming": in, "outgoing": outgoing}, out.String()}, nil
		}
		rows = append(rows, row)
	}
	return result{rows, out.String()}, nil
}

func extract(d *kb.Document, section string) (string, error) {
	if section == "" {
		return d.Body, nil
	}
	var found *kb.Heading
	for i, h := range d.Headings {
		if kb.Fold(h.Title) == kb.Fold(section) {
			if found != nil {
				return "", fmt.Errorf("%s: раздел %q неоднозначен (строки %d и %d)", d.Path, section, found.Line, h.Line)
			}
			found = &d.Headings[i]
		}
	}
	if found == nil {
		return "", fmt.Errorf("%s: раздел %q не найден", d.Path, section)
	}
	return d.Body[found.Start:found.End], nil
}

func relations(b *kb.Base, target *kb.Document) ([]string, []string) {
	incoming, outgoing := map[string]bool{}, map[string]bool{}
	for _, d := range b.Docs {
		for _, link := range d.Links {
			u, err := url.Parse(link)
			if err != nil || u.Path == "" || u.IsAbs() || u.Host != "" || path.IsAbs(u.Path) {
				continue
			}
			dest := path.Join(path.Dir(d.Path), u.Path)
			if dest == ".." || strings.HasPrefix(dest, "../") {
				continue
			}
			if d == target {
				if u.Fragment != "" {
					dest += "#" + u.Fragment
				}
				outgoing[dest] = true
			} else if dest == target.Path {
				incoming[d.Path] = true
			}
		}
	}
	keys := func(m map[string]bool) []string {
		names := make([]string, 0, len(m))
		for k := range m {
			names = append(names, k)
		}
		sort.Strings(names)
		return names
	}
	return keys(incoming), keys(outgoing)
}
