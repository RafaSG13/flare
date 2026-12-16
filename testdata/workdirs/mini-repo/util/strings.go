// Package util has small string helpers.
package util

import "strings"

// Shout upper-cases s and adds an exclamation mark.
func Shout(s string) string {
	return strings.ToUpper(s) + "!"
}

// Last returns the last byte of s as a string.
func Last(s string) string {
	return string(s[len(s)-1])
}

// Reverse returns s reversed, rune by rune.
func Reverse(s string) string {
	r := []rune(s)
	for i, j := 0, len(r)-1; i < j; i, j = i+1, j-1 {
		r[i], r[j] = r[j], r[i]
	}
	return string(r)
}

func trim(s string) string {
	return strings.TrimSpace(s)
}
