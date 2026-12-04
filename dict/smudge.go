package dict

type SmudgeMap struct {
	Pattern interface{}
	Replace string
	// If reverse is true, match and replace msgId instead.
	Reverse bool
}

// SmudgeMaps defines replacement map locales
var SmudgeMaps map[string][]SmudgeMap = make(map[string][]SmudgeMap)

var keepWordSmudges = make(map[string]func(string, func(string) bool) string)

// SmudgeKeepWord applies the locale's rule for a translated keep word.
// hasSource reports whether a keep word occurs in the source message.
func SmudgeKeepWord(locale, word string, hasSource func(string) bool) string {
	if smudge := keepWordSmudges[locale]; smudge != nil {
		return smudge(word, hasSource)
	}
	return word
}
