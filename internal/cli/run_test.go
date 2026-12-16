package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestExamples(t *testing.T) {
	for _, c := range []struct {
		cmd          string
		has, missing string
	}{
		{"sales", "Нужно найти клиента", "atlas.md"},
		{"sales tree --depth 1", "clients/", "atlas.md"},
		{"sales tree clients", "atlas.md", "volkov.md"},
		{"sales list clients --fields title,region", "Северный округ", "Анна Орлова"},
		{"sales meta clients/_about.md", "industry", "Павел"},
		{"sales find clients --where industry=Электростроительство --where region=Южный|округ", "Энергия", "Атлас"},
		{"sales search поставка --in clients --limit 1", "Потребности", "energy.md"},
		{"sales meta atlas mercury retail --fields title", "Меркурий", "industry"},
		{"sales get atlas energy --section Открытые|вопросы", "коробок", "Потребности"},
		{"sales links client-atlas", "projects/mayak.md", "retail.md"},
		{"library values books genre", "фантастика", "industry"},
		{"library find books --where year=2021", "Тихий маяк", "Сад облаков"},
	} {
		t.Run(c.cmd, func(t *testing.T) {
			parts := strings.Split(c.cmd, " ")
			last := len(parts) - 1
			parts[last] = strings.ReplaceAll(parts[last], "|", " ")
			argv := append([]string{"--root", filepath.Join("..", "..", "examples", parts[0])}, parts[1:]...)
			for _, asJSON := range []bool{false, true} {
				if asJSON {
					argv = append(argv, "--json")
				}
				var out, errs bytes.Buffer
				if code := Run(argv, &out, &errs); code != 0 {
					t.Fatalf("%v: %s", argv, errs.String())
				}
				if asJSON && !json.Valid(out.Bytes()) {
					t.Fatal(out.String())
				}
				if !strings.Contains(out.String(), c.has) || strings.Contains(out.String(), c.missing) {
					t.Fatal(out.String())
				}
			}
		})
	}
}

func TestWarnings(t *testing.T) {
	root := t.TempDir()
	for _, file := range []string{"one.md", "two.md"} {
		if err := os.WriteFile(filepath.Join(root, file), []byte("---\nid: duplicate\n---\n# X\n## Y\n## Y\n"), 0644); err != nil {
			t.Fatal(err)
		}
	}
	for _, c := range []struct {
		args []string
		code int
	}{
		{[]string{"list", "--json"}, 3},
		{[]string{"get", "duplicate"}, 1},
		{[]string{"get", "one.md", "Y"}, 1},
		{[]string{"meta", "unknown"}, 1},
		{[]string{"get", "one.md", "--where", "x=1"}, 2},
		{[]string{"find", "--where", "bad"}, 2},
		{[]string{"tree", "--depth", "-1"}, 2},
	} {
		var out, errs bytes.Buffer
		code := Run(append([]string{"--root", root}, c.args...), &out, &errs)
		if code != c.code || errs.Len() == 0 || code == 3 && !json.Valid(out.Bytes()) || code != 3 && out.Len() != 0 {
			t.Errorf("%v code %d, out %s, err %s", c.args, code, out.String(), errs.String())
		}
	}
}
