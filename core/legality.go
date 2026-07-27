package core

import "strings"

var supportedLegalities = []string{"standard", "alchemy", "explorer", "historic", "timeless", "brawl"}

func SupportedLegalities() []string {
	return append([]string(nil), supportedLegalities...)
}

func NormalizeLegality(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	for _, supported := range supportedLegalities {
		if value == supported {
			return value
		}
	}
	return ""
}

func LegalityLabel(value string) string {
	value = NormalizeLegality(value)
	if value == "" {
		return "All formats"
	}
	return strings.ToUpper(value[:1]) + value[1:]
}
