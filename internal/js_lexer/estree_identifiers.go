package js_lexer

import "github.com/octoberswimmer/skyfire/internal/js_ast"

// The code points that acorn 8.18.0 and @babel/parser 7.29.7 accept in
// identifiers (Unicode 17) and the tables of js_ast do not (an earlier
// Unicode version, the same as TypeScript 5.9's). They were found by testing
// every code point with acorn's isIdentifierStart and isIdentifierChar and
// with js_ast.IsIdentifierStart and js_ast.IsIdentifierContinue. The lexer
// accepts them when Unicode17Identifiers is set, for the espree and Babel
// flavors of ESTree mode.

var unicode17IdentifierStart = [][2]rune{
	{0x88F, 0x88F}, {0xC5C, 0xC5C}, {0xCDC, 0xCDC}, {0x1C89, 0x1C8A},
	{0xA7CB, 0xA7CF}, {0xA7D2, 0xA7D2}, {0xA7D4, 0xA7D4}, {0xA7DA, 0xA7DC},
	{0xA7F1, 0xA7F1}, {0x105C0, 0x105F3}, {0x10940, 0x10959}, {0x10D4A, 0x10D65},
	{0x10D6F, 0x10D85}, {0x10EC2, 0x10EC7}, {0x11380, 0x11389}, {0x1138B, 0x1138B},
	{0x1138E, 0x1138E}, {0x11390, 0x113B5}, {0x113B7, 0x113B7}, {0x113D1, 0x113D1},
	{0x113D3, 0x113D3}, {0x11BC0, 0x11BE0}, {0x11DB0, 0x11DDB}, {0x13460, 0x143FA},
	{0x16100, 0x1611D}, {0x16D40, 0x16D6C}, {0x16EA0, 0x16EB8}, {0x16EBB, 0x16ED3},
	{0x16FF2, 0x16FF6}, {0x187F8, 0x187FF}, {0x18CFF, 0x18CFF}, {0x18D09, 0x18D1E},
	{0x18D80, 0x18DF2}, {0x1E5D0, 0x1E5ED}, {0x1E5F0, 0x1E5F0}, {0x1E6C0, 0x1E6DE},
	{0x1E6E0, 0x1E6E2}, {0x1E6E4, 0x1E6E5}, {0x1E6E7, 0x1E6ED}, {0x1E6F0, 0x1E6F4},
	{0x1E6FE, 0x1E6FF}, {0x2B73A, 0x2B73F}, {0x2CEA2, 0x2CEAD}, {0x323B0, 0x33479},
}

var unicode17IdentifierContinue = [][2]rune{
	{0x88F, 0x88F}, {0x897, 0x897}, {0xC5C, 0xC5C}, {0xCDC, 0xCDC},
	{0x1ACF, 0x1ADD}, {0x1AE0, 0x1AEB}, {0x1C89, 0x1C8A}, {0xA7CB, 0xA7CF},
	{0xA7D2, 0xA7D2}, {0xA7D4, 0xA7D4}, {0xA7DA, 0xA7DC}, {0xA7F1, 0xA7F1},
	{0x105C0, 0x105F3}, {0x10940, 0x10959}, {0x10D40, 0x10D65}, {0x10D69, 0x10D6D},
	{0x10D6F, 0x10D85}, {0x10EC2, 0x10EC7}, {0x10EFA, 0x10EFC}, {0x11380, 0x11389},
	{0x1138B, 0x1138B}, {0x1138E, 0x1138E}, {0x11390, 0x113B5}, {0x113B7, 0x113C0},
	{0x113C2, 0x113C2}, {0x113C5, 0x113C5}, {0x113C7, 0x113CA}, {0x113CC, 0x113D3},
	{0x113E1, 0x113E2}, {0x116D0, 0x116E3}, {0x11B60, 0x11B67}, {0x11BC0, 0x11BE0},
	{0x11BF0, 0x11BF9}, {0x11DB0, 0x11DDB}, {0x11DE0, 0x11DE9}, {0x11F5A, 0x11F5A},
	{0x13460, 0x143FA}, {0x16100, 0x16139}, {0x16D40, 0x16D6C}, {0x16D70, 0x16D79},
	{0x16EA0, 0x16EB8}, {0x16EBB, 0x16ED3}, {0x16FF2, 0x16FF6}, {0x187F8, 0x187FF},
	{0x18CFF, 0x18CFF}, {0x18D09, 0x18D1E}, {0x18D80, 0x18DF2}, {0x1CCF0, 0x1CCF9},
	{0x1E5D0, 0x1E5FA}, {0x1E6C0, 0x1E6DE}, {0x1E6E0, 0x1E6F5}, {0x1E6FE, 0x1E6FF},
	{0x2B73A, 0x2B73F}, {0x2CEA2, 0x2CEAD}, {0x323B0, 0x33479},
}

func inRuneRanges(c rune, ranges [][2]rune) bool {
	lo, hi := 0, len(ranges)
	for lo < hi {
		mid := (lo + hi) / 2
		switch {
		case c < ranges[mid][0]:
			hi = mid
		case c > ranges[mid][1]:
			lo = mid + 1
		default:
			return true
		}
	}
	return false
}

// IsUnicode17IdentifierStart reports whether c can start an identifier in
// Unicode 17, as acorn 8.18.0 and @babel/parser 7.29.7 check it.
func IsUnicode17IdentifierStart(c rune) bool {
	return js_ast.IsIdentifierStart(c) || (c >= 0x80 && inRuneRanges(c, unicode17IdentifierStart))
}

// IsUnicode17IdentifierContinue reports whether c can continue an
// identifier in Unicode 17.
func IsUnicode17IdentifierContinue(c rune) bool {
	return js_ast.IsIdentifierContinue(c) || (c >= 0x80 && inRuneRanges(c, unicode17IdentifierContinue))
}

func (lexer *Lexer) isIdentifierStart(c rune) bool {
	if lexer.Unicode17Identifiers {
		return IsUnicode17IdentifierStart(c)
	}
	return js_ast.IsIdentifierStart(c)
}

func (lexer *Lexer) isIdentifierContinue(c rune) bool {
	if lexer.Unicode17Identifiers {
		return IsUnicode17IdentifierContinue(c)
	}
	return js_ast.IsIdentifierContinue(c)
}

// isIdentifier reports whether text, with its escapes decoded, is an
// identifier.
func (lexer *Lexer) isIdentifier(text string) bool {
	if js_ast.IsIdentifier(text) {
		return true
	}
	if !lexer.Unicode17Identifiers || len(text) == 0 {
		return false
	}
	for i, c := range text {
		if i == 0 {
			if !IsUnicode17IdentifierStart(c) {
				return false
			}
		} else if !IsUnicode17IdentifierContinue(c) {
			return false
		}
	}
	return true
}
