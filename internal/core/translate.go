package core

import (
	"strings"

	"typetranslate/internal/dict"
)

// Route says where a translation comes from.
type Route int

const (
	// RouteLocal means the embedded dictionary resolved the text.
	RouteLocal Route = iota
	// RouteLLM means the text must be sent to the configured LLM.
	RouteLLM
)

// Plan describes how a piece of text should be translated.
type Plan struct {
	Direction Direction
	Route     Route
	Local     string
}

// PlanTranslation decides between the local dictionary and the LLM.
//
// Rules:
//   - Chinese text containing Han characters -> Chinese to English.
//   - English text (no Han characters) -> English to Chinese.
//   - A single word / short lexical headword found in the local dictionary is
//     translated locally.
//   - Sentences, punctuated phrases and anything not in the dictionary go to
//     the LLM.
func PlanTranslation(text string) (Plan, bool) {
	trimmed := strings.TrimSpace(text)
	dir, ok := DetectDirection(trimmed)
	if !ok {
		return Plan{Direction: dir, Route: RouteLLM}, false
	}
	if dir == ZhToEn {
		if IsLocalZhEligible(trimmed) {
			if en, found := dict.LookupZh(trimmed); found {
				return Plan{Direction: dir, Route: RouteLocal, Local: en}, true
			}
		}
		return Plan{Direction: dir, Route: RouteLLM}, true
	}
	if IsLocalEnEligible(trimmed) {
		if zh, found := dict.LookupEn(trimmed); found {
			return Plan{Direction: dir, Route: RouteLocal, Local: zh}, true
		}
	}
	return Plan{Direction: dir, Route: RouteLLM}, true
}
