//go:build typo_transport
// +build typo_transport

package util

import (
	"regexp"
	"strings"
)

func init() {
	activeTypoFieldRules = append(activeTypoFieldRules, transportFields)
}

// Keep the scheme and delimiter as one field. The host and repository path
// may be localized in examples and must never be claimed by this rule.
var transportRE = regexp.MustCompile(`([A-Za-z][A-Za-z0-9.+-]*:/{1,2})([\pL\pN_./%~@:+-]*)`)

func checkedTransport(prefix string) bool {
	switch prefix {
	case "git://", "file://", "ssh://":
		return true
	}
	return false
}

func transportExamples(text string) ([]typoExample, []typoSpan) {
	var examples []typoExample
	var spans []typoSpan
	for _, m := range transportRE.FindAllStringSubmatchIndex(text, -1) {
		if m[0] > 0 && strings.ContainsRune("0123456789_./+-", rune(text[m[0]-1])) {
			continue
		}
		prefix := text[m[2]:m[3]]
		endpoint := strings.TrimRight(text[m[4]:m[5]], ".")
		// Include intact non-Git URLs for pairing, so a documentation link
		// elsewhere in the message cannot stand in for a deleted scheme.
		examples = append(examples, typoExample{kind: "transport", tokens: []string{prefix}, anchors: []string{"URL", endpoint}})
		spans = append(spans, typoSpan{m[2], m[3]})
	}
	return examples, spans
}

// A unique endpoint preserved on both sides identifies the example even if
// its scheme changed. Translated endpoints still use ordinary scheme pairing.
func indexTransportEndpoints(examples []typoExample) map[string]int {
	index := make(map[string]int)
	for i, example := range examples {
		endpoint := example.anchors[1]
		if endpoint == "" {
			continue
		}
		if _, seen := index[endpoint]; seen {
			index[endpoint] = -1
		} else {
			index[endpoint] = i
		}
	}
	return index
}

func transportFields(form typoForm) []typoField {
	if !strings.Contains(form.source, "://") {
		return nil
	}
	src, left := transportExamples(form.source)
	dst, right := transportExamples(form.target)
	dstEndpoints := indexTransportEndpoints(dst)
	for endpoint, i := range indexTransportEndpoints(src) {
		if j, ok := dstEndpoints[endpoint]; ok && i >= 0 && j >= 0 {
			src[i].kind = "transport:" + endpoint
			dst[j].kind = src[i].kind
		}
	}
	var fields []typoField
	for i, pair := range pairTypoExamples(src, dst) {
		if !checkedTransport(src[i].tokens[0]) || pair.ambiguous {
			continue
		}
		f := typoField{rule: "transport", source: &left[i]}
		if pair.target >= 0 {
			f.target = &right[pair.target]
		} else {
			// An unparsed spelling or ambiguous instance cannot prove a
			// replacement. Only report absence of a unique source literal.
			if strings.Count(form.source, src[i].tokens[0]) != 1 || strings.Contains(form.target, src[i].tokens[0]) {
				continue
			}
			f.missing = true
		}
		fields = append(fields, f)
	}
	return fields
}
