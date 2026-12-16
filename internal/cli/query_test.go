package cli

import (
	"github.com/sekachev/kb/internal/kb"
	"strings"
	"testing"
)

func TestQuery(t *testing.T) {
	b := &kb.Base{Docs: []*kb.Document{{Path: "clients/a.md", Title: "Клиент", Body: "# Договор\nРешение принято", BodyLine: 8, Headings: []kb.Heading{{Title: "Договор", Line: 8}}, Meta: map[string]any{"industry": []any{"Торговля"}, "aliases": []any{"Альфа"}}}}, About: map[string]*kb.Document{"clients": {Meta: map[string]any{"view": []any{"industry", "title"}}}}}
	t.Run("view and filter", func(t *testing.T) {
		r, e := query(b, options{command: "list", args: []string{"clients/"}, where: []string{"industry=торговля"}})
		if e != nil {
			t.Fatal(e)
		}
		rows := r.data.([]map[string]any)
		if len(rows) != 1 || rows[0]["title"] != "Клиент" || !strings.HasPrefix(r.text, "path") {
			t.Fatalf("%+v %s", rows, r.text)
		}
	})
	t.Run("search body", func(t *testing.T) {
		r, e := query(b, options{command: "search", args: []string{"решение"}})
		if e != nil {
			t.Fatal(e)
		}
		row := r.data.([]map[string]any)[0]
		if row["line"] != 9 || row["section"] != "Договор" {
			t.Fatal(row)
		}
	})
	t.Run("search metadata", func(t *testing.T) {
		r, e := query(b, options{command: "search", args: []string{"альфа"}})
		if e != nil {
			t.Fatal(e)
		}
		row := r.data.([]map[string]any)[0]
		if row["section"] != "Метаданные" {
			t.Fatal(row)
		}
	})
	t.Run("empty", func(t *testing.T) {
		r, e := query(b, options{command: "search", args: []string{"нет"}})
		if e != nil || len(r.data.([]map[string]any)) != 0 {
			t.Fatal(r, e)
		}
	})
}

func TestSearchSnippetAndMetadata(t *testing.T) {
	b := &kb.Base{Docs: []*kb.Document{{Path: "a.md", Body: strings.Repeat("я", 200) + " Искомое " + strings.Repeat("б", 200), BodyLine: 3, Meta: map[string]any{"aliases": []any{"Особый псевдоним"}, "secret": "не показывать"}}}}
	r, e := query(b, options{command: "search", args: []string{"искомое"}, limit: 1})
	if e != nil {
		t.Fatal(e)
	}
	s := r.data.([]map[string]any)[0]["snippet"].(string)
	if !strings.Contains(s, "Искомое") || len([]rune(s)) > 162 {
		t.Fatal(s)
	}
	r, e = query(b, options{command: "search", args: []string{"псевдоним"}})
	if e != nil {
		t.Fatal(e)
	}
	s = r.data.([]map[string]any)[0]["snippet"].(string)
	if !strings.Contains(s, "Особый псевдоним") || strings.Contains(s, "не показывать") {
		t.Fatal(s)
	}
}

func TestNestedFields(t *testing.T) {
	b := &kb.Base{Docs: []*kb.Document{{Path: "x.md", Meta: map[string]any{"details": map[string]any{"region": "Север"}}}}}
	r, err := query(b, options{command: "find", fields: []string{"details.region"}, where: []string{"details.region=север"}})
	if err != nil || !strings.Contains(r.text, "Север") {
		t.Fatal(r, err)
	}
	r, err = query(b, options{command: "values", args: []string{"details.region"}})
	if err != nil || !strings.Contains(r.text, "Север") {
		t.Fatal(r, err)
	}
}
