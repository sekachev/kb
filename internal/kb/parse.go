package kb

import (
	"bytes"
	"fmt"
	"math"
	"path"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/text"
	"go.yaml.in/yaml/v3"
)

func parse(name string, data []byte) (*Document, error) {
	data = bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))
	body := data
	meta := map[string]any{}
	lineBase := 0
	lines := bytes.SplitAfter(data, []byte("\n"))
	if len(lines) > 0 && strings.TrimRight(string(lines[0]), "\r\n") == "---" {
		end := -1
		offset := len(lines[0])
		for i := 1; i < len(lines); i++ {
			if strings.TrimRight(string(lines[i]), "\r\n") == "---" {
				end = i
				break
			}
			offset += len(lines[i])
		}
		if end < 0 {
			return nil, fmt.Errorf("%s: unterminated YAML frontmatter", name)
		}
		var node yaml.Node
		if err := yaml.Unmarshal(data[len(lines[0]):offset], &node); err != nil {
			return nil, fmt.Errorf("%s: YAML: %w", name, err)
		}
		if len(node.Content) == 0 || node.Content[0].Kind != yaml.MappingNode {
			return nil, fmt.Errorf("%s: YAML frontmatter must be a mapping", name)
		}
		v, err := yamlValue(node.Content[0])
		if err != nil {
			return nil, fmt.Errorf("%s: YAML: %w", name, err)
		}
		meta = v.(map[string]any)
		body = data[offset+len(lines[end]):]
		lineBase = end + 1
	}
	d := &Document{Path: name, Meta: meta, Body: string(body), BodyLine: lineBase + 1}
	value := func(k string) string { s, _ := meta[k].(string); return s }
	d.ID = value("id")
	d.Title = value("title")
	d.Summary = value("summary")
	if d.Summary == "" {
		d.Summary = value("description")
	}
	root := goldmark.DefaultParser().Parse(text.NewReader(body))
	lastOffset, currentLine := 0, lineBase+1
	ast.Walk(root, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		if h, ok := n.(*ast.Heading); ok {
			if h.Lines().Len() == 0 {
				return ast.WalkContinue, nil
			}
			seg := h.Lines().At(0)
			start := seg.Start
			for start > 0 && body[start-1] != '\n' {
				start--
			}
			var b strings.Builder
			ast.Walk(h, func(c ast.Node, e bool) (ast.WalkStatus, error) {
				if e {
					switch x := c.(type) {
					case *ast.Text:
						b.Write(x.Segment.Value(body))
					case *ast.String:
						b.Write(x.Value)
					}
				}
				return ast.WalkContinue, nil
			})
			currentLine += bytes.Count(body[lastOffset:start], []byte("\n"))
			lastOffset = start
			d.Headings = append(d.Headings, Heading{Level: h.Level, Line: currentLine, Title: b.String(), Start: start, End: len(body)})
		}
		if l, ok := n.(*ast.Link); ok {
			dest := string(l.Destination)
			if dest != "" && !strings.HasPrefix(dest, "/") && !strings.HasPrefix(dest, "//") && !strings.Contains(strings.SplitN(dest, "/", 2)[0], ":") {
				d.Links = append(d.Links, dest)
			}
		}
		return ast.WalkContinue, nil
	})
	for i := range d.Headings {
		for j := i + 1; j < len(d.Headings); j++ {
			if d.Headings[j].Level <= d.Headings[i].Level {
				d.Headings[i].End = d.Headings[j].Start
				break
			}
		}
	}
	if d.Title == "" && len(d.Headings) > 0 {
		d.Title = d.Headings[0].Title
	}
	if d.Title == "" {
		d.Title = strings.TrimSuffix(path.Base(name), path.Ext(name))
	}
	return d, nil
}

func yamlValue(n *yaml.Node) (any, error) {
	switch n.Kind {
	case yaml.MappingNode:
		m := map[string]any{}
		for i := 0; i < len(n.Content); i += 2 {
			k := n.Content[i]
			if k.Kind != yaml.ScalarNode || k.Tag != "!!str" {
				return nil, fmt.Errorf("mapping keys must be strings at line %d", k.Line)
			}
			if _, ok := m[k.Value]; ok {
				return nil, fmt.Errorf("duplicate key %q at line %d", k.Value, k.Line)
			}
			v, e := yamlValue(n.Content[i+1])
			if e != nil {
				return nil, e
			}
			m[k.Value] = v
		}
		return m, nil
	case yaml.SequenceNode:
		a := make([]any, 0, len(n.Content))
		for _, c := range n.Content {
			v, e := yamlValue(c)
			if e != nil {
				return nil, e
			}
			a = append(a, v)
		}
		return a, nil
	case yaml.ScalarNode:
		if n.Tag == "!!timestamp" {
			return n.Value, nil
		}
		var v any
		if err := n.Decode(&v); err != nil {
			return nil, err
		}
		if f, ok := v.(float64); ok && (math.IsInf(f, 0) || math.IsNaN(f)) {
			return nil, fmt.Errorf("non-finite number at line %d", n.Line)
		}
		switch v.(type) {
		case nil, string, bool, int, int64, uint64, float64:
			return v, nil
		}
		return nil, fmt.Errorf("unsupported scalar at line %d", n.Line)
	default:
		return nil, fmt.Errorf("unsupported YAML node at line %d", n.Line)
	}
}
