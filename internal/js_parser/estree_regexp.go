package js_parser

// This file is a port of the regular expression validator of acorn 8.18.0
// (src/regexp.js and src/unicode-property-data.js), which espree uses to
// reject invalid regular expression literals. It validates as acorn does
// with ecmaVersion 2026, the version ESLint passes, so every version check
// of the original holds and is left out.
//
// acorn is distributed under the MIT License:
//
// Copyright (C) 2012-2022 by various contributors (see AUTHORS)
//
// Permission is hereby granted, free of charge, to any person obtaining a copy
// of this software and associated documentation files (the "Software"), to deal
// in the Software without restriction, including without limitation the rights
// to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
// copies of the Software, and to permit persons to whom the Software is
// furnished to do so, subject to the following conditions:
//
// The above copyright notice and this permission notice shall be included in
// all copies or substantial portions of the Software.
//
// THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
// IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
// FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
// AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
// LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
// OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN
// THE SOFTWARE.

import (
	"strings"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/octoberswimmer/skyfire/internal/js_lexer"
)

// The Unicode property names and values that acorn accepts with
// ecmaVersion 2024 and later (its data for version 14), copied from
// acorn's unicode-property-data.js.
const (
	acornBinaryProperties = "ASCII ASCII_Hex_Digit AHex Alphabetic Alpha Any Assigned Bidi_Control Bidi_C Bidi_Mirrored Bidi_M Case_Ignorable CI Cased Changes_When_Casefolded CWCF Changes_When_Casemapped CWCM Changes_When_Lowercased CWL Changes_When_NFKC_Casefolded CWKCF Changes_When_Titlecased CWT Changes_When_Uppercased CWU Dash Default_Ignorable_Code_Point DI Deprecated Dep Diacritic Dia Emoji Emoji_Component Emoji_Modifier Emoji_Modifier_Base Emoji_Presentation Extender Ext Grapheme_Base Gr_Base Grapheme_Extend Gr_Ext Hex_Digit Hex IDS_Binary_Operator IDSB IDS_Trinary_Operator IDST ID_Continue IDC ID_Start IDS Ideographic Ideo Join_Control Join_C Logical_Order_Exception LOE Lowercase Lower Math Noncharacter_Code_Point NChar Pattern_Syntax Pat_Syn Pattern_White_Space Pat_WS Quotation_Mark QMark Radical Regional_Indicator RI Sentence_Terminal STerm Soft_Dotted SD Terminal_Punctuation Term Unified_Ideograph UIdeo Uppercase Upper Variation_Selector VS White_Space space XID_Continue XIDC XID_Start XIDS" +
		" Extended_Pictographic" +
		" EBase EComp EMod EPres ExtPict"

	acornBinaryPropertiesOfStrings = "Basic_Emoji Emoji_Keycap_Sequence RGI_Emoji_Modifier_Sequence RGI_Emoji_Flag_Sequence RGI_Emoji_Tag_Sequence RGI_Emoji_ZWJ_Sequence RGI_Emoji"

	acornGeneralCategoryValues = "Cased_Letter LC Close_Punctuation Pe Connector_Punctuation Pc Control Cc cntrl Currency_Symbol Sc Dash_Punctuation Pd Decimal_Number Nd digit Enclosing_Mark Me Final_Punctuation Pf Format Cf Initial_Punctuation Pi Letter L Letter_Number Nl Line_Separator Zl Lowercase_Letter Ll Mark M Combining_Mark Math_Symbol Sm Modifier_Letter Lm Modifier_Symbol Sk Nonspacing_Mark Mn Number N Open_Punctuation Ps Other C Other_Letter Lo Other_Number No Other_Punctuation Po Other_Symbol So Paragraph_Separator Zp Private_Use Co Punctuation P punct Separator Z Space_Separator Zs Spacing_Mark Mc Surrogate Cs Symbol S Titlecase_Letter Lt Unassigned Cn Uppercase_Letter Lu"

	acornScriptValues = "Adlam Adlm Ahom Anatolian_Hieroglyphs Hluw Arabic Arab Armenian Armn Avestan Avst Balinese Bali Bamum Bamu Bassa_Vah Bass Batak Batk Bengali Beng Bhaiksuki Bhks Bopomofo Bopo Brahmi Brah Braille Brai Buginese Bugi Buhid Buhd Canadian_Aboriginal Cans Carian Cari Caucasian_Albanian Aghb Chakma Cakm Cham Cham Cherokee Cher Common Zyyy Coptic Copt Qaac Cuneiform Xsux Cypriot Cprt Cyrillic Cyrl Deseret Dsrt Devanagari Deva Duployan Dupl Egyptian_Hieroglyphs Egyp Elbasan Elba Ethiopic Ethi Georgian Geor Glagolitic Glag Gothic Goth Grantha Gran Greek Grek Gujarati Gujr Gurmukhi Guru Han Hani Hangul Hang Hanunoo Hano Hatran Hatr Hebrew Hebr Hiragana Hira Imperial_Aramaic Armi Inherited Zinh Qaai Inscriptional_Pahlavi Phli Inscriptional_Parthian Prti Javanese Java Kaithi Kthi Kannada Knda Katakana Kana Kayah_Li Kali Kharoshthi Khar Khmer Khmr Khojki Khoj Khudawadi Sind Lao Laoo Latin Latn Lepcha Lepc Limbu Limb Linear_A Lina Linear_B Linb Lisu Lisu Lycian Lyci Lydian Lydi Mahajani Mahj Malayalam Mlym Mandaic Mand Manichaean Mani Marchen Marc Masaram_Gondi Gonm Meetei_Mayek Mtei Mende_Kikakui Mend Meroitic_Cursive Merc Meroitic_Hieroglyphs Mero Miao Plrd Modi Mongolian Mong Mro Mroo Multani Mult Myanmar Mymr Nabataean Nbat New_Tai_Lue Talu Newa Newa Nko Nkoo Nushu Nshu Ogham Ogam Ol_Chiki Olck Old_Hungarian Hung Old_Italic Ital Old_North_Arabian Narb Old_Permic Perm Old_Persian Xpeo Old_South_Arabian Sarb Old_Turkic Orkh Oriya Orya Osage Osge Osmanya Osma Pahawh_Hmong Hmng Palmyrene Palm Pau_Cin_Hau Pauc Phags_Pa Phag Phoenician Phnx Psalter_Pahlavi Phlp Rejang Rjng Runic Runr Samaritan Samr Saurashtra Saur Sharada Shrd Shavian Shaw Siddham Sidd SignWriting Sgnw Sinhala Sinh Sora_Sompeng Sora Soyombo Soyo Sundanese Sund Syloti_Nagri Sylo Syriac Syrc Tagalog Tglg Tagbanwa Tagb Tai_Le Tale Tai_Tham Lana Tai_Viet Tavt Takri Takr Tamil Taml Tangut Tang Telugu Telu Thaana Thaa Thai Thai Tibetan Tibt Tifinagh Tfng Tirhuta Tirh Ugaritic Ugar Vai Vaii Warang_Citi Wara Yi Yiii Zanabazar_Square Zanb" +
		" Dogra Dogr Gunjala_Gondi Gong Hanifi_Rohingya Rohg Makasar Maka Medefaidrin Medf Old_Sogdian Sogo Sogdian Sogd" +
		" Elymaic Elym Nandinagari Nand Nyiakeng_Puachue_Hmong Hmnp Wancho Wcho" +
		" Chorasmian Chrs Diak Dives_Akuru Khitan_Small_Script Kits Yezi Yezidi" +
		" Cypro_Minoan Cpmn Old_Uyghur Ougr Tangsa Tnsa Toto Vithkuqi Vith" +
		" Berf Beria_Erfe Gara Garay Gukh Gurung_Khema Hrkt Katakana_Or_Hiragana Kawi Kirat_Rai Krai Nag_Mundari Nagm Ol_Onal Onao Sidetic Sidt Sunu Sunuwar Tai_Yo Tayo Todhri Todr Tolong_Siki Tols Tulu_Tigalari Tutg Unknown Zzzz"
)

func wordSet(words string) map[string]bool {
	set := make(map[string]bool)
	for _, w := range strings.Fields(words) {
		set[w] = true
	}
	return set
}

var (
	acornBinary          = wordSet(acornBinaryProperties + " " + acornGeneralCategoryValues)
	acornBinaryOfStrings = wordSet(acornBinaryPropertiesOfStrings)
	acornNonBinary       = func() map[string]map[string]bool {
		gc := wordSet(acornGeneralCategoryValues)
		sc := wordSet(acornScriptValues)
		return map[string]map[string]bool{
			"General_Category": gc, "gc": gc,
			"Script": sc, "sc": sc,
			"Script_Extensions": sc, "scx": sc,
		}
	}()
)

// regexpBranch tracks disjunction structure to determine whether a
// duplicate capture group name is allowed because it is in a separate
// branch.
type regexpBranch struct {
	parent *regexpBranch
	base   *regexpBranch
}

func newRegexpBranch(parent *regexpBranch, base *regexpBranch) *regexpBranch {
	b := &regexpBranch{parent: parent, base: base}
	if base == nil {
		b.base = b
	}
	return b
}

func (b *regexpBranch) separatedFrom(alt *regexpBranch) bool {
	for self := b; self != nil; self = self.parent {
		for other := alt; other != nil; other = other.parent {
			if self.base == other.base && self != other {
				return true
			}
		}
	}
	return false
}

func (b *regexpBranch) sibling() *regexpBranch {
	return newRegexpBranch(b.parent, b.base)
}

// Results of the character set methods, which forbid negation of sets
// that can match strings
const (
	charSetNone   = 0
	charSetOk     = 1
	charSetString = 2
)

type regexpState struct {
	source                      []uint16
	patternText                 string
	switchU, switchV, switchN   bool
	pos                         int
	lastIntValue                int
	lastStringValue             string
	lastAssertionIsQuantifiable bool
	numCapturingParens          int
	maxBackReference            int
	groupNames                  map[string][]*regexpBranch
	backReferenceNames          []string
	branchID                    *regexpBranch
}

type regexpError struct{ message string }

func (s *regexpState) raise(message string) {
	panic(regexpError{"Invalid regular expression: /" + s.patternText + "/: " + message})
}

// at returns the code point at index i when the u or v flag is set (or
// forceU), combining a surrogate pair, and the code unit otherwise.
func (s *regexpState) at(i int, forceU bool) int {
	l := len(s.source)
	if i >= l {
		return -1
	}
	c := int(s.source[i])
	if !(forceU || s.switchU) || c <= 0xD7FF || c >= 0xE000 || i+1 >= l {
		return c
	}
	next := int(s.source[i+1])
	if next >= 0xDC00 && next <= 0xDFFF {
		return (c << 10) + next - 0x35FDC00
	}
	return c
}

func (s *regexpState) nextIndex(i int, forceU bool) int {
	l := len(s.source)
	if i >= l {
		return l
	}
	c := int(s.source[i])
	if !(forceU || s.switchU) || c <= 0xD7FF || c >= 0xE000 || i+1 >= l {
		return i + 1
	}
	if next := int(s.source[i+1]); next < 0xDC00 || next > 0xDFFF {
		return i + 1
	}
	return i + 2
}

func (s *regexpState) current() int        { return s.at(s.pos, false) }
func (s *regexpState) currentU(f bool) int { return s.at(s.pos, f) }
func (s *regexpState) lookahead() int      { return s.at(s.nextIndex(s.pos, false), false) }
func (s *regexpState) advance()            { s.pos = s.nextIndex(s.pos, false) }
func (s *regexpState) advanceU(f bool)     { s.pos = s.nextIndex(s.pos, f) }

func (s *regexpState) eat(ch int) bool {
	if s.current() == ch {
		s.advance()
		return true
	}
	return false
}

func (s *regexpState) eatChars(chs ...int) bool {
	pos := s.pos
	for _, ch := range chs {
		if cur := s.at(pos, false); cur == -1 || cur != ch {
			return false
		}
		pos = s.nextIndex(pos, false)
	}
	s.pos = pos
	return true
}

func codePointString(code int) string {
	if code < 0 {
		return ""
	}
	return string(rune(code))
}

// acornRegExpFlagsError returns the error that acorn reports for the flags
// of a regular expression literal, or "".
func acornRegExpFlagsError(flags string) string {
	u, v := false, false
	for i := 0; i < len(flags); i++ {
		flag := flags[i]
		if !strings.ContainsRune("gimuysdv", rune(flag)) {
			return "Invalid regular expression flag"
		}
		if strings.IndexByte(flags[i+1:], flag) >= 0 {
			return "Duplicate regular expression flag"
		}
		if flag == 'u' {
			u = true
		}
		if flag == 'v' {
			v = true
		}
	}
	if u && v {
		return "Invalid regular expression flag"
	}
	return ""
}

// acornRegExpError returns the error that acorn reports for a regular
// expression literal with the given pattern and flags, or "".
func acornRegExpError(pattern string, flags string) (message string) {
	if msg := acornRegExpFlagsError(flags); msg != "" {
		return msg
	}
	s := &regexpState{source: utf16.Encode([]rune(pattern)), patternText: pattern}
	if strings.IndexByte(flags, 'v') >= 0 {
		s.switchU, s.switchV, s.switchN = true, true, true
	} else {
		unicode := strings.IndexByte(flags, 'u') >= 0
		s.switchU, s.switchN = unicode, unicode
	}
	defer func() {
		if r := recover(); r != nil {
			e, ok := r.(regexpError)
			if !ok {
				panic(r)
			}
			message = e.message
		}
	}()
	s.parsePattern()
	// The goal symbol for the parse is Pattern[~U, ~N]. If the result of
	// parsing contains a GroupName, reparse with the goal symbol
	// Pattern[~U, +N] and use this result instead.
	if !s.switchN && len(s.groupNames) > 0 {
		s.switchN = true
		s.parsePattern()
	}
	return ""
}

func (s *regexpState) parsePattern() {
	s.pos = 0
	s.lastIntValue = 0
	s.lastStringValue = ""
	s.lastAssertionIsQuantifiable = false
	s.numCapturingParens = 0
	s.maxBackReference = 0
	s.groupNames = make(map[string][]*regexpBranch)
	s.backReferenceNames = s.backReferenceNames[:0]
	s.branchID = nil

	s.disjunction()

	if s.pos != len(s.source) {
		// Make the same messages as V8
		if s.eat(')') {
			s.raise("Unmatched ')'")
		}
		if s.eat(']') || s.eat('}') {
			s.raise("Lone quantifier brackets")
		}
	}
	if s.maxBackReference > s.numCapturingParens {
		s.raise("Invalid escape")
	}
	for _, name := range s.backReferenceNames {
		if len(s.groupNames[name]) == 0 {
			s.raise("Invalid named capture referenced")
		}
	}
}

func (s *regexpState) disjunction() {
	s.branchID = newRegexpBranch(s.branchID, nil)
	s.alternative()
	for s.eat('|') {
		s.branchID = s.branchID.sibling()
		s.alternative()
	}
	s.branchID = s.branchID.parent

	// Make the same message as V8
	if s.eatQuantifier(true) {
		s.raise("Nothing to repeat")
	}
	if s.eat('{') {
		s.raise("Lone quantifier brackets")
	}
}

func (s *regexpState) alternative() {
	for s.pos < len(s.source) && s.eatTerm() {
	}
}

func (s *regexpState) eatTerm() bool {
	if s.eatAssertion() {
		// lastAssertionIsQuantifiable is true if the last eaten assertion
		// is a QuantifiableAssertion
		if s.lastAssertionIsQuantifiable && s.eatQuantifier(false) {
			if s.switchU {
				s.raise("Invalid quantifier")
			}
		}
		return true
	}
	var ok bool
	if s.switchU {
		ok = s.eatAtom()
	} else {
		ok = s.eatExtendedAtom()
	}
	if ok {
		s.eatQuantifier(false)
		return true
	}
	return false
}

func (s *regexpState) eatAssertion() bool {
	start := s.pos
	s.lastAssertionIsQuantifiable = false

	if s.eat('^') || s.eat('$') {
		return true
	}

	if s.eat('\\') {
		if s.eat('B') || s.eat('b') {
			return true
		}
		s.pos = start
	}

	// Lookahead and lookbehind
	if s.eat('(') && s.eat('?') {
		lookbehind := s.eat('<')
		if s.eat('=') || s.eat('!') {
			s.disjunction()
			if !s.eat(')') {
				s.raise("Unterminated group")
			}
			s.lastAssertionIsQuantifiable = !lookbehind
			return true
		}
	}

	s.pos = start
	return false
}

func (s *regexpState) eatQuantifier(noError bool) bool {
	if s.eatQuantifierPrefix(noError) {
		s.eat('?')
		return true
	}
	return false
}

func (s *regexpState) eatQuantifierPrefix(noError bool) bool {
	return s.eat('*') || s.eat('+') || s.eat('?') || s.eatBracedQuantifier(noError)
}

func (s *regexpState) eatBracedQuantifier(noError bool) bool {
	start := s.pos
	if s.eat('{') {
		min, max := 0, -1
		if s.eatDecimalDigits() {
			min = s.lastIntValue
			if s.eat(',') && s.eatDecimalDigits() {
				max = s.lastIntValue
			}
			if s.eat('}') {
				if max != -1 && max < min && !noError {
					s.raise("numbers out of order in {} quantifier")
				}
				return true
			}
		}
		if s.switchU && !noError {
			s.raise("Incomplete quantifier")
		}
		s.pos = start
	}
	return false
}

func (s *regexpState) eatAtom() bool {
	return s.eatPatternCharacters() ||
		s.eat('.') ||
		s.eatReverseSolidusAtomEscape() ||
		s.eatCharacterClass() ||
		s.eatUncapturingGroup() ||
		s.eatCapturingGroup()
}

func (s *regexpState) eatReverseSolidusAtomEscape() bool {
	start := s.pos
	if s.eat('\\') {
		if s.eatAtomEscape() {
			return true
		}
		s.pos = start
	}
	return false
}

func (s *regexpState) eatUncapturingGroup() bool {
	start := s.pos
	if s.eat('(') {
		if s.eat('?') {
			addModifiers := s.eatModifiers()
			hasHyphen := s.eat('-')
			if addModifiers != "" || hasHyphen {
				for i := 0; i < len(addModifiers); i++ {
					if strings.IndexByte(addModifiers[i+1:], addModifiers[i]) >= 0 {
						s.raise("Duplicate regular expression modifiers")
					}
				}
				if hasHyphen {
					removeModifiers := s.eatModifiers()
					if addModifiers == "" && removeModifiers == "" && s.current() == ':' {
						s.raise("Invalid regular expression modifiers")
					}
					for i := 0; i < len(removeModifiers); i++ {
						m := removeModifiers[i]
						if strings.IndexByte(removeModifiers[i+1:], m) >= 0 || strings.IndexByte(addModifiers, m) >= 0 {
							s.raise("Duplicate regular expression modifiers")
						}
					}
				}
			}
			if s.eat(':') {
				s.disjunction()
				if s.eat(')') {
					return true
				}
				s.raise("Unterminated group")
			}
		}
		s.pos = start
	}
	return false
}

func (s *regexpState) eatCapturingGroup() bool {
	if s.eat('(') {
		s.groupSpecifier()
		s.disjunction()
		if s.eat(')') {
			s.numCapturingParens++
			return true
		}
		s.raise("Unterminated group")
	}
	return false
}

func (s *regexpState) eatModifiers() string {
	modifiers := ""
	for {
		ch := s.current()
		if ch != 'i' && ch != 'm' && ch != 's' {
			return modifiers
		}
		modifiers += string(rune(ch))
		s.advance()
	}
}

func (s *regexpState) eatExtendedAtom() bool {
	return s.eat('.') ||
		s.eatReverseSolidusAtomEscape() ||
		s.eatCharacterClass() ||
		s.eatUncapturingGroup() ||
		s.eatCapturingGroup() ||
		s.eatInvalidBracedQuantifier() ||
		s.eatExtendedPatternCharacter()
}

func (s *regexpState) eatInvalidBracedQuantifier() bool {
	if s.eatBracedQuantifier(true) {
		s.raise("Nothing to repeat")
	}
	return false
}

func (s *regexpState) eatSyntaxCharacter() bool {
	ch := s.current()
	if isRegexpSyntaxCharacter(ch) {
		s.lastIntValue = ch
		s.advance()
		return true
	}
	return false
}

func isRegexpSyntaxCharacter(ch int) bool {
	return ch == '$' || ch >= '(' && ch <= '+' || ch == '.' || ch == '?' || ch >= '[' && ch <= '^' || ch >= '{' && ch <= '}'
}

func (s *regexpState) eatPatternCharacters() bool {
	start := s.pos
	for ch := s.current(); ch != -1 && !isRegexpSyntaxCharacter(ch); ch = s.current() {
		s.advance()
	}
	return s.pos != start
}

func (s *regexpState) eatExtendedPatternCharacter() bool {
	ch := s.current()
	if ch != -1 && ch != '$' && !(ch >= '(' && ch <= '+') && ch != '.' && ch != '?' && ch != '[' && ch != '^' && ch != '|' {
		s.advance()
		return true
	}
	return false
}

func (s *regexpState) groupSpecifier() {
	if s.eat('?') {
		if !s.eatGroupName() {
			s.raise("Invalid group")
		}
		known := s.groupNames[s.lastStringValue]
		for _, altID := range known {
			if !altID.separatedFrom(s.branchID) {
				s.raise("Duplicate capture group name")
			}
		}
		s.groupNames[s.lastStringValue] = append(known, s.branchID)
	}
}

func (s *regexpState) eatGroupName() bool {
	s.lastStringValue = ""
	if s.eat('<') {
		if s.eatRegExpIdentifierName() && s.eat('>') {
			return true
		}
		s.raise("Invalid capture group name")
	}
	return false
}

func (s *regexpState) eatRegExpIdentifierName() bool {
	s.lastStringValue = ""
	if s.eatRegExpIdentifierStart() {
		s.lastStringValue += codePointString(s.lastIntValue)
		for s.eatRegExpIdentifierPart() {
			s.lastStringValue += codePointString(s.lastIntValue)
		}
		return true
	}
	return false
}

func (s *regexpState) eatRegExpIdentifierStart() bool {
	start := s.pos
	ch := s.currentU(true)
	s.advanceU(true)
	if ch == '\\' && s.eatRegExpUnicodeEscapeSequence(true) {
		ch = s.lastIntValue
	}
	if ch >= 0 && (js_lexer.IsUnicode17IdentifierStart(rune(ch)) || ch == '$' || ch == '_') {
		s.lastIntValue = ch
		return true
	}
	s.pos = start
	return false
}

func (s *regexpState) eatRegExpIdentifierPart() bool {
	start := s.pos
	ch := s.currentU(true)
	s.advanceU(true)
	if ch == '\\' && s.eatRegExpUnicodeEscapeSequence(true) {
		ch = s.lastIntValue
	}
	if ch >= 0 && (js_lexer.IsUnicode17IdentifierContinue(rune(ch)) || ch == '$' || ch == '_' || ch == 0x200C || ch == 0x200D) {
		s.lastIntValue = ch
		return true
	}
	s.pos = start
	return false
}

func (s *regexpState) eatAtomEscape() bool {
	if s.eatBackReference() || s.eatCharacterClassEscape() != charSetNone || s.eatCharacterEscape() || (s.switchN && s.eatKGroupName()) {
		return true
	}
	if s.switchU {
		// Make the same message as V8
		if s.current() == 'c' {
			s.raise("Invalid unicode escape")
		}
		s.raise("Invalid escape")
	}
	return false
}

func (s *regexpState) eatBackReference() bool {
	start := s.pos
	if s.eatDecimalEscape() {
		n := s.lastIntValue
		if s.switchU {
			if n > s.maxBackReference {
				s.maxBackReference = n
			}
			return true
		}
		if n <= s.numCapturingParens {
			return true
		}
		s.pos = start
	}
	return false
}

func (s *regexpState) eatKGroupName() bool {
	if s.eat('k') {
		if s.eatGroupName() {
			s.backReferenceNames = append(s.backReferenceNames, s.lastStringValue)
			return true
		}
		s.raise("Invalid named reference")
	}
	return false
}

func (s *regexpState) eatCharacterEscape() bool {
	return s.eatControlEscape() ||
		s.eatCControlLetter() ||
		s.eatZero() ||
		s.eatHexEscapeSequence() ||
		s.eatRegExpUnicodeEscapeSequence(false) ||
		(!s.switchU && s.eatLegacyOctalEscapeSequence()) ||
		s.eatIdentityEscape()
}

func (s *regexpState) eatCControlLetter() bool {
	start := s.pos
	if s.eat('c') {
		if s.eatControlLetter() {
			return true
		}
		s.pos = start
	}
	return false
}

func (s *regexpState) eatZero() bool {
	if s.current() == '0' && !isRegexpDecimalDigit(s.lookahead()) {
		s.lastIntValue = 0
		s.advance()
		return true
	}
	return false
}

func (s *regexpState) eatControlEscape() bool {
	value := -1
	switch s.current() {
	case 't':
		value = 0x09
	case 'n':
		value = 0x0A
	case 'v':
		value = 0x0B
	case 'f':
		value = 0x0C
	case 'r':
		value = 0x0D
	}
	if value < 0 {
		return false
	}
	s.lastIntValue = value
	s.advance()
	return true
}

func (s *regexpState) eatControlLetter() bool {
	ch := s.current()
	if isRegexpControlLetter(ch) {
		s.lastIntValue = ch % 0x20
		s.advance()
		return true
	}
	return false
}

func isRegexpControlLetter(ch int) bool {
	return ch >= 'A' && ch <= 'Z' || ch >= 'a' && ch <= 'z'
}

func (s *regexpState) eatRegExpUnicodeEscapeSequence(forceU bool) bool {
	start := s.pos
	switchU := forceU || s.switchU
	if s.eat('u') {
		if s.eatFixedHexDigits(4) {
			lead := s.lastIntValue
			if switchU && lead >= 0xD800 && lead <= 0xDBFF {
				leadSurrogateEnd := s.pos
				if s.eat('\\') && s.eat('u') && s.eatFixedHexDigits(4) {
					trail := s.lastIntValue
					if trail >= 0xDC00 && trail <= 0xDFFF {
						s.lastIntValue = (lead-0xD800)*0x400 + (trail - 0xDC00) + 0x10000
						return true
					}
				}
				s.pos = leadSurrogateEnd
				s.lastIntValue = lead
			}
			return true
		}
		if switchU && s.eat('{') && s.eatHexDigits() && s.eat('}') && s.lastIntValue >= 0 && s.lastIntValue <= 0x10FFFF {
			return true
		}
		if switchU {
			s.raise("Invalid unicode escape")
		}
		s.pos = start
	}
	return false
}

func (s *regexpState) eatIdentityEscape() bool {
	if s.switchU {
		if s.eatSyntaxCharacter() {
			return true
		}
		if s.eat('/') {
			s.lastIntValue = '/'
			return true
		}
		return false
	}
	ch := s.current()
	if ch != 'c' && (!s.switchN || ch != 'k') {
		s.lastIntValue = ch
		s.advance()
		return true
	}
	return false
}

func (s *regexpState) eatDecimalEscape() bool {
	s.lastIntValue = 0
	ch := s.current()
	if ch >= '1' && ch <= '9' {
		for {
			s.lastIntValue = 10*s.lastIntValue + (ch - '0')
			s.advance()
			if ch = s.current(); ch < '0' || ch > '9' {
				break
			}
		}
		return true
	}
	return false
}

func (s *regexpState) eatCharacterClassEscape() int {
	ch := s.current()
	if isRegexpCharacterClassEscape(ch) {
		s.lastIntValue = -1
		s.advance()
		return charSetOk
	}
	negate := ch == 'P'
	if s.switchU && (negate || ch == 'p') {
		s.lastIntValue = -1
		s.advance()
		if s.eat('{') {
			if result := s.eatUnicodePropertyValueExpression(); result != charSetNone && s.eat('}') {
				if negate && result == charSetString {
					s.raise("Invalid property name")
				}
				return result
			}
		}
		s.raise("Invalid property name")
	}
	return charSetNone
}

func isRegexpCharacterClassEscape(ch int) bool {
	return ch == 'd' || ch == 'D' || ch == 's' || ch == 'S' || ch == 'w' || ch == 'W'
}

func (s *regexpState) eatUnicodePropertyValueExpression() int {
	start := s.pos

	// UnicodePropertyName "=" UnicodePropertyValue
	if s.eatUnicodePropertyName() && s.eat('=') {
		name := s.lastStringValue
		if s.eatUnicodePropertyValue() {
			value := s.lastStringValue
			values, ok := acornNonBinary[name]
			if !ok {
				s.raise("Invalid property name")
			}
			if !values[value] {
				s.raise("Invalid property value")
			}
			return charSetOk
		}
	}
	s.pos = start

	// LoneUnicodePropertyNameOrValue
	if s.eatUnicodePropertyValue() {
		nameOrValue := s.lastStringValue
		if acornBinary[nameOrValue] {
			return charSetOk
		}
		if s.switchV && acornBinaryOfStrings[nameOrValue] {
			return charSetString
		}
		s.raise("Invalid property name")
	}
	return charSetNone
}

func (s *regexpState) eatUnicodePropertyName() bool {
	s.lastStringValue = ""
	for ch := s.current(); isRegexpControlLetter(ch) || ch == '_'; ch = s.current() {
		s.lastStringValue += string(rune(ch))
		s.advance()
	}
	return s.lastStringValue != ""
}

func (s *regexpState) eatUnicodePropertyValue() bool {
	s.lastStringValue = ""
	for ch := s.current(); isRegexpControlLetter(ch) || ch == '_' || isRegexpDecimalDigit(ch); ch = s.current() {
		s.lastStringValue += string(rune(ch))
		s.advance()
	}
	return s.lastStringValue != ""
}

func (s *regexpState) eatCharacterClass() bool {
	if s.eat('[') {
		negate := s.eat('^')
		result := s.classContents()
		if !s.eat(']') {
			s.raise("Unterminated character class")
		}
		if negate && result == charSetString {
			s.raise("Negated character class may contain strings")
		}
		return true
	}
	return false
}

func (s *regexpState) classContents() int {
	if s.current() == ']' {
		return charSetOk
	}
	if s.switchV {
		return s.classSetExpression()
	}
	s.nonEmptyClassRanges()
	return charSetOk
}

func (s *regexpState) nonEmptyClassRanges() {
	for s.eatClassAtom() {
		left := s.lastIntValue
		if s.eat('-') && s.eatClassAtom() {
			right := s.lastIntValue
			if s.switchU && (left == -1 || right == -1) {
				s.raise("Invalid character class")
			}
			if left != -1 && right != -1 && left > right {
				s.raise("Range out of order in character class")
			}
		}
	}
}

func (s *regexpState) eatClassAtom() bool {
	start := s.pos
	if s.eat('\\') {
		if s.eatClassEscape() {
			return true
		}
		if s.switchU {
			// Make the same message as V8
			if ch := s.current(); ch == 'c' || isRegexpOctalDigit(ch) {
				s.raise("Invalid class escape")
			}
			s.raise("Invalid escape")
		}
		s.pos = start
	}
	if ch := s.current(); ch != ']' {
		s.lastIntValue = ch
		s.advance()
		return true
	}
	return false
}

func (s *regexpState) eatClassEscape() bool {
	start := s.pos
	if s.eat('b') {
		s.lastIntValue = 0x08
		return true
	}
	if s.switchU && s.eat('-') {
		s.lastIntValue = '-'
		return true
	}
	if !s.switchU && s.eat('c') {
		if s.eatClassControlLetter() {
			return true
		}
		s.pos = start
	}
	return s.eatCharacterClassEscape() != charSetNone || s.eatCharacterEscape()
}

func (s *regexpState) classSetExpression() int {
	result := charSetOk
	if s.eatClassSetRange() {
	} else if subResult := s.eatClassSetOperand(); subResult != charSetNone {
		if subResult == charSetString {
			result = charSetString
		}
		// ClassIntersection
		start := s.pos
		for s.eatChars('&', '&') {
			if s.current() != '&' {
				if subResult = s.eatClassSetOperand(); subResult != charSetNone {
					if subResult != charSetString {
						result = charSetOk
					}
					continue
				}
			}
			s.raise("Invalid character in character class")
		}
		if start != s.pos {
			return result
		}
		// ClassSubtraction
		for s.eatChars('-', '-') {
			if s.eatClassSetOperand() != charSetNone {
				continue
			}
			s.raise("Invalid character in character class")
		}
		if start != s.pos {
			return result
		}
	} else {
		s.raise("Invalid character in character class")
	}
	// ClassUnion
	for {
		if s.eatClassSetRange() {
			continue
		}
		subResult := s.eatClassSetOperand()
		if subResult == charSetNone {
			return result
		}
		if subResult == charSetString {
			result = charSetString
		}
	}
}

func (s *regexpState) eatClassSetRange() bool {
	start := s.pos
	if s.eatClassSetCharacter() {
		left := s.lastIntValue
		if s.eat('-') && s.eatClassSetCharacter() {
			right := s.lastIntValue
			if left != -1 && right != -1 && left > right {
				s.raise("Range out of order in character class")
			}
			return true
		}
		s.pos = start
	}
	return false
}

func (s *regexpState) eatClassSetOperand() int {
	if s.eatClassSetCharacter() {
		return charSetOk
	}
	if result := s.eatClassStringDisjunction(); result != charSetNone {
		return result
	}
	return s.eatNestedClass()
}

func (s *regexpState) eatNestedClass() int {
	start := s.pos
	if s.eat('[') {
		negate := s.eat('^')
		result := s.classContents()
		if s.eat(']') {
			if negate && result == charSetString {
				s.raise("Negated character class may contain strings")
			}
			return result
		}
		s.pos = start
	}
	if s.eat('\\') {
		if result := s.eatCharacterClassEscape(); result != charSetNone {
			return result
		}
		s.pos = start
	}
	return charSetNone
}

func (s *regexpState) eatClassStringDisjunction() int {
	start := s.pos
	if s.eatChars('\\', 'q') {
		if s.eat('{') {
			result := s.classStringDisjunctionContents()
			if s.eat('}') {
				return result
			}
		} else {
			// Make the same message as V8
			s.raise("Invalid escape")
		}
		s.pos = start
	}
	return charSetNone
}

func (s *regexpState) classStringDisjunctionContents() int {
	result := s.classString()
	for s.eat('|') {
		if s.classString() == charSetString {
			result = charSetString
		}
	}
	return result
}

func (s *regexpState) classString() int {
	count := 0
	for s.eatClassSetCharacter() {
		count++
	}
	if count == 1 {
		return charSetOk
	}
	return charSetString
}

func (s *regexpState) eatClassSetCharacter() bool {
	start := s.pos
	if s.eat('\\') {
		if s.eatCharacterEscape() || s.eatClassSetReservedPunctuator() {
			return true
		}
		if s.eat('b') {
			s.lastIntValue = 0x08
			return true
		}
		s.pos = start
		return false
	}
	ch := s.current()
	if ch < 0 || ch == s.lookahead() && isClassSetReservedDoublePunctuatorCharacter(ch) {
		return false
	}
	if isClassSetSyntaxCharacter(ch) {
		return false
	}
	s.advance()
	s.lastIntValue = ch
	return true
}

func isClassSetReservedDoublePunctuatorCharacter(ch int) bool {
	return ch == '!' || ch >= '#' && ch <= '&' || ch >= '*' && ch <= ',' || ch == '.' || ch >= ':' && ch <= '@' || ch == '^' || ch == '`' || ch == '~'
}

func isClassSetSyntaxCharacter(ch int) bool {
	return ch == '(' || ch == ')' || ch == '-' || ch == '/' || ch >= '[' && ch <= ']' || ch >= '{' && ch <= '}'
}

func (s *regexpState) eatClassSetReservedPunctuator() bool {
	ch := s.current()
	if ch == '!' || ch == '#' || ch == '%' || ch == '&' || ch == ',' || ch == '-' || ch >= ':' && ch <= '>' || ch == '@' || ch == '`' || ch == '~' {
		s.lastIntValue = ch
		s.advance()
		return true
	}
	return false
}

func (s *regexpState) eatClassControlLetter() bool {
	ch := s.current()
	if isRegexpDecimalDigit(ch) || ch == '_' {
		s.lastIntValue = ch % 0x20
		s.advance()
		return true
	}
	return false
}

func (s *regexpState) eatHexEscapeSequence() bool {
	start := s.pos
	if s.eat('x') {
		if s.eatFixedHexDigits(2) {
			return true
		}
		if s.switchU {
			s.raise("Invalid escape")
		}
		s.pos = start
	}
	return false
}

func (s *regexpState) eatDecimalDigits() bool {
	start := s.pos
	s.lastIntValue = 0
	for ch := s.current(); isRegexpDecimalDigit(ch); ch = s.current() {
		s.lastIntValue = regexpSaturate(10*s.lastIntValue + (ch - '0'))
		s.advance()
	}
	return s.pos != start
}

func isRegexpDecimalDigit(ch int) bool {
	return ch >= '0' && ch <= '9'
}

func (s *regexpState) eatHexDigits() bool {
	start := s.pos
	s.lastIntValue = 0
	for ch := s.current(); isRegexpHexDigit(ch); ch = s.current() {
		s.lastIntValue = regexpSaturate(16*s.lastIntValue + regexpHexToInt(ch))
		s.advance()
	}
	return s.pos != start
}

// regexpSaturate keeps a number that JavaScript would hold as a large
// double from overflowing an int. Values above this limit compare the
// same way in every check that uses them.
func regexpSaturate(n int) int {
	if n > 1<<40 {
		return 1 << 40
	}
	return n
}

func isRegexpHexDigit(ch int) bool {
	return ch >= '0' && ch <= '9' || ch >= 'A' && ch <= 'F' || ch >= 'a' && ch <= 'f'
}

func regexpHexToInt(ch int) int {
	switch {
	case ch >= 'A' && ch <= 'F':
		return 10 + ch - 'A'
	case ch >= 'a' && ch <= 'f':
		return 10 + ch - 'a'
	}
	return ch - '0'
}

// eatLegacyOctalEscapeSequence allows only 0-377 (octal), that is 0-255.
func (s *regexpState) eatLegacyOctalEscapeSequence() bool {
	if s.eatOctalDigit() {
		n1 := s.lastIntValue
		if s.eatOctalDigit() {
			n2 := s.lastIntValue
			if n1 <= 3 && s.eatOctalDigit() {
				s.lastIntValue = n1*64 + n2*8 + s.lastIntValue
			} else {
				s.lastIntValue = n1*8 + n2
			}
		} else {
			s.lastIntValue = n1
		}
		return true
	}
	return false
}

func (s *regexpState) eatOctalDigit() bool {
	ch := s.current()
	if isRegexpOctalDigit(ch) {
		s.lastIntValue = ch - '0'
		s.advance()
		return true
	}
	s.lastIntValue = 0
	return false
}

func isRegexpOctalDigit(ch int) bool {
	return ch >= '0' && ch <= '7'
}

func (s *regexpState) eatFixedHexDigits(length int) bool {
	start := s.pos
	s.lastIntValue = 0
	for i := 0; i < length; i++ {
		ch := s.current()
		if !isRegexpHexDigit(ch) {
			s.pos = start
			return false
		}
		s.lastIntValue = 16*s.lastIntValue + regexpHexToInt(ch)
		s.advance()
	}
	return true
}

// babelRegExpFlagsError returns the error that @babel/parser reports for
// the flags of a regular expression literal and the byte offset in flags
// just after the flag it reports, or "". Babel checks the flags but not
// the pattern.
func babelRegExpFlagsError(flags string) (string, int) {
	seen := ""
	for i, c := range flags {
		switch {
		case strings.ContainsRune("dgimsuvy", c):
			if (c == 'v' && strings.ContainsRune(seen, 'u')) || (c == 'u' && strings.ContainsRune(seen, 'v')) {
				return "The 'u' and 'v' regular expression flags cannot be enabled at the same time", i + utf8.RuneLen(c)
			}
			if strings.ContainsRune(seen, c) {
				return "Duplicate regular expression flag", i + utf8.RuneLen(c)
			}
		default:
			return "Invalid regular expression flag", i + utf8.RuneLen(c)
		}
		seen += string(c)
	}
	return "", 0
}
