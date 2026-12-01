package search

import "strings"

func DamerauLevenshtein(s1, s2 string) int {
	r1 := []rune(strings.ToLower(s1))
	r2 := []rune(strings.ToLower(s2))
	len1 := len(r1)
	len2 := len(r2)

	if len1 == 0 {
		return len2
	}
	if len2 == 0 {
		return len1
	}

	inf := len1 + len2
	da := make(map[rune]int)

	h := make([][]int, len1+2)
	for i := range h {
		h[i] = make([]int, len2+2)
	}

	h[0][0] = inf
	for i := 0; i <= len1; i++ {
		h[i+1][0] = inf
		h[i+1][1] = i
	}
	for j := 0; j <= len2; j++ {
		h[0][j+1] = inf
		h[1][j+1] = j
	}

	for i := 1; i <= len1; i++ {
		db := 0
		for j := 1; j <= len2; j++ {
			i1 := da[r2[j-1]]
			j1 := db
			cost := 1
			if r1[i-1] == r2[j-1] {
				cost = 0
				db = j
			}

			del := h[i][j+1] + 1
			ins := h[i+1][j] + 1
			sub := h[i][j] + cost
			trans := h[i1][j1] + (i - i1 - 1) + 1 + (j - j1 - 1)

			minVal := del
			if ins < minVal {
				minVal = ins
			}
			if sub < minVal {
				minVal = sub
			}
			if trans < minVal {
				minVal = trans
			}

			h[i+1][j+1] = minVal
		}
		da[r1[i-1]] = i
	}

	return h[len1+1][len2+1]
}
