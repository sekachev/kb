package cli

import (
	"fmt"
	"maps"
	"slices"
	"sort"
	"strings"
	"text/tabwriter"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"

	"github.com/sekachev/kb/internal/kb"
)

func query(b *kb.Base, o options) (result, error) {
	folder := o.in
	if o.command != "search" && len(o.args) > 0 {
		folder = o.args[0]
	}
	if o.command == "values" && len(o.args) == 1 {
		folder = ""
	}
	folder = kb.Folder(folder)
	docs, err := b.Scope(folder)
	if err != nil {
		return result{}, err
	}

	matches := docs
	for _, filter := range o.where {
		field, value, _ := strings.Cut(filter, "=")
		want := kb.Fold(value)
		filtered := make([]*kb.Document, 0)
		for _, d := range matches {
			value, _ := d.Field(field)
			for _, v := range kb.Strings(value) {
				if kb.Fold(v) == want {
					filtered = append(filtered, d)
					break
				}
			}
		}
		matches = filtered
	}
	if o.command != "search" && o.limit > 0 && len(matches) > o.limit {
		matches = matches[:o.limit]
	}
	rows := make([]map[string]any, 0)
	columns := []string{}
	switch o.command {
	case "list", "find":
		fields := append([]string{}, o.fields...)
		if len(fields) == 0 {
			fields = []string{"title"}
			if a := b.About[folder]; a != nil && len(kb.Strings(a.Meta["view"])) > 0 {
				fields = append(fields, kb.Strings(a.Meta["view"])...)
			} else {
				fields = append(fields, "summary")
			}
		}
		columns = []string{"path"}
		seen := map[string]bool{"path": true}
		for _, f := range fields {
			if !seen[f] {
				columns = append(columns, f)
				seen[f] = true
			}
		}

		for _, d := range matches {
			r := map[string]any{"path": d.Path}
			for _, f := range fields {
				switch f {
				case "title":
					r[f] = d.Title
				case "summary":
					r[f] = d.Summary
				case "id":
					r[f] = d.ID
				case "path":
					r[f] = d.Path
				default:
					r[f], _ = d.Field(f)
				}
			}
			rows = append(rows, r)
		}
	case "values":
		columns = []string{"value", "count"}
		field := o.args[len(o.args)-1]
		counts := map[string]int{}
		for _, d := range matches {
			seen := map[string]bool{}
			value, _ := d.Field(field)
			for _, v := range kb.Strings(value) {
				if !seen[v] {
					counts[v]++
					seen[v] = true
				}
			}
		}
		keys := slices.Sorted(maps.Keys(counts))
		for _, k := range keys {
			rows = append(rows, map[string]any{"value": k, "count": counts[k]})
		}
	case "schema":
		columns = []string{"field", "types", "count", "total", "coverage"}
		counts := map[string]int{}
		types := map[string]map[string]bool{}
		for _, d := range matches {
			for k, v := range d.Meta {
				counts[k]++
				if types[k] == nil {
					types[k] = map[string]bool{}
				}
				t := "string"
				switch v.(type) {
				case []any, []string:
					t = "list"
				case bool:
					t = "boolean"
				case int, int64, uint64, float64:
					t = "number"
				case map[string]any:
					t = "object"
				case nil:
					t = "null"
				}
				types[k][t] = true
			}
		}
		keys := slices.Sorted(maps.Keys(counts))
		for _, k := range keys {
			ts := make([]string, 0)
			for t := range types[k] {
				ts = append(ts, t)
			}
			sort.Strings(ts)
			rows = append(rows, map[string]any{"field": k, "types": ts, "count": counts[k], "total": len(matches), "coverage": float64(counts[k]) / float64(len(matches))})
		}
	case "search":
		columns = []string{"path", "title", "section", "line", "snippet"}
		needle := kb.Fold(o.args[0])
		for _, d := range matches {
			section, snippet := "", ""
			line := 0
			found := false
			for i, text := range strings.Split(d.Body, "\n") {
				if strings.Contains(kb.Fold(text), needle) {
					found = true
					line = d.BodyLine + i
					snippet = searchSnippet(strings.TrimSpace(text), needle)
					for _, h := range d.Headings {
						if h.Line <= line {
							section = h.Title
						}
					}
					break
				}
			}
			if !found {
				keys := slices.Sorted(maps.Keys(d.Meta))
				for _, k := range keys {
					for _, v := range searchable(d.Meta[k]) {
						if strings.Contains(kb.Fold(k), needle) || strings.Contains(kb.Fold(v), needle) {
							found = true
							section = "Метаданные"
							snippet = searchSnippet(k+": "+v, needle)
							break
						}
					}
					if found {
						break
					}
				}
			}
			if found {
				rows = append(rows, map[string]any{"path": d.Path, "title": d.Title, "section": section, "line": line, "snippet": snippet})
				if o.limit > 0 && len(rows) >= o.limit {
					break
				}
			}
		}

	default:
		return result{}, fmt.Errorf("неизвестная команда: %s", o.command)
	}
	var out strings.Builder
	if len(rows) > 0 {
		w := tabwriter.NewWriter(&out, 0, 4, 2, ' ', 0)
		fmt.Fprintln(w, strings.Join(columns, "\t"))
		for _, r := range rows {
			cells := make([]string, 0, len(columns))
			for _, k := range columns {
				v := r[k]
				if o.command == "schema" && k == "coverage" {
					v = fmt.Sprintf("%.0f%%", v.(float64)*100)
				}
				if v == nil {
					cells = append(cells, "")
				} else {
					cells = append(cells, strings.Join(strings.Fields(fmt.Sprint(v)), " "))
				}
			}
			fmt.Fprintln(w, strings.Join(cells, "\t"))
		}
		w.Flush()
	}
	return result{data: rows, text: out.String()}, nil
}

// searchSnippet keeps a bounded rune window around a normalized match.
func searchSnippet(text, needle string) string {
	r := []rune(norm.NFC.String(text))
	if len(r) <= 160 {
		return text
	}
	folded := kb.Fold(text)
	pos := max(0, strings.Index(folded, needle))
	start := min(max(0, utf8.RuneCountInString(folded[:pos])-60), len(r)-160)
	end := start + 160
	out := string(r[start:end])
	if start > 0 {
		out = "…" + out
	}
	if end < len(r) {
		out += "…"
	}
	return out
}

// Traverse structured metadata without disclosing unrelated fields in snippets.
func searchable(v any) []string {
	switch a := v.(type) {
	case map[string]any:
		var items []string
		for _, key := range slices.Sorted(maps.Keys(a)) {
			for _, value := range searchable(a[key]) {
				items = append(items, key+": "+value)
			}
		}
		return items
	case []any:
		var items []string
		for _, value := range a {
			items = append(items, searchable(value)...)
		}
		return items
	default:
		return kb.Strings(a)
	}
}
