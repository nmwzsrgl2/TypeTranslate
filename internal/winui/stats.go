package winui

import (
	"strconv"
	"time"

	"typetranslate/internal/core"
)

const statsMaxRecords = 20

type translationRecord struct {
	at         time.Time
	original   string
	translated string
	dir        core.Direction
	local      bool // true: embedded dictionary; false: LLM
	tokens     int
}

// statsStore keeps token usage and the most recent translations in memory
// only. It is never persisted; everything disappears when the process exits.
type statsStore struct {
	records     []translationRecord // newest first, at most statsMaxRecords
	totalTokens int
	totalCount  int
	localCount  int
	llmCount    int
}

func (s *statsStore) add(rec translationRecord) {
	if rec.tokens < 0 {
		rec.tokens = 0
	}
	s.records = append(s.records, translationRecord{})
	copy(s.records[1:], s.records)
	s.records[0] = rec
	if len(s.records) > statsMaxRecords {
		s.records = s.records[:statsMaxRecords]
	}
	s.totalTokens += rec.tokens
	s.totalCount++
	if rec.local {
		s.localCount++
	} else {
		s.llmCount++
	}
}

func (s *statsStore) cost(pricePerMillion float64) float64 {
	if pricePerMillion <= 0 || s.totalTokens <= 0 {
		return 0
	}
	return float64(s.totalTokens) * pricePerMillion / 1_000_000
}

func recordCost(tokens int, pricePerMillion float64) float64 {
	if pricePerMillion <= 0 || tokens <= 0 {
		return 0
	}
	return float64(tokens) * pricePerMillion / 1_000_000
}

func commaInt(v int64) string {
	neg := v < 0
	if neg {
		v = -v
	}
	s := strconv.FormatInt(v, 10)
	out := make([]byte, 0, len(s)+len(s)/3+1)
	for i := 0; i < len(s); i++ {
		if i > 0 && (len(s)-i)%3 == 0 {
			out = append(out, ',')
		}
		out = append(out, s[i])
	}
	if neg {
		return "-" + string(out)
	}
	return string(out)
}

// formatCost renders a CNY amount: ¥0.0000, ¥<0.0001 for tiny non-zero values,
// six decimals below one cent, and grouped two decimals for large amounts.
func formatCost(v float64) string {
	if v <= 0 {
		return "¥0.0000"
	}
	if v < 0.0001 {
		return "¥<0.0001"
	}
	if v < 0.01 {
		return "¥" + strconv.FormatFloat(v, 'f', 6, 64)
	}
	if v < 1000 {
		return "¥" + strconv.FormatFloat(v, 'f', 4, 64)
	}
	intPart := int64(v)
	frac := int64((v-float64(intPart))*100 + 0.5)
	if frac >= 100 {
		intPart++
		frac -= 100
	}
	fs := strconv.FormatInt(frac, 10)
	if len(fs) < 2 {
		fs = "0" + fs
	}
	return "¥" + commaInt(intPart) + "." + fs
}

// formatPrice renders a price for editing in the panel's input field.
func formatPrice(v float64) string {
	if v <= 0 {
		return ""
	}
	return strconv.FormatFloat(v, 'f', -1, 64)
}

func formatTokens(n int) string {
	return commaInt(int64(n))
}
