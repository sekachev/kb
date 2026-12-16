package cli

type options struct {
	command                string
	args, fields, where    []string
	in, section            string
	depth, limit, maxChars int
	batch                  string
	json                   bool
	root, from, to         string
	apply                  bool
}
type result struct {
	data any
	text string
}
