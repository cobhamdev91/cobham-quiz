package question

import (
	"strings"

	"golang.org/x/text/unicode/norm"
)

const (
	matchModeExact    = "exact"
	matchModeContains = "contains"
)

// normalizeText applies Unicode NFC normalization, optional whitespace trimming/collapsing, and case folding.
func normalizeText(raw string, trim, caseSensitive bool) string {
	normalized := norm.NFC.String(raw)
	if trim {
		normalized = strings.Join(strings.Fields(normalized), " ")
	}
	if !caseSensitive {
		normalized = strings.ToLower(normalized)
	}
	return normalized
}

func boolOrDefault(ptr *bool, fallback bool) bool {
	if ptr == nil {
		return fallback
	}
	return *ptr
}

func matchesAcceptedText(candidate string, accepted []string, trim, caseSensitive bool, matchMode string) bool {
	got := normalizeText(candidate, trim, caseSensitive)
	if got == "" {
		return false
	}
	mode := strings.TrimSpace(matchMode)
	if mode == "" {
		mode = matchModeExact
	}
	for _, rawExpected := range accepted {
		want := normalizeText(rawExpected, trim, caseSensitive)
		if want == "" {
			continue
		}
		if mode == matchModeContains {
			if strings.Contains(got, want) {
				return true
			}
			continue
		}
		if got == want {
			return true
		}
	}
	return false
}

func validateAcceptedAnswers(accepted []string, field string) error {
	if len(accepted) == 0 {
		return invalidQuestion(field, "min_accepted")
	}
	for _, ans := range accepted {
		if strings.TrimSpace(norm.NFC.String(ans)) == "" {
			return invalidQuestion(field, "empty_accepted")
		}
	}
	return nil
}
