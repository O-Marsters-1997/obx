package module

import (
	"cmp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf16"

	"github.com/O-Marsters-1997/obx/internal/obsidian"
)

func PrepareSimpleSearch(query string) func(string) *obsidian.SearchResult {
	var words [][]rune
	for _, word := range strings.Fields(query) {
		if runes := fold(word).runes; len(runes) > 0 {
			words = append(words, runes)
		}
	}
	return func(text string) *obsidian.SearchResult {
		t := fold(text)
		var found [][2]int
		for _, word := range words {
			before := len(found)
			for from := 0; ; {
				i := index(t.runes[from:], word)
				if i < 0 {
					break
				}
				found = append(found, [2]int{from + i, from + i + len(word)})
				from += i + len(word)
			}
			if len(found) == before {
				return nil
			}
		}
		result := t.result(found)
		return &result
	}
}

func PrepareFuzzySearch(query string) func(string) *obsidian.SearchResult {
	want := fold(strings.Join(strings.Fields(query), "")).runes
	return func(text string) *obsidian.SearchResult {
		t := fold(text)
		if i := index(t.runes, want); i >= 0 && len(want) > 0 {
			result := t.result([][2]int{{i, i + len(want)}})
			return &result
		}
		var found [][2]int
		next := 0
		for i, r := range t.runes {
			if next < len(want) && r == want[next] {
				found = append(found, [2]int{i, i + 1})
				next++
			}
		}
		if next < len(want) {
			return nil
		}
		result := t.result(found)
		result.Score -= float64(len(result.Matches))
		return &result
	}
}

func SortSearchResults(results []obsidian.SearchResultContainer) {
	slices.SortStableFunc(results, func(a, b obsidian.SearchResultContainer) int {
		return cmp.Compare(b.Match.Score, a.Match.Score)
	})
}

type folded struct {
	runes []rune
	spans [][2]int // UTF-16 offsets, which is what Obsidian counts in
}

func fold(s string) folded {
	var f folded
	offset := 0
	for _, r := range s {
		end := offset + utf16.RuneLen(r)
		if unicode.Is(combiningAccents, r) {
			if len(f.spans) > 0 {
				f.spans[len(f.spans)-1][1] = end
			}
		} else {
			f.runes = append(f.runes, unaccent(unicode.ToLower(r)))
			f.spans = append(f.spans, [2]int{offset, end})
		}
		offset = end
	}
	return f
}

func (f folded) result(found [][2]int) obsidian.SearchResult {
	slices.SortFunc(found, func(a, b [2]int) int { return cmp.Compare(a[0], b[0]) })
	matches := [][2]float64{}
	for _, m := range found {
		from, to := float64(f.spans[m[0]][0]), float64(f.spans[m[1]-1][1])
		if last := len(matches) - 1; last >= 0 && from <= matches[last][1] {
			matches[last][1] = max(matches[last][1], to)
			continue
		}
		matches = append(matches, [2]float64{from, to})
	}
	score := -float64(len(f.runes)) / 1e6
	if len(matches) > 0 {
		score -= matches[0][0] / 1e3
	}
	return obsidian.SearchResult{Score: score, Matches: matches}
}

func index(text, word []rune) int {
	for i := 0; i+len(word) <= len(text); i++ {
		if slices.Equal(text[i:i+len(word)], word) {
			return i
		}
	}
	return -1
}

var combiningAccents = &unicode.RangeTable{R16: []unicode.Range16{{Lo: 0x0300, Hi: 0x036f, Stride: 1}}}

var accented = map[rune]string{
	'a': "àáâãäåāăąǎȁȃạảấầẩẫậắằẳẵặ",
	'b': "ḃḅḇ",
	'c': "çćĉċč",
	'd': "ďḋḍ",
	'e': "èéêëēĕėęěȅȇẹẻẽếềểễệ",
	'f': "ḟ",
	'g': "ĝğġģǧ",
	'h': "ĥḣḥ",
	'i': "ìíîïĩīĭįǐȉȋỉị",
	'j': "ĵ",
	'k': "ķǩḳ",
	'l': "ĺļľḷ",
	'm': "ḿṁṃ",
	'n': "ñńņňǹṅṇṉ",
	'o': "òóôõöōŏőơǒȍȏọỏốồổỗộớờởỡợ",
	'p': "ṕṗ",
	'r': "ŕŗřȑȓṙṛ",
	's': "śŝşšșṡṣ",
	't': "ţťțṫṭ",
	'u': "ùúûüũūŭůűųưǔǖǘǚǜȕȗụủứừửữự",
	'v': "ṽṿ",
	'w': "ŵẁẃẅẇ",
	'x': "ẋẍ",
	'y': "ýÿŷẏỳỵỷỹ",
	'z': "źżžẓ",
}

func unaccent(r rune) rune {
	if r < unicode.MaxASCII {
		return r
	}
	for base, variants := range accented {
		if strings.ContainsRune(variants, r) {
			return base
		}
	}
	return r
}
