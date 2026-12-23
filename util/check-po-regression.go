package util

import (
	"fmt"
	"strconv"
	"strings"
)

type translationState int

const (
	translationMissing translationState = iota
	translationFuzzy
	translationEmpty
	translationPartial
	translationComplete
	translationUnknown // outside the five-state matrix
)

type translationEvidence struct {
	line          int
	plural, fuzzy bool
	forms         []string // validated, consecutive explicit indices for plural messages
	problem       string
}

type translationCatalog struct {
	index        messageIndex
	evidence     map[messageKey]translationEvidence
	count        string
	distribution pluralDistribution
	header       []string
}

type literalSource struct {
	context, id, plural string
}

func (idx *messageIndex) recordLiteral(e decodedPoEntry) (messageKey, string) {
	k := declarationKey("", e)
	return idx.recordSource(k)
}

func (idx *messageIndex) recordSource(k FormatFindingKey) (messageKey, string) {
	// poEscape preserves existing escape sequences. Quote decoded
	// backslashes first so literal backslash-n stays distinct from LF.
	escape := func(value string) string {
		return poEscape(strings.ReplaceAll(value, `\`, `\\`))
	}
	key := messageKey{k.HasContext, escape(k.Context), escape(k.MsgID)}
	plural := escape(k.MsgIDPlural)
	if strings.Contains(k.Context, "\\") || strings.Contains(k.MsgID, "\\") || strings.Contains(k.MsgIDPlural, "\\") {
		if idx.literals == nil {
			idx.literals = make(map[messageKey]literalSource)
		}
		idx.literals[key] = literalSource{k.Context, k.MsgID, k.MsgIDPlural}
	}
	return key, plural
}

func newTranslationCatalog(idx messageIndex, entries []decodedPoEntry) (*translationCatalog, error) {
	c := &translationCatalog{index: idx, evidence: make(map[messageKey]translationEvidence, len(idx.entries))}
	var declarations int
	for _, e := range entries {
		if e.Obsolete || !e.HasID {
			continue
		}
		if e.Header != nil {
			c.header = append(c.header, strings.Join(e.Header, "\n"))
			for _, line := range e.Header {
				name, value, ok := strings.Cut(line, ":")
				if !ok || !strings.EqualFold(name, "Plural-Forms") {
					continue
				}
				declarations++
				fields := strings.TrimPrefix(strings.TrimSpace(value), "Plural-Forms:")
				c.count = pluralDecimal(pluralField(fields, "nplurals="))
				if declarations != 1 || c.count == "0" || strings.Count(fields, "plural=") != 1 || strings.Count(fields, "nplurals=") != 1 {
					c.count = ""
					c.distribution = pluralDistribution{}
					continue
				}
				c.distribution = checkPluralFormula(pluralField(fields, "plural="), c.count, FormatFindingKey{}, nil, &FormatFindings{})
			}
			continue
		}
		if e.DecodeErr != nil {
			continue
		}
		// The strict index stores canonical PO escapes. Keep decoded
		// translations for comparisons, escaping only the lookup fields.
		key, plural := c.index.recordLiteral(e)
		source, _, ok := idx.lookup(key)
		if !ok {
			continue
		}
		if prev, dup := c.evidence[key]; dup {
			return nil, fmt.Errorf("duplicate message at lines %d and %d", prev.line, e.FirstLine)
		}
		v := translationEvidence{plural: e.HasPlural, fuzzy: source.Fuzzy}
		for _, field := range e.Fields {
			switch field.Kind {
			case poLineMsgid:
				v.line = field.FirstLine
			case poLineMsgstr, poLineMsgstrN:
				if e.HasPlural && (field.Kind != poLineMsgstrN || pluralDecimal(field.Index) != strconv.Itoa(len(v.forms))) ||
					!e.HasPlural && (field.Kind != poLineMsgstr || len(v.forms) > 0) {
					v.problem = "invalid translation index"
				}
				v.forms = append(v.forms, field.Value)
			}
		}
		if len(v.forms) == 0 || plural != source.MsgIDPlural {
			v.problem = "unverified translation fields"
		}
		c.evidence[key] = v
	}
	return c, nil
}

func (c *translationCatalog) state(t GettextEntry) (translationState, translationEvidence) {
	key := identity(t)
	e, _, ok := c.index.lookup(key)
	v, decoded := c.evidence[key]
	if !ok || e.MsgIDPlural != t.MsgIDPlural || decoded && v.plural != (t.MsgIDPlural != "") {
		return translationMissing, translationEvidence{}
	}
	if !decoded {
		return translationUnknown, translationEvidence{line: e.EntryLocation, problem: "cannot decode message"}
	}
	if v.problem != "" {
		return translationUnknown, v
	}
	if v.fuzzy {
		return translationFuzzy, v
	}
	if v.plural && c.count != strconv.Itoa(len(v.forms)) {
		v.problem = "unverified plural form count"
		return translationUnknown, v
	}
	nonempty := 0
	for _, value := range v.forms {
		if value != "" {
			nonempty++
		}
	}
	switch nonempty {
	case 0:
		return translationEmpty, v
	case len(v.forms):
		return translationComplete, v
	default:
		return translationPartial, v
	}
}
