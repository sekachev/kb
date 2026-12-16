package cli

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// Use the same day/month term for dates in prose, local and ISO notation.
// The year remains a separate searchable token.
var (
	isoDate     = regexp.MustCompile(`\b[0-9]{4}-(0?[1-9]|1[012])-(0?[1-9]|[12][0-9]|3[01])\b`)
	localDate   = regexp.MustCompile(`\b(0?[1-9]|[12][0-9]|3[01])[./](0?[1-9]|1[012])\b`)
	longDate    = regexp.MustCompile(`\b(0?[1-9]|[12][0-9]|3[01])\s+(января|февраля|марта|апреля|мая|июня|июля|августа|сентября|октября|ноября|декабря)(?:[^а-я]|$)`)
	monthNumber = func() map[string]int {
		result := map[string]int{}
		for i, s := range strings.Fields("января февраля марта апреля мая июня июля августа сентября октября ноября декабря") {
			result[s] = i + 1
		}
		return result
	}()
)

func addDateTerms(s string, terms map[string]int) {
	if !strings.ContainsAny(s, "0123456789") {
		return
	}
	add := func(day string, month int) {
		d, _ := strconv.Atoi(day)
		terms[fmt.Sprintf("@%02d-%02d", month, d)]++
	}
	for _, pair := range isoDate.FindAllStringSubmatch(s, -1) {
		m, _ := strconv.Atoi(pair[1])
		add(pair[2], m)
	}
	for _, pair := range localDate.FindAllStringSubmatch(s, -1) {
		m, _ := strconv.Atoi(pair[2])
		add(pair[1], m)
	}
	for _, pair := range longDate.FindAllStringSubmatch(s, -1) {
		add(pair[1], monthNumber[pair[2]])
	}
}
