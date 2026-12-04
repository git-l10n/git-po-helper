package util

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Limit revision operands to Git's named references. A translated type
// inside ^{...} is still a candidate, even when it isn't a Git object type.
var revisionRE = regexp.MustCompile(`([A-Z][A-Z0-9_]*)(\^\{[\pL\pM\pN_-]*\}|[~^][0-9]*)?`)
var refPathRE = regexp.MustCompile(`refs/([\pL\pM\pN_-]+)(?:/(?:<[^<>/\s]+>|%s|[\pL\pM\pN_-]+))*/?`)

func knownRevision(name string) bool {
	switch name {
	case "HEAD", "ORIG_HEAD", "MERGE_HEAD", "FETCH_HEAD", "CHERRY_PICK_HEAD",
		"REVERT_HEAD", "REBASE_HEAD", "BISECT_HEAD", "AUTO_MERGE":
		return true
	}
	return false
}

func revisionBounded(text string, start, end int) bool {
	if start > 0 {
		r, _ := utf8.DecodeLastRuneInString(text[:start])
		if !inlineBoundary(r) && r != '=' {
			return false
		}
	}
	tail := strings.TrimPrefix(text[end:], ".")
	if tail == "" {
		return true
	}
	r, _ := utf8.DecodeRuneInString(tail)
	return inlineBoundary(r) || strings.ContainsRune(":!?", r)
}

// Rows have the same roles on both sides. Empty spans denote an absent
// revision operator or terminal HEAD component.
type revisionExample struct {
	match      typoExample
	spans      [2]typoSpan
	path       typoSpan
	remoteOnly bool // Complete refs/remotes/<remote>, with no leaf.
}

func revisionExamples(text string, source bool) []revisionExample {
	var rows []revisionExample
	for _, m := range revisionRE.FindAllStringSubmatchIndex(text, -1) {
		name := text[m[2]:m[3]]
		if !knownRevision(name) && (source || m[4] < 0 && !strings.Contains(name, "_HEAD")) {
			continue
		}
		if !revisionBounded(text, m[0], m[1]) {
			continue
		}
		operator := text[m[3]:m[1]]
		anchors := []string{name}
		if operator != "" {
			anchors = append(anchors, operator)
		} else if strings.Contains(name, "_HEAD") {
			anchors = append(anchors, "_HEAD")
		}
		rows = append(rows, revisionExample{
			match: typoExample{kind: "revision", tokens: []string{name, operator}, anchors: anchors},
			spans: [2]typoSpan{{m[2], m[3]}, {m[3], m[1]}},
		})
	}
	for _, m := range refPathRE.FindAllStringSubmatchIndex(text, -1) {
		if !revisionBounded(text, m[0], m[1]) {
			continue
		}
		namespace := text[m[2]:m[3]]
		tail := text[m[3]:m[1]]
		// A remote's default branch has a fixed terminal HEAD. Other
		// branch names and metavar spellings belong to the caller.
		leaf := typoSpan{}
		terminal := ""
		next, _ := utf8.DecodeRuneInString(text[m[1]:])
		remoteOnly := namespace == "remotes" && strings.Count(tail, "/") == 1 && len(tail) > 1 &&
			(m[1] == len(text) || unicode.IsSpace(next) || unicode.Is(unicode.Pf, next) || strings.ContainsRune("'\"`", next))
		if parts := strings.Split(tail, "/"); len(parts) == 3 && parts[1] != "" && parts[2] != "" {
			if namespace == "remotes" && (!source || parts[2] == "HEAD") {
				terminal = parts[2]
				leaf = typoSpan{m[1] - len(terminal), m[1]}
			}
		}
		rows = append(rows, revisionExample{
			match:      typoExample{kind: "refs path", tokens: []string{namespace, tail}, anchors: []string{"refs/"}},
			spans:      [2]typoSpan{{m[2], m[3]}, leaf},
			path:       typoSpan{m[0], m[1]},
			remoteOnly: remoteOnly,
		})
	}
	return rows
}

func revisionMatches(rows []revisionExample) []typoExample {
	matches := make([]typoExample, len(rows))
	for i := range rows {
		matches[i] = rows[i].match
	}
	return matches
}

// For a remote namespace error the older checker reports the whole path.
// Claim that path only when removing the namespace leaves the same fixed
// HEAD leaf and the dictionary recognizes both remote names as metavars.
func equivalentRemoteTail(form typoForm, left, right revisionExample) bool {
	if left.match.kind != "refs path" || left.match.tokens[0] != "remotes" {
		return false
	}
	src, dst := left.match.tokens[1], right.match.tokens[1]
	if !strings.HasPrefix(src, "/<") || !strings.HasSuffix(src, ">/HEAD") ||
		strings.Count(src, "/") != 2 || strings.Count(dst, "/") != 2 || !strings.HasSuffix(dst, "/HEAD") {
		return false
	}
	form.source, form.target = src, dst
	a, b := normalizeTypoText(form)
	return a.text == "/<...>/HEAD" && b.text == a.text
}

func revisionFields(form typoForm) []typoField {
	before := revisionExamples(form.source, true)
	if len(before) == 0 {
		return nil
	}
	after := revisionExamples(form.target, false)
	var fields []typoField
	for i, p := range pairTypoExamples(revisionMatches(before), revisionMatches(after)) {
		left := &before[i]
		if p.target < 0 {
			// A distinct named pseudoref is required even if its entire
			// spelling disappeared. A bare HEAD may be part of prose.
			if !p.ambiguous && left.match.kind == "revision" && strings.HasSuffix(left.match.tokens[0], "_HEAD") &&
				!strings.Contains(form.target, left.match.tokens[0]) {
				fields = append(fields, typoField{rule: "revision", source: &left.spans[0], missing: true})
			}
			continue
		}
		for j := range left.spans {
			src, dst := &left.spans[j], &after[p.target].spans[j]
			if src.end == src.start {
				continue
			}
			field := typoField{rule: left.match.kind, source: src}
			if dst.start < dst.end {
				// Identical literals cannot explain a legacy mismatch in the
				// enclosing option or path (e.g. --source=HEAD vs bare HEAD).
				if form.source[src.start:src.end] == form.target[dst.start:dst.end] {
					continue
				}
				field.target = dst
			} else if left.match.kind == "revision" || after[p.target].remoteOnly {
				field.missing = true
			} else {
				continue
			}
			if j == 0 && equivalentRemoteTail(form, *left, after[p.target]) {
				field.sourceWord, field.targetWord = &left.path, &after[p.target].path
			}
			fields = append(fields, field)
		}
	}
	return fields
}

var remoteHeadLeafRE = regexp.MustCompile(`%(?:[1-9][0-9]*\$)?s/(?i:(head))\b`)

func remoteHeadLeafFields(form typoForm) []typoField {
	if !strings.Contains(form.source, "/HEAD") {
		return nil
	}
	a, b := remoteHeadLeafRE.FindAllStringSubmatchIndex(form.source, -1), remoteHeadLeafRE.FindAllStringSubmatchIndex(form.target, -1)
	if len(a) != 1 || len(b) != 1 {
		return nil
	}
	x, y := a[0], b[0]
	for _, v := range []struct {
		text string
		m    []int
	}{{form.source, x}, {form.target, y}} {
		open, _ := utf8.DecodeLastRuneInString(v.text[:v.m[0]])
		close, _ := utf8.DecodeRuneInString(v.text[v.m[1]:])
		if !commandQuotePair(open, close) {
			return nil
		}
	}
	if form.source[x[2]:x[3]] != "HEAD" {
		return nil
	}
	return []typoField{{rule: "remote HEAD", source: &typoSpan{x[2], x[3]}, target: &typoSpan{y[2], y[3]}}}
}
