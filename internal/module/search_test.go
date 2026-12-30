package module_test

import (
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/O-Marsters-1997/obx/internal/module"
	"github.com/O-Marsters-1997/obx/internal/obsidian"
)

type searchCase struct {
	name, query, text string
	want              [][2]float64
}

func runSearch(t *testing.T, prepare func(string) func(string) *obsidian.SearchResult, tests []searchCase) {
	t.Helper()
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var got [][2]float64
			if result := prepare(tt.query)(tt.text); result != nil {
				got = result.Matches
			}
			if diff := cmp.Diff(tt.want, got); diff != "" {
				t.Errorf("search %q in %q (-want +got):\n%s", tt.query, tt.text, diff)
			}
		})
	}
}

var sharedSearchCases = []searchCase{
	{"accent in text", "cafe", "a café", [][2]float64{{2, 6}}},
	{"accent in query", "café", "Cafe", [][2]float64{{0, 4}}},
	{"decomposed accent", "cafe", "cafe\u0301!", [][2]float64{{0, 5}}},
	{"offsets are UTF-16", "ab", "😀 ab", [][2]float64{{3, 5}}},
	{"empty query", "  ", "abc", [][2]float64{}},
	{"no match", "xyz", "abc", nil},
	{"vowel signs are not accents", "कु", "के", nil},
}

func TestPrepareSimpleSearch(t *testing.T) {
	t.Parallel()
	runSearch(t, module.PrepareSimpleSearch, append([]searchCase{
		{"words in any order", "two one", "One, two", [][2]float64{{0, 3}, {5, 8}}},
		{"every occurrence", "a", "abaa", [][2]float64{{0, 1}, {2, 4}}},
		{"overlapping words", "abc bcd", "abcd", [][2]float64{{0, 4}}},
		{"one word missing", "one three", "one two", nil},
		{"not fuzzy", "abc", "a-b-c", nil},
	}, sharedSearchCases...))
}

func TestPrepareFuzzySearch(t *testing.T) {
	t.Parallel()
	runSearch(t, module.PrepareFuzzySearch, append([]searchCase{
		{"scattered", "abc", "a-b-c", [][2]float64{{0, 1}, {2, 3}, {4, 5}}},
		{"contiguous run preferred", "bar", "b a bar", [][2]float64{{4, 7}}},
		{"spaces ignored", "a b", "xab", [][2]float64{{1, 3}}},
		{"out of order", "cba", "abc", nil},
	}, sharedSearchCases...))
}

func TestSortSearchResults(t *testing.T) {
	t.Parallel()
	search := module.PrepareFuzzySearch("note")
	var results []obsidian.SearchResultContainer
	for _, text := range []string{"n-o-t-e", "my note", "note"} {
		results = append(results, obsidian.SearchResultContainer{Match: *search(text)})
	}
	want := []obsidian.SearchResultContainer{results[2], results[1], results[0]}

	module.SortSearchResults(results)

	if diff := cmp.Diff(want, results); diff != "" {
		t.Errorf("SortSearchResults (-want +got):\n%s", diff)
	}
}
