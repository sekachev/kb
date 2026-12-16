package cli

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/sekachev/kb/internal/kb"
)

func TestDoctorDiagnostics(t *testing.T) {
	root := t.TempDir()
	files := map[string]string{
		"_about.md":     "---\nread_when: Описание базы\n---\n[карточка](folder/a.md#нет)\n",
		"folder/a.md":   "---\nid: test\n---\n# Вопросы: что дальше?\n# Вопросы: что дальше?\n[якорь](#вопросы-что-дальше-1)\n[кодировка](#%D0%B2%D0%BE%D0%BF%D1%80%D0%BE%D1%81%D1%8B-%D1%87%D1%82%D0%BE-%D0%B4%D0%B0%D0%BB%D1%8C%D1%88%D0%B5)\n[файл](../image.png)\n[нет](missing.md)\n[внешняя](https://example.test/)\n",
		"folder/b.md":   "---\nid: TEST\ntype: test\ntitle: Тест\ndescription: Пример\nread_when: [Тест]\n---\n[опечатка](a.md#нет)\n[выход](../../outside.md)\n",
		"folder/bad.md": "---\nid: x\nid: y\n---\n",
		"image.png":     "",
	}
	for name, content := range files {
		filename := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(filename), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filename, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	base, err := kb.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	output, incomplete, err := doctor(base, root)
	if err != nil || !incomplete {
		t.Fatalf("doctor incomplete = %v, error = %v", incomplete, err)
	}
	got := map[string]int{}
	for _, d := range output.data.(map[string]any)["diagnostics"].([]diagnostic) {
		got[d.Code]++
	}
	want := map[string]int{"invalid_yaml": 1, "duplicate_id": 1, "broken_link": 2, "broken_anchor": 2, "missing_about": 1, "missing_field": 3, "missing_read_when": 1, "broad_read_when": 1, "empty_body": 2}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("diagnostic counts = %v, want %v\n%s", got, want, output.text)
	}
}

func TestDoctorRecommendationsAreNonblocking(t *testing.T) {
	root := t.TempDir()
	base, err := kb.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	output, incomplete, err := doctor(base, root)
	if err != nil || incomplete || !strings.Contains(output.text, "Рекомендация: _about.md") {
		t.Fatalf("doctor output = %q, incomplete = %v, error = %v", output.text, incomplete, err)
	}
}

func TestDoctorQualityRecommendations(t *testing.T) {
	root := t.TempDir()
	files := map[string]string{
		"_about.md": "---\nread_when: Описание базы\n---\nОписание.\n",
		"a.md":      "---\nid: a\ntype: test\ntitle: A\nsummary: A\nread_when: [Обзор, Общая ситуация]\naliases: [Общее имя, Общее имя]\n---\n# Раздел\n- [Другая](b.md)\n",
		"b.md":      "---\nid: b\ntype: test\ntitle: B\nsummary: B\nread_when: [общая   ситуация]\naliases: [общее имя]\n---\nФакт.\n",
	}
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(root, name), []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	base, err := kb.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	output, incomplete, err := doctor(base, root)
	if err != nil || incomplete {
		t.Fatalf("incomplete=%v error=%v", incomplete, err)
	}
	got := map[string]int{}
	for _, d := range output.data.(map[string]any)["diagnostics"].([]diagnostic) {
		if d.Severity != "recommendation" {
			t.Fatalf("unexpected error: %+v", d)
		}
		got[d.Code]++
	}
	want := map[string]int{"broad_read_when": 1, "duplicate_read_when": 2, "duplicate_alias": 2, "empty_body": 1}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v want %v", got, want)
	}
}

func TestDoctorReadWhenTemplate(t *testing.T) {
	root := t.TempDir()
	for _, tname := range []string{"Атлас", "Энергия", "Маяк"} {
		data := "---\ntitle: " + tname + "\nread_when: Что известно по теме «" + tname + "»?\n---\nСведения"
		if err := os.WriteFile(filepath.Join(root, tname+".md"), []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	b, err := kb.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	r, failed, err := doctor(b, root)
	if err != nil || failed {
		t.Fatal(err)
	}
	n := 0
	for _, d := range r.data.(map[string]any)["diagnostics"].([]diagnostic) {
		if d.Code == "template_read_when" {
			n++
		}
	}
	if n != 3 || readingTemplate("когда читать", "да") != "" {
		t.Fatal(n)
	}
}
