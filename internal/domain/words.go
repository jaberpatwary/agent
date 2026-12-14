package domain

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// HasWord tells whether text has the word, alone or with Bangla endings
// (গোলের, ক্রিকেটারদের, ঢাকায়), not as the start of another word: "গোল"
// is not in "গোলাগুলি", "ব্যাটার" not in "ব্যাটারি", "শান্ত" not in
// "শান্তি". A word of more than one (with a space) is looked for as it is,
// at the start of a word ("কেন " is not in "থাকেন "). Case and the two
// spellings of য়, ড়, ঢ় do not count.
func HasWord(text, word string) bool {
	text, word = foldWord(text), foldWord(word)
	if word == "" {
		return false
	}
	if strings.ContainsAny(word, " \t") {
		for from := 0; ; {
			i := strings.Index(text[from:], word)
			if i < 0 {
				return false
			}
			i += from
			if prev, _ := utf8.DecodeLastRuneInString(text[:i]); i == 0 || !(unicode.IsLetter(prev) || unicode.IsMark(prev) || unicode.IsNumber(prev)) {
				return true
			}
			from = i + len(word)
		}
	}
	for _, tok := range strings.FieldsFunc(text, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsMark(r) && !unicode.IsNumber(r)
	}) {
		if strings.HasPrefix(tok, word) && endings(tok[len(word):]) {
			return true
		}
	}
	return false
}

// wordEndings are the Bangla endings a word may take, one after another
// (ক্রিকেট+ার+দের): case endings, plurals, the article and emphasis.
var wordEndings = []string{
	"গুলোর", "গুলোতে", "গুলো", "গুলির", "গুলি", "দেরকে", "দের", "য়ের", "য়ে", "য়",
	"টিতে", "টির", "টি", "টার", "টা", "সহ", "ের", "এর", "ার", "েরা", "রা", "র",
	"তে", "কে", "ীয়", "েই", "ই", "েও", "ও", "ে", "জন",
}

func init() {
	for i, e := range wordEndings {
		wordEndings[i] = foldWord(e)
	}
}

func endings(rest string) bool {
	if rest == "" {
		return true
	}
	for _, e := range wordEndings {
		if strings.HasPrefix(rest, e) && endings(rest[len(e):]) {
			return true
		}
	}
	return false
}

var wordFolds = strings.NewReplacer(
	"য়", "য়", // য় as two letters -> one
	"ড়", "ড়", // ড়
	"ঢ়", "ঢ়", // ঢ়
)

func foldWord(s string) string { return strings.ToLower(wordFolds.Replace(s)) }
