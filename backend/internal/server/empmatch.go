package server

import (
	"sort"
	"strings"
	"unicode"
)

// Finding people from a free sentence, e.g. "อยากทราบข้อมูลนายสมชายหน่อยค่ะ" or a typo like "สมญิง".
//
// Idea: instead of cutting lead-in words off one by one, ask "is any employee's name inside this sentence?".
//   - Names are compared without spaces, punctuation, tone marks or letter case.
//   - Exact: a name, nickname, English name or employee number appears in the sentence. Only the people
//     whose LONGEST matching text is the longest win, so "สมชาย ใจดี" beats someone who only shares "ใจดี".
//   - Short texts are risky: a nickname of 1-4 characters, or any text of 1-2 characters, counts only when it
//     is the whole message (after lead-in and polite words are removed), so "ก" does not match every sentence.
//   - Near (typo): one letter missing, extra, wrong or swapped. Never used to open a card; the caller asks the
//     person to confirm with buttons first. Employee numbers are never matched loosely (EMP001 vs EMP002).

const maxPick = 5

type empMatch struct {
	People []employee
	Exact  bool // false = near matches only (typo): ask before showing a card
	More   bool // there were more people than maxPick
	Total  int  // how many people matched (People holds at most maxPick)
	Prefix bool // the message was the beginning of a name ("สม"): offer a list to pick from
	Typed  string
}

func isToneMark(r rune) bool { return r >= 0x0E48 && r <= 0x0E4B }

// foldName lower-cases and drops spaces, punctuation and Thai tone marks.
func foldName(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if unicode.IsSpace(r) || unicode.IsPunct(r) || isToneMark(r) {
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

const (
	famNumber = iota
	famFirst
	famLast
	famFull
	famNick
)

type nameKey struct {
	text string // folded
	n    int    // length in characters
	kind int    // 0 number, 1 name, 2 nickname
	fam  int    // which part of the person it is (number, first, last, full name, nickname)
}

func keysOf(e employee) []nameKey {
	var out []nameKey
	seen := map[string]bool{}
	add := func(kind, fam int, parts ...string) {
		t := foldName(strings.Join(parts, " "))
		if t == "" || seen[t] {
			return
		}
		seen[t] = true
		out = append(out, nameKey{t, len([]rune(t)), kind, fam})
	}
	add(0, famNumber, e.EmpNo)
	add(1, famFirst, e.FirstTH)
	add(1, famLast, e.LastTH)
	add(1, famFull, e.FirstTH, e.LastTH)
	add(1, famFirst, e.FirstEN)
	add(1, famLast, e.LastEN)
	add(1, famFull, e.FirstEN, e.LastEN)
	add(2, famNick, e.Nickname)
	return out
}

// withinOneEdit: a and b differ by at most one inserted, missing, wrong or swapped neighbouring letter.
func withinOneEdit(a, b []rune) bool {
	if len(a) < len(b) {
		a, b = b, a
	}
	switch len(a) - len(b) {
	case 0:
		var diff []int
		for i := range a {
			if a[i] != b[i] {
				diff = append(diff, i)
				if len(diff) > 2 {
					return false
				}
			}
		}
		if len(diff) <= 1 {
			return true
		}
		return diff[1] == diff[0]+1 && a[diff[0]] == b[diff[1]] && a[diff[1]] == b[diff[0]]
	case 1:
		i := 0
		for i < len(b) && a[i] == b[i] {
			i++
		}
		for ; i < len(b); i++ {
			if a[i+1] != b[i] {
				return false
			}
		}
		return true
	}
	return false
}

// nearIn reports whether some stretch of the sentence is within one edit of key.
func nearIn(sentence, key []rune) bool {
	n := len(key)
	for i := 0; i < len(sentence); i++ {
		for _, l := range []int{n - 1, n, n + 1} {
			if l > 0 && i+l <= len(sentence) && withinOneEdit(sentence[i:i+l], key) {
				return true
			}
		}
	}
	return false
}

type cand struct {
	idx   int
	total int
	near  bool // some part matched only loosely (typo)
}

// score adds up how much of the person the sentence names: the whole name, or first name + last name
// + nickname, each counted by its length. A part that is only a near match (typo) still counts but marks
// the candidate as "near", which is never shown without asking first.
func score(e employee, sentence string, sr []rune, cleaned []string) (int, bool) {
	exact := map[int]int{}
	near := map[int]int{}
	for _, k := range keysOf(e) {
		short := k.n <= 2 || (k.kind == 2 && k.n <= 4)
		hit := false
		if short {
			for _, c := range cleaned {
				if c == k.text {
					hit = true
				}
			}
		} else {
			hit = strings.Contains(sentence, k.text)
		}
		if hit {
			if k.n > exact[k.fam] {
				exact[k.fam] = k.n
			}
			continue
		}
		if k.kind == 0 || k.n < 4 || (k.kind == 2 && k.n < 5) || k.fam == famFull {
			continue // numbers and short texts are never matched loosely
		}
		if nearIn(sr, []rune(k.text)) && k.n > near[k.fam] {
			near[k.fam] = k.n
		}
	}
	if exact[famNumber] > 0 {
		return exact[famNumber], false
	}
	if exact[famFull] > 0 {
		return exact[famFull], false
	}
	total, isNear := 0, false
	for _, f := range []int{famFirst, famLast, famNick} {
		if exact[f] > 0 {
			total += exact[f]
		} else if near[f] > 0 {
			total += near[f]
			isNear = true
		}
	}
	return total, isNear
}

func firstN(idx []int, emps []employee) ([]employee, bool) {
	sort.Ints(idx) // keep the order of the sheet
	more := len(idx) > maxPick
	if more {
		idx = idx[:maxPick]
	}
	out := make([]employee, 0, len(idx))
	for _, i := range idx {
		out = append(out, emps[i])
	}
	return out, more
}

// prefixMatches lists people with a name, English name or nickname that STARTS with what was typed
// (at least 2 characters), people whose first name starts with it first.
func prefixMatches(emps []employee, cleaned []string) (idx []int, typed string) {
	for _, c := range cleaned {
		if len([]rune(c)) < 2 {
			continue
		}
		var first, other []int
		for i, e := range emps {
			isFirst, isOther := false, false
			for _, k := range keysOf(e) {
				if k.fam == famNumber || k.fam == famFull || !strings.HasPrefix(k.text, c) {
					continue
				}
				if k.fam == famFirst {
					isFirst = true
				} else {
					isOther = true
				}
			}
			if isFirst {
				first = append(first, i)
			} else if isOther {
				other = append(other, i)
			}
		}
		if len(first)+len(other) > 0 {
			return append(first, other...), c
		}
	}
	return nil, ""
}

// fuzzyPrefixMatches handles a typo in a name that is not typed to the end ("สมรำ" for สมรัก): the typed
// text is within one edit of the BEGINNING of a name. At least 3 characters, or almost anything would match.
func fuzzyPrefixMatches(emps []employee, cleaned []string) []int {
	for _, c := range cleaned {
		cr := []rune(c)
		if len(cr) < 3 {
			continue
		}
		var first, other []int
		for i, e := range emps {
			isFirst, isOther := false, false
			for _, k := range keysOf(e) {
				if k.fam == famNumber || k.fam == famFull {
					continue
				}
				kr := []rune(k.text)
				for _, l := range []int{len(cr) - 1, len(cr), len(cr) + 1} {
					if l > 0 && l <= len(kr) && withinOneEdit(kr[:l], cr) {
						if k.fam == famFirst {
							isFirst = true
						} else {
							isOther = true
						}
						break
					}
				}
			}
			if isFirst {
				first = append(first, i)
			} else if isOther {
				other = append(other, i)
			}
		}
		if len(first)+len(other) > 0 {
			return append(first, other...)
		}
	}
	return nil
}

func matchEmployees(emps []employee, text string) empMatch {
	sentence := foldName(text)
	if r := []rune(sentence); len(r) > 120 {
		sentence = string(r[:120])
	}
	if sentence == "" {
		return empMatch{}
	}
	sr := []rune(sentence)
	// the message without lead-in and polite words, for the "whole message" rules
	var cleaned []string
	for _, w := range empSearchWords(text) {
		cleaned = append(cleaned, foldName(w))
	}

	var cands []cand
	top := 0
	for i, e := range emps {
		if t, nr := score(e, sentence, sr, cleaned); t > 0 {
			cands = append(cands, cand{i, t, nr})
			if t > top {
				top = t
			}
		}
	}
	var exactIdx, nearIdx []int
	for _, c := range cands {
		if c.total != top {
			continue
		}
		if c.near {
			nearIdx = append(nearIdx, c.idx)
		} else {
			exactIdx = append(exactIdx, c.idx)
		}
	}
	if len(exactIdx) > 0 {
		people, more := firstN(exactIdx, emps)
		return empMatch{People: people, Exact: true, More: more, Total: len(exactIdx)}
	}
	if idx, typed := prefixMatches(emps, cleaned); len(idx) > 0 {
		total := len(idx)
		if len(idx) > maxPick {
			idx = idx[:maxPick]
		}
		people := make([]employee, 0, len(idx))
		for _, i := range idx { // keep the order: first-name matches first
			people = append(people, emps[i])
		}
		return empMatch{People: people, More: total > maxPick, Total: total, Prefix: true, Typed: typed}
	}
	if len(nearIdx) == 0 {
		nearIdx = fuzzyPrefixMatches(emps, cleaned)
		if len(nearIdx) > maxPick {
			total := len(nearIdx)
			people := make([]employee, 0, maxPick)
			for _, i := range nearIdx[:maxPick] {
				people = append(people, emps[i])
			}
			return empMatch{People: people, More: true, Total: total}
		}
		people := make([]employee, 0, len(nearIdx))
		for _, i := range nearIdx {
			people = append(people, emps[i])
		}
		return empMatch{People: people, Total: len(nearIdx)}
	}
	people, more := firstN(nearIdx, emps)
	return empMatch{People: people, More: more, Total: len(nearIdx)}
}
