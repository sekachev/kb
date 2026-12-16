package kb

import "testing"

func TestParse(t *testing.T) {
	d, err := parse("a.md", []byte("\xef\xbb\xbf---\r\ntitle: Тест\r\ndate: 2020-01-01\r\n---\r\n# Первый\r\n\r\n## Подраздел\r\n[x](other.md)\r\n\r\n# Второй\r\n"))
	if err != nil {
		t.Fatal(err)
	}
	if d.Title != "Тест" || d.Meta["date"] != "2020-01-01" || len(d.Headings) != 3 || d.Headings[0].Line != 5 || len(d.Links) != 1 {
		t.Fatalf("unexpected: %+v", d)
	}
	if d.Body[d.Headings[0].End:] != "# Второй\r\n" {
		t.Fatal(d.Headings)
	}
}
func TestInvalidFrontmatter(t *testing.T) {
	for _, s := range []string{"---\na: 1\na: 2\n---\n", "---\n[\n---\n", "---\na: 1\n"} {
		if _, err := parse("x.md", []byte(s)); err == nil {
			t.Fatalf("expected error for %q", s)
		}
	}
}

func TestEmptyHeading(t *testing.T) {
	if _, err := parse("x.md", []byte("#\n##\n")); err != nil {
		t.Fatal(err)
	}
}
