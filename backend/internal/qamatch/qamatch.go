// Package qamatch finds the Q&A entry that answers a free-text message.
//
// It has no database or network dependency so it can be tested on its own.
// Thai is written without spaces, so matching is done on characters, not words.
//
// Two rounds:
//  1. exact question, then the admin's keywords ("คำที่คนมักพิมพ์");
//  2. character-bigram similarity against the question text.
//
// When two entries are too close to call, the result is Ambiguous and carries up
// to three candidates so the bot can ask "did you mean ...?" instead of guessing.
package qamatch

import (
	"sort"
	"strings"
	"unicode"
)

type Item struct {
	ID       string
	Question string
	Answer   string
	Keywords []string
}

type Kind int

const (
	None      Kind = iota // nothing close enough: log it as unanswered
	Exact                 // same question
	Keyword               // decided by the admin's keywords
	Similar               // decided by text similarity
	Ambiguous             // several candidates, ask the user to pick
)

type Result struct {
	Kind       Kind
	Best       *Item  // set for Exact, Keyword, Similar
	Candidates []Item // set for Ambiguous (at most MaxCandidates)
}

const (
	MaxCandidates = 3

	similarAccept    = 0.60 // best similarity needed to answer directly
	similarMargin    = 0.10 // ...and it must beat the runner-up by this much
	similarCandidate = 0.35 // below this an entry is not even suggested
	minKeywordRunes  = 2
)

// Normalize lowercases, drops spaces and punctuation, and removes polite
// sentence-final particles ("ค่ะ", "ครับ" ...) that carry no meaning for matching.
func Normalize(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		// Thai tone marks and vowels above/below are combining marks: keep them.
		if unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsMark(r) {
			b.WriteRune(r)
		}
	}
	out := b.String()
	for {
		trimmed := out
		for _, p := range particles {
			if strings.HasSuffix(trimmed, p) && len([]rune(trimmed)) > len([]rune(p))+1 {
				trimmed = strings.TrimSuffix(trimmed, p)
				break
			}
		}
		if trimmed == out {
			return out
		}
		out = trimmed
	}
}

var particles = []string{"นะคะ", "นะครับ", "นะค๊ะ", "ค่ะ", "คะ", "ครับ", "คับ", "นะ"}

// Match returns the best answer for msg among items (callers pass only the
// items this person may see: active, and for their team).
func Match(msg string, items []Item) Result {
	q := Normalize(msg)
	if q == "" || len(items) == 0 {
		return Result{Kind: None}
	}

	norm := make([]string, len(items))
	for i, it := range items {
		norm[i] = Normalize(it.Question)
	}

	// Round 1a: exact question.
	for i := range items {
		if norm[i] != "" && norm[i] == q {
			return Result{Kind: Exact, Best: &items[i]}
		}
	}

	// Round 1b: keywords. An entry scores the total length of its keywords found
	// in the message, so a long specific keyword beats a short generic one.
	type scored struct {
		idx   int
		score float64
	}
	var kw []scored
	for i, it := range items {
		total := 0
		for _, k := range it.Keywords {
			nk := Normalize(k)
			if len([]rune(nk)) >= minKeywordRunes && strings.Contains(q, nk) {
				total += len([]rune(nk))
			}
		}
		if total > 0 {
			kw = append(kw, scored{i, float64(total) + dice(q, norm[i])}) // similarity only breaks ties
		}
	}
	if len(kw) > 0 {
		sort.SliceStable(kw, func(a, b int) bool { return kw[a].score > kw[b].score })
		if len(kw) == 1 || kw[0].score-kw[1].score >= 1 {
			return Result{Kind: Keyword, Best: &items[kw[0].idx]}
		}
		// Close scores: offer every entry within one keyword-character of the top.
		var cands []Item
		for _, k := range kw {
			if kw[0].score-k.score < 1 && len(cands) < MaxCandidates {
				cands = append(cands, items[k.idx])
			}
		}
		return Result{Kind: Ambiguous, Candidates: cands}
	}

	// Round 2: similarity to the question text.
	sim := make([]scored, 0, len(items))
	for i := range items {
		s := dice(q, norm[i])
		// A short message fully inside the question (or the reverse) is a strong hint.
		if len([]rune(q)) >= 4 && norm[i] != "" && (strings.Contains(norm[i], q) || strings.Contains(q, norm[i])) {
			if s < 0.75 {
				s = 0.75
			}
		}
		if s >= similarCandidate {
			sim = append(sim, scored{i, s})
		}
	}
	if len(sim) == 0 {
		return Result{Kind: None}
	}
	sort.SliceStable(sim, func(a, b int) bool { return sim[a].score > sim[b].score })
	if sim[0].score >= similarAccept && (len(sim) == 1 || sim[0].score-sim[1].score >= similarMargin) {
		return Result{Kind: Similar, Best: &items[sim[0].idx]}
	}
	n := len(sim)
	if n > MaxCandidates {
		n = MaxCandidates
	}
	out := make([]Item, 0, n)
	for _, s := range sim[:n] {
		out = append(out, items[s.idx])
	}
	return Result{Kind: Ambiguous, Candidates: out}
}

// dice is the Sørensen–Dice coefficient over character bigrams (0..1).
func dice(a, b string) float64 {
	ra, rb := []rune(a), []rune(b)
	if len(ra) < 2 || len(rb) < 2 {
		if a == b && a != "" {
			return 1
		}
		return 0
	}
	count := make(map[[2]rune]int, len(ra))
	for i := 0; i < len(ra)-1; i++ {
		count[[2]rune{ra[i], ra[i+1]}]++
	}
	hits := 0
	for i := 0; i < len(rb)-1; i++ {
		g := [2]rune{rb[i], rb[i+1]}
		if count[g] > 0 {
			count[g]--
			hits++
		}
	}
	return 2 * float64(hits) / float64((len(ra)-1)+(len(rb)-1))
}
