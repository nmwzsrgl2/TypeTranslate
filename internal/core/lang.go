// Package core contains platform-independent translation, configuration and
// OpenAI-compatible HTTP logic. It has no Win32 dependencies and is unit-tested.
package core

import (
	"strings"
	"unicode"
)

// Direction is the translation direction.
type Direction int

const (
	// ZhToEn translates Chinese into English.
	ZhToEn Direction = iota
	// EnToZh translates English into Simplified Chinese.
	EnToZh
)

// Label returns a short UI label such as "中 → 英".
func (d Direction) Label() string {
	if d == EnToZh {
		return "英 → 中"
	}
	return "中 → 英"
}

// TargetLanguage returns the language name used in prompts.
func (d Direction) TargetLanguage() string {
	if d == EnToZh {
		return "Simplified Chinese"
	}
	return "English"
}

// DetectDirection picks a direction from the text content. Any Han character
// means Chinese -> English; otherwise Latin letters mean English -> Chinese.
func DetectDirection(text string) (Direction, bool) {
	hasHan := false
	hasLatin := false
	for _, r := range text {
		if unicode.Is(unicode.Han, r) {
			hasHan = true
		} else if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') {
			hasLatin = true
		}
	}
	if hasHan {
		return ZhToEn, true
	}
	if hasLatin {
		return EnToZh, true
	}
	return ZhToEn, false
}

// sentencePunct contains punctuation that marks a phrase or sentence rather
// than a single dictionary headword. Apostrophes are deliberately excluded so
// English contractions such as "don't" remain eligible for local lookup.
const sentencePunct = "。！？；，、：,.!?;:()（）【】[]《》〈〉“”_\"\n\r\t…—"

// HasSentencePunctuation reports whether text contains punctuation that rules
// out a single-word lookup.
func HasSentencePunctuation(text string) bool {
	return strings.ContainsAny(text, sentencePunct)
}

// IsLocalZhEligible reports whether a Chinese text may be resolved from the
// local dictionary: it must be one unspaced lexical item of at most 8 Han
// characters without sentence punctuation. Exact dictionary membership is
// checked separately.
func IsLocalZhEligible(text string) bool {
	if text == "" || strings.TrimSpace(text) != text {
		return false
	}
	if HasSentencePunctuation(text) {
		return false
	}
	if strings.IndexFunc(text, unicode.IsSpace) >= 0 {
		return false
	}
	n := 0
	for _, r := range text {
		if !unicode.Is(unicode.Han, r) {
			return false
		}
		n++
	}
	return n >= 1 && n <= 8
}

// IsLocalEnEligible reports whether an English text may be resolved from the
// local dictionary: a single word or a short lexical phrase of at most three
// words, containing only letters, spaces, apostrophes and hyphens, and no
// sentence punctuation. Sentence-like input always goes to the LLM.
func IsLocalEnEligible(text string) bool {
	if text == "" || strings.TrimSpace(text) != text {
		return false
	}
	if HasSentencePunctuation(text) {
		return false
	}
	words := strings.Fields(text)
	if len(words) == 0 || len(words) > 3 {
		return false
	}
	letters := 0
	for _, r := range text {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z':
			letters++
		case r == ' ' || r == '-' || r == '\'' || r == '’':
		default:
			return false
		}
	}
	return letters > 0
}

// LooksLikeSentence reports whether text should be treated as a sentence and
// therefore always sent to the LLM. It is intentionally conservative: unknown
// words and any punctuated or multi-clause text are sentence-like; dictionary
// headwords are never reported as sentences by PlanTranslation.
func LooksLikeSentence(text string, dir Direction) bool {
	if dir == ZhToEn {
		if HasSentencePunctuation(text) || strings.IndexFunc(text, unicode.IsSpace) >= 0 {
			return true
		}
		n := 0
		for _, r := range text {
			if unicode.Is(unicode.Han, r) {
				n++
			}
		}
		return n > 8
	}
	if HasSentencePunctuation(text) {
		return true
	}
	return len(strings.Fields(text)) > 3
}
