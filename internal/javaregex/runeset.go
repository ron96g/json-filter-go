// SPDX-FileCopyrightText: 2026 Deutsche Telekom AG
//
// SPDX-License-Identifier: Apache-2.0

package javaregex

import (
	"sort"
	"sync"
	"unicode"
)

// runeSet is a set of code points as sorted, non-overlapping, non-adjacent inclusive ranges.
type runeSet []rng

type rng struct{ lo, hi rune }

const maxRune = unicode.MaxRune

func single(r rune) runeSet            { return runeSet{{r, r}} }
func span(lo, hi rune) runeSet         { return runeSet{{lo, hi}} }
func setOf(ranges ...rune) runeSet     { return normalize(pairs(ranges)) }
func everything() runeSet              { return runeSet{{0, maxRune}} }
func (s runeSet) contains(r rune) bool { return indexOf(s, r) >= 0 }

func pairs(ranges []rune) []rng {
	out := make([]rng, 0, len(ranges)/2)
	for i := 0; i+1 < len(ranges); i += 2 {
		out = append(out, rng{ranges[i], ranges[i+1]})
	}
	return out
}

func indexOf(s runeSet, r rune) int {
	i := sort.Search(len(s), func(i int) bool { return s[i].hi >= r })
	if i < len(s) && s[i].lo <= r {
		return i
	}
	return -1
}

func normalize(in []rng) runeSet {
	if len(in) == 0 {
		return nil
	}
	s := append([]rng(nil), in...)
	sort.Slice(s, func(i, j int) bool { return s[i].lo < s[j].lo })
	out := runeSet{s[0]}
	for _, r := range s[1:] {
		last := &out[len(out)-1]
		if r.lo <= last.hi+1 {
			if r.hi > last.hi {
				last.hi = r.hi
			}
			continue
		}
		out = append(out, r)
	}
	return out
}

func union(a, b runeSet) runeSet {
	return normalize(append(append([]rng(nil), a...), b...))
}

func negate(s runeSet) runeSet {
	var out runeSet
	next := rune(0)
	for _, r := range s {
		if r.lo > next {
			out = append(out, rng{next, r.lo - 1})
		}
		next = r.hi + 1
	}
	if next <= maxRune {
		out = append(out, rng{next, maxRune})
	}
	return out
}

func intersect(a, b runeSet) runeSet {
	return negate(union(negate(a), negate(b)))
}

func fromTables(tables ...*unicode.RangeTable) runeSet {
	var out []rng
	for _, t := range tables {
		for _, r := range t.R16 {
			for c := rune(r.Lo); c <= rune(r.Hi); c += rune(r.Stride) {
				if r.Stride == 1 {
					out = append(out, rng{rune(r.Lo), rune(r.Hi)})
					break
				}
				out = append(out, rng{c, c})
			}
		}
		for _, r := range t.R32 {
			for c := rune(r.Lo); c <= rune(r.Hi); c += rune(r.Stride) {
				if r.Stride == 1 {
					out = append(out, rng{rune(r.Lo), rune(r.Hi)})
					break
				}
				out = append(out, rng{c, c})
			}
		}
	}
	return normalize(out)
}

// caseClosure applies Java's CASE_INSENSITIVE matching rule for character ranges and classes: with ASCII case folding
// an ASCII letter also matches its other case; with UNICODE_CASE x matches if x, toUpperCase(x) or toLowerCase(x) is a
// member (java.util.regex.Pattern.CIRange).
func caseClosure(s runeSet, unicodeCase bool) runeSet {
	var extra []rng
	if !unicodeCase {
		for _, r := range s {
			for _, base := range [][2]rune{{'a', 'z'}, {'A', 'Z'}} {
				lo, hi := max(r.lo, base[0]), min(r.hi, base[1])
				if lo <= hi {
					extra = append(extra, rng{lo ^ 0x20, hi ^ 0x20})
				}
			}
		}
		return union(s, extra)
	}
	for _, x := range casedRunes() {
		if s.contains(unicode.ToUpper(x)) || s.contains(unicode.ToLower(x)) {
			extra = append(extra, rng{x, x})
		}
	}
	return union(s, extra)
}

// caseSingle applies Java's CASE_INSENSITIVE rule for a single character: ASCII letters match their other case; with
// UNICODE_CASE x matches c if toLowerCase(toUpperCase(x)) == toLowerCase(toUpperCase(c)) (Pattern.SingleU).
func caseSingle(c rune, unicodeCase bool) runeSet {
	if !unicodeCase {
		return caseClosure(single(c), false)
	}
	fold := func(r rune) rune { return unicode.ToLower(unicode.ToUpper(r)) }
	target := fold(c)
	out := []rng{{c, c}}
	for _, x := range casedRunes() {
		if fold(x) == target {
			out = append(out, rng{x, x})
		}
	}
	return normalize(out)
}

var (
	casedOnce sync.Once
	cased     []rune
)

// casedRunes returns all code points that have an upper or lower case mapping.
func casedRunes() []rune {
	casedOnce.Do(func() {
		for r := rune(0); r <= maxRune; r++ {
			if unicode.ToUpper(r) != r || unicode.ToLower(r) != r {
				cased = append(cased, r)
			}
		}
	})
	return cased
}
