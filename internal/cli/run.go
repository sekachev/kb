// Package cli provides the KB command line.
package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/sekachev/kb/internal/kb"
	"github.com/spf13/pflag"
)

const version = "0.1.0-alpha.3.1"
const helpText = `kb — навигация по Markdown

  kb                                      карта разделов
  kb tree [папка] [--depth N]             дерево документов
  kb list [папка] [--fields a,b]          таблица карточек
  kb schema [папка]                       типы и заполнение полей
  kb values [папка] поле                  значения и частота
  kb find [папка] --where поле=значение   фильтр по метаданным
  kb context "запрос" [--max-chars N]     релевантные фрагменты
  kb context --batch FILE                 JSON-массив запросов, - для stdin
  kb search "текст" [--in папка]         поиск по карточкам
  kb meta ID... [--fields a,b]            метаданные документов
  kb outline ID                           заголовки и номера строк
  kb get ID [раздел]                      текст с подразделами
  kb get ID... --section "раздел"         одинаковый раздел нескольких карточек
  kb links ID                             входящие и исходящие ссылки
  kb doctor                               проверка базы
  kb fix --from ПУТЬ --to ПУТЬ [--apply]  исправление ссылок после переноса
  kb version                              версия

ID — путь, идентификатор, имя файла без .md, название или псевдоним.
--root ПУТЬ задаёт корень базы. В проекте по умолчанию используется
подпапка knowledge, внутри базы — текущая папка. --json для машинной выдачи.
В list, find, search доступны --limit N и повторяемый --where поле=значение.
context поддерживает --in, --limit (5), --max-chars (2400 на запрос), --depth 0 или 1.
fix показывает план изменений. Для записи добавьте --apply.
`

func Run(args []string, out, errOut io.Writer) int {
	o, err := parseOptions(args)
	if err != nil {
		fmt.Fprintln(errOut, err)
		return 2
	}
	if o.command == "help" {
		fmt.Fprint(out, helpText)
		return 0
	}
	r := result{map[string]string{"version": version}, "kb " + version}
	incomplete := false
	if o.command != "version" {
		if o.root == "" {
			o.root = "."
			if _, err := os.Stat("_about.md"); os.IsNotExist(err) {
				if st, e := os.Lstat("knowledge"); e == nil && st.IsDir() {
					o.root = "knowledge"
				}
			}
		}
		o.root = filepath.Clean(o.root)
		b, e := kb.Load(o.root)
		if e != nil {
			fmt.Fprintln(errOut, e)
			return 1
		}
		if o.command != "doctor" {
			for _, w := range b.Warnings {
				fmt.Fprintln(errOut, "Предупреждение:", w)
				incomplete = true
			}
		}
		switch o.command {
		case "context":
			r, err = contextQuery(b, o)
		case "doctor":
			r, incomplete, err = doctor(b, o.root)
		case "fix":
			r, err = fix(b, o)
		case "map", "tree":
			r, err = overview(b, o)
		case "list", "find", "values", "schema", "search":
			r, err = query(b, o)
		default:
			r, err = read(b, o)
		}
		if err != nil {
			fmt.Fprintln(errOut, err)
			return 1
		}
	}
	if o.json {
		enc := json.NewEncoder(out)
		enc.SetEscapeHTML(false)
		err = enc.Encode(r.data)
	} else if r.text != "" {
		if !strings.HasSuffix(r.text, "\n") {
			r.text += "\n"
		}
		_, err = io.WriteString(out, r.text)
	}
	if err != nil {
		fmt.Fprintln(errOut, err)
		return 1
	}
	if incomplete {
		return 3
	}
	return 0
}

func parseOptions(argv []string) (options, error) {
	o := options{command: "map"}
	f := pflag.NewFlagSet("kb", pflag.ContinueOnError)
	f.SetOutput(io.Discard)
	f.StringVar(&o.root, "root", "", "")
	f.StringVar(&o.from, "from", "", "")
	f.StringVar(&o.to, "to", "", "")
	f.BoolVar(&o.apply, "apply", false, "")
	f.BoolVar(&o.json, "json", false, "")
	f.StringSliceVar(&o.fields, "fields", nil, "")
	f.StringArrayVar(&o.where, "where", nil, "")
	f.StringVar(&o.section, "section", "", "")
	f.StringVar(&o.in, "in", "", "")
	f.IntVar(&o.depth, "depth", 0, "")
	f.IntVar(&o.limit, "limit", 0, "")
	f.IntVar(&o.maxChars, "max-chars", 0, "")
	f.StringVar(&o.batch, "batch", "", "")
	help := f.BoolP("help", "h", false, "")
	showVersion := f.BoolP("version", "v", false, "")
	if err := f.Parse(argv); err != nil {
		return o, err
	}
	if *help {
		o.command = "help"
		return o, nil
	}
	if *showVersion {
		o.command = "version"
	} else if f.NArg() > 0 {
		o.command = f.Arg(0)
		o.args = f.Args()[1:]
	}
	type usage struct {
		min, max int
		flags    string
	}
	spec, ok := map[string]usage{
		"context": {0, 1, "in limit max-chars depth batch"}, "map": {}, "version": {}, "help": {}, "doctor": {}, "fix": {0, 0, "from to apply"},
		"tree": {0, 1, "depth"}, "list": {0, 1, "fields where limit"}, "find": {0, 1, "fields where limit"},
		"values": {1, 2, ""}, "schema": {0, 1, ""}, "search": {1, 1, "in where limit"},
		"meta": {1, -1, "fields"}, "outline": {1, 1, ""}, "get": {1, -1, "section"}, "links": {1, 1, ""},
	}[o.command]
	if !ok {
		return o, fmt.Errorf("неизвестная команда %q, см. kb --help", o.command)
	}
	if len(o.args) < spec.min || spec.max >= 0 && len(o.args) > spec.max || (o.command == "get" && o.section == "" && len(o.args) > 2) {
		return o, fmt.Errorf("проверьте аргументы kb %s, см. kb --help", o.command)
	}
	var bad string
	f.Visit(func(flag *pflag.Flag) {
		if !strings.Contains(" root json help version "+spec.flags+" ", " "+flag.Name+" ") {
			bad = flag.Name
		}
	})
	if bad != "" {
		return o, fmt.Errorf("kb %s не поддерживает --%s", o.command, bad)
	}
	if o.command == "fix" && (strings.TrimSpace(o.from) == "" || strings.TrimSpace(o.to) == "") {
		return o, fmt.Errorf("ожидаются --from ПУТЬ и --to ПУТЬ")
	}
	if o.command == "context" && ((o.batch == "" && len(o.args) != 1) || (o.batch != "" && len(o.args) != 0) || o.depth > 1 || o.maxChars < 0) {
		return o, fmt.Errorf("ожидается запрос или --batch FILE, глубина 0 или 1")
	}
	if o.depth < 0 || o.limit < 0 {
		return o, fmt.Errorf("глубина и лимит должны быть неотрицательными")
	}
	for _, w := range o.where {
		k, _, ok := strings.Cut(w, "=")
		if !ok || k == "" {
			return o, fmt.Errorf("ожидается --where поле=значение")
		}
	}
	if o.command == "search" && strings.TrimSpace(o.args[0]) == "" {
		return o, fmt.Errorf("пустой запрос")
	}
	return o, nil
}
