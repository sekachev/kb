package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sekachev/kb/internal/kb"
)

func TestContextRankingAndBatch(t *testing.T) {
	dir := t.TempDir()
	files := map[string]string{"a.md": "---\nid: MAIL-42\ntitle: Атлас\n---\n# Проекты\nДоговор подписан.\n\nПоставка кабеля 120 метров в июне. Источник MAIL-42.\n", "b.md": "---\ntitle: Энергия\n---\nПоставка кабеля 20 метров.\n"}
	for name, data := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	b, err := kb.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	batch := filepath.Join(t.TempDir(), "queries.json")
	raw, _ := json.Marshal([]string{"Атлас 120 кабель", "MAIL-42"})
	os.WriteFile(batch, raw, 0600)
	r, err := contextQuery(b, options{batch: batch, limit: 1, json: true})
	if err != nil {
		t.Fatal(err)
	}
	groups := r.data.([]contextGroup)
	if len(groups) != 2 || len(groups[0].Results) != 1 || groups[0].Results[0].Path != "a.md" || groups[0].Results[0].Line != 8 || groups[1].Results[0].Path != "a.md" {
		t.Fatalf("unexpected: %+v", groups)
	}
}

func TestContextScopeDepthAndLimit(t *testing.T) {
	dir := t.TempDir()
	os.Mkdir(filepath.Join(dir, "folder"), 0700)
	os.WriteFile(filepath.Join(dir, "folder", "a.md"), []byte("# Альфа\nКабель поставлен. [Источник](%D0%B1.md)\n\n#hashtag это строка\n"), 0600)
	os.WriteFile(filepath.Join(dir, "folder", "б.md"), []byte("# Связь\nДругой факт.\n"), 0600)
	os.WriteFile(filepath.Join(dir, "outside.md"), []byte("Кабель снаружи."), 0600)
	b, err := kb.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	o := options{args: []string{"кабеля"}, in: "folder", json: true, depth: 0}
	r, err := contextQuery(b, o)
	if err != nil {
		t.Fatal(err)
	}
	g := r.data.([]contextGroup)[0]
	if len(g.Results) != 1 || g.Results[0].Path != "folder/a.md" {
		t.Fatalf("depth 0: %+v", g)
	}
	o.depth = 1
	r, err = contextQuery(b, o)
	if err != nil {
		t.Fatal(err)
	}
	g = r.data.([]contextGroup)[0]
	if len(g.Results) != 2 {
		t.Fatalf("depth 1: %+v", g)
	}
	o.depth = 0
	o.maxChars = 55
	o.json = false
	r, err = contextQuery(b, o)
	if err != nil {
		t.Fatal(err)
	}
	if len([]rune(r.text)) > 55 || !strings.Contains(r.text, "Кабель") {
		t.Fatalf("limit: %q", r.text)
	}
	for i := 0; i < 20; i++ {
		r2, e := contextQuery(b, o)
		if e != nil || r.text != r2.text {
			t.Fatal("nondeterministic", e)
		}
	}
}
func TestContextMetadataAndBatchErrors(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "empty.md"), []byte("---\ntitle: Особенный\nread_when: важная операция\n---\n"), 0600)
	b, e := kb.Load(dir)
	if e != nil {
		t.Fatal(e)
	}
	r, e := contextQuery(b, options{args: []string{"операции"}, json: true})
	if e != nil || len(r.data.([]contextGroup)[0].Results) != 1 {
		t.Fatalf("metadata: %+v %v", r, e)
	}
	batch := filepath.Join(dir, "input.json")
	os.WriteFile(batch, []byte(`{"bad":true}`), 0600)
	if _, e = contextQuery(b, options{batch: batch}); e == nil {
		t.Fatal("expected batch error")
	}
}

func TestContextSourceAndLinkRanking(t *testing.T) {
	dir := t.TempDir()
	for name, s := range map[string]string{
		"nav.md": "# Опись\n[Кабель северная поставка](a.md)\n",
		"a.md":   "# Кабель\nСеверная поставка подтверждена. Источник Q045.\n\n~~~\n#include <specialvalue>\n~~~\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(s), 0600); err != nil {
			t.Fatal(err)
		}
	}
	b, err := kb.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{"кабель северная поставка", "Q045", "specialvalue"} {
		r, e := contextQuery(b, options{args: []string{q}, limit: 1})
		if e != nil || !strings.Contains(r.text, "a.md:") || q == "specialvalue" && !strings.Contains(r.text, "#include") {
			t.Fatalf("query %q: %v %s", q, e, r.text)
		}
	}
}

func TestContextWindowLines(t *testing.T) {
	dir := t.TempDir()
	input := "Первая строка о другом.\nВторая строка о другом.\nТретья содержит уникальноеслово и источник."
	if err := os.WriteFile(filepath.Join(dir, "note.md"), []byte(input), 0600); err != nil {
		t.Fatal(err)
	}
	b, e := kb.Load(dir)
	if e != nil {
		t.Fatal(e)
	}
	r, e := contextQuery(b, options{args: []string{"уникальноеслово"}, maxChars: 30, json: true})
	if e != nil {
		t.Fatal(e)
	}
	h := r.data.([]contextGroup)[0].Results[0]
	if h.Line != 3 || h.EndLine != 3 || !strings.Contains(input, h.Text) {
		t.Fatalf("%+v", h)
	}
}

func TestContextDateTerms(t *testing.T) {
	for _, s := range []string{"Срок до 2 декабря", "2025-12-02", "02.12.2025", "2/12"} {
		if contextTerms(s)["@12-02"] != 1 {
			t.Fatal(s)
		}
	}
	if contextTerms("12.02.2025")["@12-02"] != 0 {
		t.Fatal("day/month reversed")
	}
}
