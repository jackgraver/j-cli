// Package suggest finds the name a mistyped one was probably meant to be.
package suggest

import (
	"strings"
	"unicode/utf8"
)

// maxEdits is how far from a name a typo may be and still suggest it.
const maxEdits = 2

// Closest is the candidate nearest to typed. Each candidate is a name
// followed by its aliases, and the result is always a name: the only one
// typed is a prefix of ("hist"), else the one whose name or alias is nearest
// within maxEdits, a swap of neighbours counting as one ("rnu"). "" if
// nothing is close.
func Closest(typed string, candidates [][]string) string {
	if typed == "" {
		return ""
	}
	var prefixed []string
	for _, names := range candidates {
		if strings.HasPrefix(names[0], typed) {
			prefixed = append(prefixed, names[0])
		}
	}
	if len(prefixed) == 1 {
		return prefixed[0]
	}
	best, bestDist := "", maxEdits+1
	typedLen := utf8.RuneCountInString(typed)
	for _, names := range candidates {
		for _, n := range names {
			// The distance is at least the difference in length, and
			// computing it for a huge argument is slow.
			if diff := typedLen - utf8.RuneCountInString(n); diff > maxEdits || diff < -maxEdits {
				continue
			}
			// Below len(typed): two edits turn any two-letter word
			// into any other.
			if d := editDistance(typed, n); d < bestDist && d < len(typed) {
				best, bestDist = names[0], d
			}
		}
	}
	return best
}

// editDistance is the optimal string alignment distance between a and b:
// insertions, deletions, substitutions and swaps of adjacent characters,
// which is how command names usually get mistyped ("rnu").
func editDistance(a, b string) int {
	ra, rb := []rune(a), []rune(b)
	d := make([][]int, len(ra)+1)
	for i := range d {
		d[i] = make([]int, len(rb)+1)
		d[i][0] = i
	}
	for j := range d[0] {
		d[0][j] = j
	}
	for i := 1; i <= len(ra); i++ {
		for j := 1; j <= len(rb); j++ {
			cost := 1
			if ra[i-1] == rb[j-1] {
				cost = 0
			}
			d[i][j] = min(d[i-1][j]+1, d[i][j-1]+1, d[i-1][j-1]+cost)
			if i > 1 && j > 1 && ra[i-1] == rb[j-2] && ra[i-2] == rb[j-1] {
				d[i][j] = min(d[i][j], d[i-2][j-2]+1)
			}
		}
	}
	return d[len(ra)][len(rb)]
}
