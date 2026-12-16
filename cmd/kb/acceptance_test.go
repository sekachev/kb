package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sekachev/kb/internal/cli"
)

func fixture(t testing.TB, root, name, content string) {
	t.Helper()
	path := filepath.Join(root, name)
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}
}
func run(t testing.TB, root string, args ...string) (string, int) {
	t.Helper()
	var out, stderr bytes.Buffer
	code := cli.Run(append([]string{"--root", root}, args...), &out, &stderr)
	if code != 0 {
		t.Logf("%v: %s", args, stderr.String())
	}
	return out.String(), code
}
func TestAcceptance(t *testing.T) {
	root := t.TempDir()
	card := "---\nid: atlas\ntype: client\ntitle: Атлас\nsummary: Поставки\naliases: [Общий]\nindustry: электростроительство\nregion: Север\n---\n# Атлас\n## Открытые вопросы\nНужен договор.\n### Сроки\nДо мая.\n```markdown\n## Ложный заголовок\n```\n## Другое\nКонец.\n"
	fixture(t, root, "clients/atlas.md", card)
	fixture(t, root, "clients/mercury.md", "---\nid: mercury\ntype: client\ntitle: Меркурий\nsummary: Поставка\naliases: [Общий]\nindustry: электростроительство\nregion: Юг\n---\n# Меркурий\nСвязь: [Атлас](atlas.md)\n")
	for _, id := range []string{"atlas", "mercury"} {
		output, code := run(t, root, "links", id)
		if code != 0 || !strings.Contains(output, map[string]string{"atlas": "mercury", "mercury": "atlas"}[id]) {
			t.Errorf("links %s: %s", id, output)
		}
	}
	before, _ := os.ReadFile(filepath.Join(root, "clients/atlas.md"))
	for _, args := range [][]string{{}, {"tree", "clients", "--depth", "2"}, {"list", "clients", "--fields", "title,region"}, {"schema", "clients"}, {"values", "clients", "industry"}, {"find", "clients", "--where", "industry=электростроительство"}, {"search", "Поставка", "--in", "clients"}, {"meta", "atlas", "mercury", "--fields", "title,summary"}, {"outline", "atlas"}, {"get", "atlas", "Открытые вопросы"}, {"links", "mercury"}, {"version"}} {
		if _, code := run(t, root, args...); code != 0 {
			t.Errorf("command failed: %v", args)
		}
	}
	section, _ := run(t, root, "get", "atlas", "Открытые вопросы")
	if !strings.Contains(section, "До мая") || strings.Contains(section, "Конец.") {
		t.Errorf("section boundaries: %s", section)
	}
	outline, _ := run(t, root, "outline", "atlas")
	if strings.Contains(outline, "Ложный заголовок") {
		t.Errorf("fenced heading in outline: %s", outline)
	}
	if _, code := run(t, root, "meta", "Общий"); code == 0 {
		t.Error("ambiguous alias accepted")
	}
	output, code := run(t, root, "--json", "list", "clients")
	if code != 0 || !json.Valid([]byte(output)) {
		t.Errorf("invalid JSON: %s", output)
	}
	after, _ := os.ReadFile(filepath.Join(root, "clients/atlas.md"))
	if !bytes.Equal(before, after) {
		t.Error("read modified card")
	}
}
func BenchmarkSearch(b *testing.B) {
	for _, n := range []int{100, 1000, 10000} {
		b.Run(fmt.Sprint(n), func(b *testing.B) {
			root := b.TempDir()
			for i := 0; i < n; i++ {
				fixture(b, root, fmt.Sprintf("clients/%05d.md", i), fmt.Sprintf("---\nid: c%05d\ntype: client\ntitle: Клиент %d\nsummary: Поставка оборудования\nindustry: электростроительство\n---\n# Клиент\nПоставка оборудования.\n", i, i))
			}
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				output, code := run(b, root, "search", "Поставка", "--in", "clients")
				if code != 0 {
					b.Fatal("search failed")
				}
				b.ReportMetric(float64(len(output)), "output-bytes")
			}
		})
	}
}
