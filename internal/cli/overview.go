package cli

import (
	"fmt"
	"path"
	"sort"
	"strings"
	"text/tabwriter"

	"github.com/sekachev/kb/internal/kb"
)

type entry struct {
	Path     string   `json:"path"`
	Title    string   `json:"title,omitempty"`
	Summary  string   `json:"summary,omitempty"`
	Count    int      `json:"count,omitempty"`
	ReadWhen []string `json:"read_when,omitempty"`
}

func overview(b *kb.Base, o options) (result, error) {
	folder := ""
	if len(o.args) > 0 {
		folder = kb.Folder(o.args[0])
	}
	docs, err := b.Scope(folder)
	if err != nil {
		return result{}, err
	}
	prefix := ""
	if folder != "" {
		prefix = folder + "/"
	}
	depth := o.depth
	if o.command == "map" {
		depth = 1
	}
	entries := map[string]entry{}
	for _, d := range docs {
		parts := strings.Split(strings.TrimPrefix(d.Path, prefix), "/")
		for i := range parts {
			if depth > 0 && i >= depth {
				break
			}
			key := prefix + strings.Join(parts[:i+1], "/")
			if i == len(parts)-1 {
				e := entry{Path: key, Title: d.Title}
				if o.command == "map" {
					e.Summary = d.Summary
					e.ReadWhen = kb.Strings(d.Meta["read_when"])
				}
				entries[key] = e
			} else {
				e := entries[key+"/"]
				e.Path = key + "/"
				e.Count++
				if about := b.About[key]; about != nil {
					e.Title = about.Title
					if o.command == "map" {
						e.Summary = about.Summary
						e.ReadWhen = kb.Strings(about.Meta["read_when"])
					}
				}
				entries[e.Path] = e
			}
		}
	}
	keys := make([]string, 0, len(entries))
	for k := range entries {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	rows := make([]entry, 0, len(keys))
	var out strings.Builder
	title, summary := "KB", ""
	if a := b.About[folder]; a != nil {
		title, summary = a.Title, a.Summary
	}
	fmt.Fprintf(&out, "%s · %d док.\n", title, len(docs))
	if summary != "" {
		fmt.Fprintln(&out, summary)
	}
	tw := tabwriter.NewWriter(&out, 0, 4, 2, ' ', 0)
	for _, key := range keys {
		e := entries[key]
		rows = append(rows, e)
		label := e.Path
		if o.command == "tree" {
			name := strings.TrimSuffix(strings.TrimPrefix(e.Path, prefix), "/")
			label = strings.Repeat("  ", strings.Count(name, "/")) + path.Base(name)
			if e.Count > 0 {
				label += "/"
			}
		}
		count := ""
		if e.Count > 0 {
			count = fmt.Sprint(e.Count)
		}
		info := e.Title
		if e.Summary != "" {
			info += " — " + e.Summary
		}
		if len(e.ReadWhen) > 0 {
			info += " · когда читать: " + strings.Join(e.ReadWhen, ", ")
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\n", label, count, strings.Join(strings.Fields(info), " "))
	}
	tw.Flush()
	return result{map[string]any{"title": title, "summary": summary, "count": len(docs), "entries": rows}, out.String()}, nil
}
