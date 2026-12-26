package androidfont

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/Maxiviper117/voa/style"
)

const maxFamilyBytes = 256
const maxAxisBytes = 4096
const maxAxes = 64

// Canonicalize at the actual Android float32 font API precision. The
// comparable string is also the cache identity and bounded JNI payload.
func normalizeFont(family, variations string) (string, string, error) {
	bad := func() (string, string, error) {
		return "", "", fmt.Errorf("invalid Android font family or variation axes")
	}
	if !utf8.ValidString(family) || len(family) > maxFamilyBytes || len(variations) > maxAxisBytes {
		return bad()
	}
	if strings.IndexFunc(family, func(r rune) bool { return !unicode.IsPrint(r) }) >= 0 {
		return bad()
	}
	if family != "" {
		family = strings.TrimSpace(family)
		if family == "" {
			return bad()
		}
	}
	switch strings.ToLower(family) {
	case "sans-serif", "serif", "monospace":
		family = strings.ToLower(family)
	}
	if variations == "" {
		return family, "", nil
	}
	if family == "" {
		return bad()
	}
	parts := strings.Split(variations, ",")
	if len(parts) > maxAxes {
		return bad()
	}
	seen := make(map[string]bool, len(parts))
	for i, part := range parts {
		tag, raw, ok := strings.Cut(part, "=")
		if !ok || len(tag) != 4 || seen[tag] || !axisTag(tag) {
			return bad()
		}
		seen[tag] = true
		value, err := strconv.ParseFloat(raw, 64)
		if err != nil || math.IsNaN(value) || math.IsInf(value, 0) {
			return bad()
		}
		android := float32(value)
		if math.IsInf(float64(android), 0) || android == 0 && value != 0 {
			return bad()
		}
		if android == 0 {
			android = 0 // canonicalize negative zero
		}
		parts[i] = tag + "=" + strconv.FormatFloat(float64(android), 'g', -1, 32)
	}
	sort.Strings(parts)
	return family, strings.Join(parts, ","), nil
}

func axisTag(tag string) bool {
	for _, r := range tag {
		if !(r >= 'A' && r <= 'Z' || r >= 'a' && r <= 'z' || r >= '0' && r <= '9') {
			return false
		}
	}
	return true
}

func requestForStyle(s style.Style, text string) (Request, error) {
	family, axes, err := normalizeFont(s.FontFamily, s.FontVariations)
	if err != nil {
		return Request{}, err
	}
	r := Request{Text: text, Size: float32(s.Size), Bold: s.Bold, Mono: s.Mono || family == "monospace", Family: family, Variations: axes}
	if !r.Valid() {
		return Request{}, fmt.Errorf("invalid Android text request")
	}
	return r, nil
}
