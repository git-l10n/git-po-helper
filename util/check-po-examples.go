package util

// A rule constructs an example from one copyable fragment. Tokens include
// the literal syntax in role order, with locale-equivalent slots normalized.
// Anchors identify surviving fields, e.g. a configuration key. Both lists
// use the same representation on both sides of the translation.
type typoExample struct {
	kind    string
	tokens  []string
	anchors []string
}

type examplePair struct {
	// target is an index into the translation examples, or -1 if unpaired.
	target    int
	ambiguous bool
}

func equalExample(a, b typoExample) bool {
	if a.kind != b.kind || len(a.tokens) == 0 || len(a.tokens) != len(b.tokens) {
		return false
	}
	for i := range a.tokens {
		if a.tokens[i] != b.tokens[i] {
			return false
		}
	}
	return true
}

func sharesExampleAnchor(a, b typoExample) bool {
	if a.kind != b.kind {
		return false
	}
	for _, left := range a.anchors {
		for _, right := range b.anchors {
			if left != "" && left == right {
				return true
			}
		}
	}
	return false
}

// pairTypoExamples returns one result per source occurrence. Consume exact
// copies first, independently of sentence order. For the remaining examples
// an anchor must select a unique counterpart in both directions; multiple
// candidates are left to the caller's ambiguous-match fallback.
func pairTypoExamples(source, target []typoExample) []examplePair {
	pairs := make([]examplePair, len(source))
	used := make([]bool, len(target))
	for i, src := range source {
		pairs[i].target = -1
		for j, dst := range target {
			if !used[j] && equalExample(src, dst) {
				pairs[i].target = j
				used[j] = true
				break
			}
		}
	}

	sourceDegrees := make([]int, len(source))
	targetDegrees := make([]int, len(target))
	candidate := make([]int, len(source))
	for i, src := range source {
		if pairs[i].target >= 0 {
			continue
		}
		for j, dst := range target {
			if !used[j] && sharesExampleAnchor(src, dst) {
				candidate[i] = j
				sourceDegrees[i]++
				targetDegrees[j]++
			}
		}
	}
	for i, degree := range sourceDegrees {
		if degree == 0 {
			continue
		}
		j := candidate[i]
		if degree == 1 && targetDegrees[j] == 1 {
			pairs[i].target = j
		} else {
			pairs[i].ambiguous = true
		}
	}
	return pairs
}
