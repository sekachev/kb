package cli

import (
	"cmp"
	"fmt"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/sekachev/kb/internal/kb"
	"github.com/yuin/goldmark/util"
)

type diagnostic struct {
	Severity string `json:"severity"`
	Code     string `json:"code"`
	Path     string `json:"path,omitempty"`
	Target   string `json:"target,omitempty"`
	Message  string `json:"message"`
}

func doctor(b *kb.Base, rootPath string) (result, bool, error) {
	root, err := os.OpenRoot(rootPath)
	if err != nil {
		return result{}, false, err
	}
	defer root.Close()

	diagnostics := []diagnostic{}
	for _, warning := range b.Warnings {
		code := "invalid_yaml"
		if strings.HasPrefix(warning, "повтор ID ") {
			code = "duplicate_id"
		}
		diagnostics = append(diagnostics, diagnostic{Severity: "error", Code: code, Message: warning})
	}
	documents := make(map[string]*kb.Document, len(b.Docs)+len(b.About))
	folders := map[string]bool{"": true}
	for _, d := range b.Docs {
		documents[d.Path] = d
		for folder := path.Dir(d.Path); folder != "."; folder = path.Dir(folder) {
			folders[folder] = true
		}
		for _, field := range []string{"id", "type", "title", "summary"} {
			if field == "summary" && strings.TrimSpace(d.Summary) != "" {
				continue
			}
			value, _ := d.Meta[field].(string)
			if strings.TrimSpace(value) == "" {
				diagnostics = append(diagnostics, diagnostic{"recommendation", "missing_field", d.Path, field, "Укажите непустое поле " + field})
			}
		}
	}
	for folder, d := range b.About {
		documents[d.Path] = d
		for folder != "" && folder != "." {
			folders[folder] = true
			folder = path.Dir(folder)
		}
	}
	for folder := range folders {
		if b.About[folder] == nil {
			diagnostics = append(diagnostics, diagnostic{"recommendation", "missing_about", path.Join(folder, "_about.md"), "", "Добавьте описание папки"})
		}
	}

	// Compare normalized values across cards, counting each card only once.
	readOwners := map[string]map[string]bool{}
	templates := map[string]map[string]bool{}
	aliasOwners := map[string]map[string]bool{}
	for _, d := range b.Docs {
		for _, value := range kb.Strings(d.Meta["read_when"]) {
			if pattern := readingTemplate(value, d.Title); pattern != "" {
				if templates[pattern] == nil {
					templates[pattern] = map[string]bool{}
				}
				templates[pattern][normalizedQualityValue(d.Title)] = true
			}
		}
		for _, pair := range []struct {
			values []string
			owners map[string]map[string]bool
		}{
			{kb.Strings(d.Meta["read_when"]), readOwners}, {kb.Strings(d.Meta["aliases"]), aliasOwners},
		} {
			for _, value := range pair.values {
				key := normalizedQualityValue(value)
				if key == "" {
					continue
				}
				if pair.owners[key] == nil {
					pair.owners[key] = map[string]bool{}
				}
				pair.owners[key][d.Path] = true
			}
		}
	}
	for _, d := range b.Docs {
		seenRead := map[string]bool{}
		for _, value := range kb.Strings(d.Meta["read_when"]) {
			key := normalizedQualityValue(value)
			if key == "" || seenRead[key] {
				continue
			}
			seenRead[key] = true
			if len(strings.Fields(key)) == 1 {
				diagnostics = append(diagnostics, diagnostic{"recommendation", "broad_read_when", d.Path, value, "Уточните ситуацию чтения"})
			}
			if len(readOwners[key]) > 1 {
				diagnostics = append(diagnostics, diagnostic{"recommendation", "duplicate_read_when", d.Path, value, "Ситуация чтения повторяется в других карточках"})
			} else if len(templates[readingTemplate(value, d.Title)]) >= 3 {
				diagnostics = append(diagnostics, diagnostic{"recommendation", "template_read_when", d.Path, value, "Подсказки различаются только заголовком. Укажите предметный вопрос"})
			}
		}
		seenAlias := map[string]bool{}
		for _, value := range kb.Strings(d.Meta["aliases"]) {
			key := normalizedQualityValue(value)
			if key != "" && !seenAlias[key] && len(aliasOwners[key]) > 1 {
				diagnostics = append(diagnostics, diagnostic{"recommendation", "duplicate_alias", d.Path, value, "Псевдоним используется в других карточках"})
			}
			seenAlias[key] = true
		}
		if emptyCardBody(d.Body) {
			diagnostics = append(diagnostics, diagnostic{"recommendation", "empty_body", d.Path, "", "Добавьте содержание карточки"})
		}
	}
	anchors := make(map[string]map[string]bool)
	for _, d := range documents {
		readWhen := kb.Strings(d.Meta["read_when"])
		if strings.TrimSpace(strings.Join(readWhen, "")) == "" {
			diagnostics = append(diagnostics, diagnostic{"recommendation", "missing_read_when", d.Path, "", "Укажите ситуации для чтения в поле read_when"})
		}

		seen := map[string]bool{}
		for _, link := range d.Links {
			if seen[link] {
				continue
			}
			seen[link] = true
			code, message := checkLink(root, documents, anchors, d.Path, link)
			if code != "" {
				diagnostics = append(diagnostics, diagnostic{"error", code, d.Path, link, message})
			}
		}
	}
	slices.SortFunc(diagnostics, func(a, b diagnostic) int {
		return cmp.Or(cmp.Compare(a.Severity, b.Severity), cmp.Compare(a.Path, b.Path),
			cmp.Compare(a.Code, b.Code), cmp.Compare(a.Target, b.Target), cmp.Compare(a.Message, b.Message))
	})
	var out strings.Builder
	incomplete := false
	for _, d := range diagnostics {
		label := "Рекомендация"
		if d.Severity == "error" {
			label = "Ошибка"
			incomplete = true
		}
		fmt.Fprintf(&out, "%s: ", label)
		if d.Path != "" {
			fmt.Fprintf(&out, "%s: ", d.Path)
		}
		fmt.Fprint(&out, d.Message)
		if d.Target != "" && d.Code != "missing_field" {
			fmt.Fprintf(&out, " (%s)", d.Target)
		}
		fmt.Fprintln(&out)
	}
	if len(diagnostics) == 0 {
		fmt.Fprintln(&out, "Диагностика не выявила замечаний.")
	}
	return result{map[string]any{"diagnostics": diagnostics}, out.String()}, incomplete, nil
}

func checkLink(root *os.Root, documents map[string]*kb.Document, anchors map[string]map[string]bool, source, link string) (string, string) {
	unescaped := util.UnescapePunctuations([]byte(link))
	u, err := url.Parse(string(util.ResolveNumericReferences(util.ResolveEntityNames(unescaped))))
	if err != nil {
		return "broken_link", "Некорректная ссылка"
	}
	if u.IsAbs() || u.Host != "" || path.IsAbs(u.Path) {
		return "", ""
	}
	target := source
	if u.Path != "" {
		target = path.Join(path.Dir(source), u.Path)
	}
	document := documents[target]
	if document == nil {
		if !filepath.IsLocal(filepath.FromSlash(target)) {
			return "broken_link", "Ссылка выходит за пределы базы"
		}
		if _, err := root.Stat(filepath.FromSlash(target)); err != nil {
			return "broken_link", "Цель ссылки недоступна"
		}
		if strings.EqualFold(path.Ext(target), ".md") && u.Fragment != "" {
			return "broken_anchor", "Заголовки целевого Markdown-файла недоступны"
		}
		return "", ""
	}
	if u.Fragment == "" {
		return "", ""
	}
	if anchors[target] == nil {
		anchors[target] = headingAnchors(document)
	}
	if !anchors[target][kb.Fold(u.Fragment)] {
		return "broken_anchor", "Якорь не найден"
	}
	return "", ""
}

func headingAnchors(d *kb.Document) map[string]bool {
	used := map[string]bool{}
	for _, h := range d.Headings {
		title := util.UnescapePunctuations([]byte(h.Title))
		title = util.ResolveNumericReferences(util.ResolveEntityNames(title))
		var slug strings.Builder
		for _, r := range kb.Fold(string(title)) {
			switch {
			case unicode.IsLetter(r), unicode.IsNumber(r), unicode.IsMark(r), r == '-', r == '_':
				slug.WriteRune(r)
			case unicode.IsSpace(r):
				slug.WriteByte('-')
			}
		}
		base := slug.String()
		anchor := base
		for n := 1; used[anchor]; n++ {
			anchor = base + "-" + strconv.Itoa(n)
		}
		used[anchor] = true
	}
	return used
}

// Keep this heuristic conservative: only flag bodies with no prose outside
// headings and Markdown links. It does not assess factual quality.
var qualityLink = regexp.MustCompile(`!?\[[^]]*\]\([^)]*\)|!?\[[^]]+\]\[[^]]*\]`)

// Only replace complete names. A short ID inside another word is not a title.
func readingTemplate(value, title string) string {
	value, title = normalizedQualityValue(value), normalizedQualityValue(title)
	if title == "" {
		return ""
	}
	before, after, ok := strings.Cut(value, title)
	if !ok {
		return ""
	}
	left, _ := utf8.DecodeLastRuneInString(before)
	right, _ := utf8.DecodeRuneInString(after)
	if unicode.IsLetter(left) || unicode.IsDigit(left) || unicode.IsLetter(right) || unicode.IsDigit(right) {
		return ""
	}
	return before + "{title}" + after
}

func normalizedQualityValue(value string) string {
	return kb.Fold(strings.Join(strings.Fields(value), " "))
}

func emptyCardBody(body string) bool {
	for _, line := range strings.Split(body, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "#") {
			continue
		}
		line = qualityLink.ReplaceAllString(line, "")
		for _, r := range line {
			if unicode.IsLetter(r) || unicode.IsNumber(r) {
				return false
			}
		}
	}
	return true
}
