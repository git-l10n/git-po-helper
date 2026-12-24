package util

import (
	"regexp"
	"strings"
)

var (
	versionContextRE = regexp.MustCompile(`(?i)(?:^|[^\w./-])(?:git|curl)\s+(?:version\s+)?(?:[<>]=?\s*)?v?$`)
	versionSuffixRE  = regexp.MustCompile(`^\.?[\w/-]`)
	versionNumberRE  = regexp.MustCompile(`[0-9]+\.[0-9]+\.[0-9]+`)
)

// A single release number may move away from the product name in translation.
// Do not infer which product or range endpoint owns a second number.
func versionFields(form typoForm) []typoField {
	if strings.Count(form.source, ".") < 2 {
		return nil
	}
	src := versionNumberRE.FindAllStringIndex(form.source, 2)
	if len(src) != 1 || !versionContextRE.MatchString(form.source[:src[0][0]]) ||
		versionSuffixRE.MatchString(form.source[src[0][1]:]) {
		return nil
	}
	field := typoField{rule: "literal.version", source: &typoSpan{src[0][0], src[0][1]}}
	switch dst := versionNumberRE.FindAllStringIndex(form.target, 2); len(dst) {
	case 0:
		field.missing = true
	case 1:
		start, end := dst[0][0], dst[0][1]
		if (start > 0 && (form.target[start-1] == '.' || form.target[start-1] == '/')) ||
			versionSuffixRE.MatchString(form.target[end:]) {
			return nil
		}
		field.target = &typoSpan{start, end}
	default:
		return nil
	}
	return []typoField{field}
}
