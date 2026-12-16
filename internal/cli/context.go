package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/url"
	"os"
	"path"
	"regexp"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/sekachev/kb/internal/kb"
)

type contextHit struct {
	Path    string `json:"path"`
	Title   string `json:"title"`
	Section string `json:"section"`
	Line    int    `json:"line"`
	EndLine int    `json:"end_line"`
	Text    string `json:"text"`
}
type contextGroup struct {
	Query   string       `json:"query"`
	Results []contextHit `json:"results"`
}
type contextChunk struct {
	hit         contextHit
	terms, meta map[string]int
	id          string
	length      int
	navigation  bool
}

var (
	listItem    = regexp.MustCompile(`^([-*+] |[0-9]+[.)] )`)
	contextWord = regexp.MustCompile(`\S+`)
	contextStop = func() map[string]bool {
		out := map[string]bool{}
		for _, w := range strings.Fields("и в на с по из о для как что the a of and или к у это был была было были об ли за от какие какой какая каким какими какую какого кто почему где нужно при можно чем какое когда есть сколько про будет то например до") {
			out[w] = true
		}
		return out
	}()
)

func contextTerms(s string) map[string]int {
	s = strings.ReplaceAll(kb.Fold(s), "ё", "е")
	words := strings.FieldsFunc(s, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsNumber(r) })
	result := map[string]int{}
	addDateTerms(s, result)
	for _, w := range words {
		if contextStop[w] {
			continue
		}
		r := []rune(w)
		if len(r) >= 5 {
			for _, suffix := range []string{"иями", "ями", "ами", "ого", "ему", "ыми", "ими", "ать", "ить", "ых", "ым", "ей", "ии", "ие", "ия", "ов", "ев", "ах", "ях", "ам", "ям", "ом", "ем", "ой", "ый", "ий", "ая", "ое", "ые", "ую", "ию", "а", "ы", "и", "е", "у", "я", "ю", "й"} {
				if strings.HasSuffix(w, suffix) && len([]rune(w))-len([]rune(suffix)) >= 4 {
					w = strings.TrimSuffix(w, suffix)
					break
				}
			}
		}
		if len([]rune(w)) >= 5 {
			w = strings.TrimSuffix(w, "ь")
		}
		result[w]++
	}
	return result
}

func contextQuery(b *kb.Base, o options) (result, error) {
	queries := o.args
	if o.batch != "" {
		var data []byte
		var err error
		if o.batch == "-" {
			data, err = io.ReadAll(os.Stdin)
		} else {
			data, err = os.ReadFile(o.batch)
		}
		if err != nil {
			return result{}, err
		}
		if err = json.Unmarshal(data, &queries); err != nil || len(queries) == 0 {
			return result{}, fmt.Errorf("batch должен содержать JSON-массив строк")
		}
	}
	for _, q := range queries {
		if strings.TrimSpace(q) == "" {
			return result{}, fmt.Errorf("пустой запрос")
		}
	}
	docs, err := b.Scope(kb.Folder(o.in))
	if err != nil {
		return result{}, err
	}
	idx := indexContext(docs)
	if o.limit == 0 {
		o.limit = 5
	}
	if o.maxChars == 0 {
		o.maxChars = 2400
	}
	groups := make([]contextGroup, 0, len(queries))
	var output strings.Builder
	for qi, q := range queries {
		qt := contextTerms(q)

		keys := make([]string, 0, len(qt))
		for k := range qt {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		matches := idx.rank(docs, keys, kb.Fold(strings.TrimSpace(q)), o)
		group, rendered := renderContext(matches, qi+1, q, keys, o)
		groups = append(groups, group)
		output.WriteString(rendered)
	}
	return result{groups, output.String()}, nil
}

type contextIndex struct {
	chunks    []contextChunk
	weights   map[string]float64
	avgLength float64
}

// The index lives for one invocation and is reused across the entire batch.
func indexContext(docs []*kb.Document) contextIndex {
	chunks := []contextChunk{}
	for _, d := range docs {
		meta := contextTerms(d.Title + " " + d.ID + " " + d.Path + " " + strings.Join(searchable(d.Meta), " "))
		first := len(chunks)
		headings := map[int]string{}
		for _, h := range d.Headings {
			headings[h.Line] = h.Title
		}
		lines := strings.Split(d.Body, "\n")
		section := ""
		start := -1
		flush := func(end int) {
			if start < 0 {
				return
			}
			text := strings.TrimSpace(strings.Join(lines[start:end], "\n"))
			if text != "" {
				for _, part := range contextParts(text) {
					chunks = append(chunks, contextChunk{contextHit{d.Path, d.Title, section, d.BodyLine + start + part.lineOffset, 0, part.text}, contextTerms(part.text + " " + section), meta, kb.Fold(d.ID), 0, false})
				}
			}
			start = -1
		}
		for i, line := range lines {
			t := strings.TrimSpace(line)
			if heading, ok := headings[d.BodyLine+i]; ok {
				flush(i)
				section = heading
				continue
			}
			if t == "" {
				flush(i)
			} else if listItem.MatchString(t) {
				flush(i)
				start = i
			} else if start < 0 {
				start = i
			}
		}
		flush(len(lines))
		if len(chunks) == first {
			text := d.Summary
			if text == "" {
				text = d.Title
			}
			chunks = append(chunks, contextChunk{contextHit{d.Path, d.Title, "", 0, 0, text}, contextTerms(text), meta, kb.Fold(d.ID), 0, false})
		}
	}
	df := map[string]int{}
	for _, c := range chunks {
		for w := range c.terms {
			df[w]++
		}
		for w := range c.meta {
			if c.terms[w] == 0 {
				df[w]++
			}
		}
	}
	weights := map[string]float64{}
	for term, count := range df {
		weights[term] = math.Log(1 + (float64(len(chunks)-count)+0.5)/(float64(count)+0.5))
	}
	totalLength := 0
	for i, c := range chunks {
		chunks[i].navigation = qualityLink.MatchString(c.hit.Text) && emptyCardBody(c.hit.Text)
		for _, n := range c.terms {
			chunks[i].length += n
			totalLength += n
		}
	}
	avgLength := 1.0
	if len(chunks) > 0 && totalLength > 0 {
		avgLength = float64(totalLength) / float64(len(chunks))
	}
	return contextIndex{chunks, weights, avgLength}
}

type scoredChunk struct {
	c     contextChunk
	score float64
	body  bool
}

// Rank BM25 body matches alongside metadata matches, with a penalty for link lists.
func (idx contextIndex) rank(docs []*kb.Document, keys []string, queryFold string, o options) []scoredChunk {
	matches := []scoredChunk{}
	for _, c := range idx.chunks {
		score := 0.0
		body := false
		length := c.length
		matchedBody := 0
		for _, w := range keys {
			idf := idx.weights[w]
			tf := float64(c.terms[w])
			if tf > 0 {
				score += idf * tf * 2.2 / (tf + 1.2*(0.25+0.75*float64(length)/idx.avgLength))
				body = true
				matchedBody++
			}
			if strings.HasPrefix(w, "@") && tf > 0 {
				score += idf * 2
			}
			if c.meta[w] > 0 {
				score += idf * 1.2
			}
		}
		if matchedBody > 1 {
			score += float64(matchedBody-1) * 2.5
		}
		if c.id != "" && queryFold == c.id {
			score += 20
		}
		if score > 0 && len(strings.Fields(c.hit.Title)) > 1 && strings.Contains(queryFold, kb.Fold(c.hit.Title)) {
			score += 12
		}
		if c.navigation {
			score *= 0.15
		}
		if score > 0 && (body || len(c.terms) > 0) {
			matches = append(matches, scoredChunk{c, score, body})
		}
	}
	sort.SliceStable(matches, func(i, j int) bool { return matches[i].score > matches[j].score })
	if o.depth == 1 {
		matched := map[string]bool{}
		for i, m := range matches {
			if i >= o.limit {
				break
			}
			matched[m.c.hit.Path] = true
		}
		related := map[string]bool{}
		for _, d := range docs {
			if !matched[d.Path] {
				continue
			}
			for _, link := range d.Links {
				target, _, _ := strings.Cut(link, "#")
				target, _, _ = strings.Cut(target, "?")
				if decoded, err := url.PathUnescape(target); err == nil {
					target = decoded
				}
				if target != "" && !strings.Contains(target, ":") && !strings.HasPrefix(target, "/") {
					related[path.Clean(path.Join(path.Dir(d.Path), target))] = true
				}
			}
		}
		for _, c := range idx.chunks {
			if related[c.hit.Path] && !matched[c.hit.Path] {
				matches = append(matches, scoredChunk{c, 0, true})
			}
		}
	}

	return matches
}

func renderContext(matches []scoredChunk, number int, q string, keys []string, o options) (contextGroup, string) {
	g := contextGroup{q, []contextHit{}}
	var block strings.Builder
	fmt.Fprintf(&block, "%d. %s\n", number, q)
	used := 0
	seen := map[string]bool{}
	metaSeen := map[string]bool{}
	for _, m := range matches {
		if !m.body && metaSeen[m.c.hit.Path] {
			continue
		}
		if !m.body {
			metaSeen[m.c.hit.Path] = true
		}
		h := m.c.hit
		key := h.Path + "\x00" + h.Text
		if seen[key] {
			continue
		}
		seen[key] = true
		if o.limit > 0 && len(g.Results) >= o.limit {
			break
		}
		header := func(line int) string {
			prefix := fmt.Sprintf("\n%s:%d", h.Path, line)
			if h.Section != "" {
				prefix += " " + h.Section
			}
			return prefix + "\n"
		}
		prefix := header(h.Line)
		available := o.maxChars - used
		if !o.json {
			available = o.maxChars - utf8.RuneCountInString(block.String()) - utf8.RuneCountInString(prefix) - 1
		}
		if available <= 0 {
			continue
		}
		// A window can start on a later line, with a wider line number.
		snippet, offset := contextWindow(h.Text, keys, available)
		if !o.json {
			if extra := utf8.RuneCountInString(header(h.Line+offset)) - utf8.RuneCountInString(prefix); extra > 0 {
				snippet, offset = contextWindow(h.Text, keys, available-extra)
			}
		}
		if snippet == "" {
			continue
		}
		h.Text = snippet
		h.Line += offset
		h.EndLine = h.Line + strings.Count(h.Text, "\n")
		fragment := header(h.Line) + h.Text + "\n"
		if !o.json && utf8.RuneCountInString(fragment)+utf8.RuneCountInString(block.String()) > o.maxChars {
			continue
		}
		g.Results = append(g.Results, h)
		used += utf8.RuneCountInString(h.Text)
		block.WriteString(fragment)
	}
	if utf8.RuneCountInString(block.String()) > o.maxChars {
		return g, ""
	}
	return g, block.String()
}

// contextWindow retains whole whitespace-delimited tokens, including source IDs.
func contextWindow(text string, query []string, limit int) (string, int) {
	if utf8.RuneCountInString(text) <= limit {
		return text, 0
	}
	words := contextWord.FindAllStringIndex(text, -1)
	if len(words) == 0 {
		return "", 0
	}
	best := 0
Find:
	for i, span := range words {
		terms := contextTerms(text[span[0]:span[1]])
		for _, q := range query {
			if terms[q] > 0 {
				best = i
				break Find
			}
		}
	}
	start, end := words[best][0], words[best][1]
	used := utf8.RuneCountInString(text[start:end])
	if used > limit {
		return "", 0
	}
	for i := best - 1; i >= 0; i-- {
		extra := utf8.RuneCountInString(text[words[i][0]:start])
		if used+extra > limit/2 {
			break
		}
		used += extra
		start = words[i][0]
	}
	for _, span := range words[best+1:] {
		extra := utf8.RuneCountInString(text[end:span[1]])
		if used+extra > limit {
			break
		}
		used += extra
		end = span[1]
	}
	return text[start:end], strings.Count(text[:start], "\n")
}

type contextPart struct {
	text       string
	lineOffset int
}

func contextParts(text string) []contextPart {
	if utf8.RuneCountInString(text) <= 950 {
		return []contextPart{{text, 0}}
	}
	// Split on whitespace only, so identifiers are never cut in half.
	locations := contextWord.FindAllStringIndex(text, -1)
	parts := []contextPart{}
	start, offsetLine, prior := 0, 0, 0
	for start < len(locations) {
		end := start + 1
		chars := utf8.RuneCountInString(text[locations[start][0]:locations[start][1]])
		// Prefer sentence boundaries, avoiding detached source IDs.
		boundary := 0
		for end < len(locations) {
			chars += utf8.RuneCountInString(text[locations[end-1][1]:locations[end][1]])
			if chars > 850 {
				break
			}
			if chars > 380 && strings.IndexByte(".!?", text[locations[end-1][1]-1]) >= 0 && text[locations[end][0]] != '(' && text[locations[end][0]] != '[' {
				boundary = end
			}
			end++
		}
		if end < len(locations) && boundary > 0 {
			end = boundary
		}
		offset := locations[start][0]
		offsetLine += strings.Count(text[prior:offset], "\n")
		prior = offset
		parts = append(parts, contextPart{text[offset:locations[end-1][1]], offsetLine})
		start = end
	}
	return parts
}
