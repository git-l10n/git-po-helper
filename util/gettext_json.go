// Package util provides gettext JSON format support for PO entry selection (msg-select --json).
package util

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"

	log "github.com/sirupsen/logrus"
	"github.com/tidwall/gjson"
)

// GettextJSON is the top-level structure for msg-select --json output.
type GettextJSON struct {
	HeaderComment string         `json:"header_comment"`
	HeaderMeta    string         `json:"header_meta"`
	Entries       []GettextEntry `json:"entries"`
}

// poEscape encodes a string for PO quoted output. Value is in PO format (e.g. \n, \t
// stored as backslash+char). Valid PO escape sequences (\n, \t, \r, \", \\) are
// output as-is; standalone backslash and raw quote are escaped.
func poEscape(s string) string {
	var b strings.Builder
	b.Grow(len(s) * 2)
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '\\':
			if i+1 < len(s) {
				switch s[i+1] {
				case 'n', 't', 'r', '"', '\\':
					b.WriteByte('\\')
					b.WriteByte(s[i+1])
					i++
					continue
				}
			}
			b.WriteString(`\\`)
		case '"':
			b.WriteString(`\"`)
		case '\n':
			b.WriteString(`\n`)
		case '\t':
			b.WriteString(`\t`)
		case '\r':
			b.WriteString(`\r`)
		default:
			b.WriteByte(s[i])
		}
	}
	return b.String()
}

// SplitHeader splits header lines into header_comment and header_meta (uses BuildHeaderEntryFromLines).
func SplitHeader(header []string) (headerComment, headerMeta string, err error) {
	he := BuildHeaderEntryFromLines(header)
	if len(he.Comments) > 0 {
		headerComment = strings.Join(he.Comments, "\n") + "\n"
	}
	headerMeta = he.MsgStrSingle()
	return headerComment, headerMeta, nil
}

// GettextJSONFromGettextPO builds GettextJSON from GettextPO (strips fuzzy from comments).
func GettextJSONFromGettextPO(po *GettextPO) *GettextJSON {
	if po == nil {
		return &GettextJSON{Entries: []GettextEntry{}}
	}
	headerComment := strings.Join(po.HeaderEntry.Comments, "\n")
	if len(po.HeaderEntry.Comments) > 0 {
		headerComment += "\n"
	}
	headerMeta := po.HeaderEntry.MsgStrSingle()
	entriesForJSON := make([]GettextEntry, 0, len(po.Entries))
	for _, e := range po.Entries {
		ent := e
		ent.Comments = nil
		for _, c := range e.Comments {
			if stripped := StripFuzzyFromCommentLine(c); stripped != "" {
				ent.Comments = append(ent.Comments, stripped)
			}
		}
		if ent.Comments == nil {
			ent.Comments = []string{}
		}
		entriesForJSON = append(entriesForJSON, ent)
	}
	return &GettextJSON{
		HeaderComment: headerComment,
		HeaderMeta:    headerMeta,
		Entries:       entriesForJSON,
	}
}

// GettextPOFromGettextJSON builds GettextPO from GettextJSON.
func GettextPOFromGettextJSON(j *GettextJSON) *GettextPO {
	if j == nil {
		return &GettextPO{Entries: []GettextEntry{}}
	}
	var commentLines []string
	if j.HeaderComment != "" {
		commentLines = strings.Split(strings.TrimSuffix(j.HeaderComment, "\n"), "\n")
	}
	headerEntry := GettextEntry{
		Comments: commentLines,
		MsgStr:   []string{j.HeaderMeta},
	}
	entriesCopy := make([]GettextEntry, len(j.Entries))
	copy(entriesCopy, j.Entries)
	return &GettextPO{HeaderEntry: headerEntry, Entries: entriesCopy}
}

// GettextEntriesWithRawLines converts GettextEntry slice to []*GettextEntry for BuildPoContent.
// BuildPoContent generates PO from fields via writeGettextEntryToPO; this just returns pointers.
func GettextEntriesWithRawLines(entries []GettextEntry) []*GettextEntry {
	out := make([]*GettextEntry, 0, len(entries))
	for i := range entries {
		out = append(out, &entries[i])
	}
	return out
}

// BuildGettextJSON builds the JSON object from header comment, header meta, and selected entries,
// and writes it to w. Entries should already be range-selected (e.g. from MsgSelect flow).
// When entries is empty, writes nothing (empty output file).
func BuildGettextJSON(headerComment, headerMeta string, entries []*GettextEntry, w io.Writer) error {
	if len(entries) == 0 {
		return nil
	}
	entriesForJSON := make([]GettextEntry, 0, len(entries))
	for _, e := range entries {
		ent := *e
		ent.Comments = nil
		for _, c := range e.Comments {
			if stripped := StripFuzzyFromCommentLine(c); stripped != "" {
				ent.Comments = append(ent.Comments, stripped)
			}
		}
		if ent.Comments == nil {
			ent.Comments = []string{}
		}
		entriesForJSON = append(entriesForJSON, ent)
	}
	return WriteGettextJSONToJSON(&GettextJSON{
		HeaderComment: headerComment,
		HeaderMeta:    headerMeta,
		Entries:       entriesForJSON,
	}, w)
}

// WriteGettextJSONToJSON writes a GettextJSON value as JSON to w (same schema as --json output).
// When indent is true (default), outputs formatted JSON with 2-space indentation for consistency.
func WriteGettextJSONToJSON(j *GettextJSON, w io.Writer, indent ...bool) error {
	if j == nil {
		j = &GettextJSON{}
	}
	doIndent := true
	if len(indent) > 0 {
		doIndent = indent[0]
	}
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	if doIndent {
		enc.SetIndent("", "  ")
	}
	if err := enc.Encode(j); err != nil {
		return fmt.Errorf("encode gettext JSON: %w", err)
	}
	return nil
}

// parseGettextJSONWithGjson parses gettext JSON using gjson, which can tolerate
// some malformed LLM output (e.g. missing colons). Returns nil if parsing fails.
func parseGettextJSONWithGjson(data []byte, err error) *GettextJSON {
	log.Warnf("fall back to gjson to fix gettext JSON: %v", err)
	headerComment := gjson.GetBytes(data, "header_comment").String()
	headerMeta := gjson.GetBytes(data, "header_meta").String()
	entriesResult := gjson.GetBytes(data, "entries")
	if !entriesResult.Exists() {
		return &GettextJSON{
			HeaderComment: headerComment,
			HeaderMeta:    headerMeta,
			Entries:       []GettextEntry{},
		}
	}
	var entries []GettextEntry
	for _, r := range entriesResult.Array() {
		ent := GettextEntry{
			MsgID:    r.Get("msgid").String(),
			Fuzzy:    r.Get("fuzzy").Bool(),
			Obsolete: r.Get("obsolete").Bool(),
			Comments: []string{},
		}
		if r.Get("msgctxt").Exists() {
			s := r.Get("msgctxt").String()
			ent.MsgCtxt = &s
		}
		if r.Get("msgid_plural").Exists() {
			ent.MsgIDPlural = r.Get("msgid_plural").String()
		}
		if r.Get("msgstr").Exists() {
			if r.Get("msgstr").IsArray() {
				arr := r.Get("msgstr").Array()
				ent.MsgStr = make([]string, len(arr))
				for i, v := range arr {
					ent.MsgStr[i] = v.String()
				}
			} else {
				// LLM may emit singular msgstr as string; normalize to one-element slice
				ent.MsgStr = []string{r.Get("msgstr").String()}
			}
		}
		if arr := r.Get("comments").Array(); len(arr) > 0 {
			ent.Comments = make([]string, len(arr))
			for i, v := range arr {
				ent.Comments[i] = v.String()
			}
		}
		if r.Get("msgctxt_previous").Exists() {
			s := jsonDecodedToPoFormat(r.Get("msgctxt_previous").String())
			ent.Comments = append(ent.Comments, "#~| msgctxt \""+poEscape(s)+"\"\n")
		}
		if r.Get("msgid_previous").Exists() {
			s := jsonDecodedToPoFormat(r.Get("msgid_previous").String())
			ent.Comments = append(ent.Comments, "#~| msgid \""+poEscape(s)+"\"\n")
		}
		entries = append(entries, ent)
	}
	return &GettextJSON{
		HeaderComment: headerComment,
		HeaderMeta:    headerMeta,
		Entries:       entries,
	}
}

// ParseGettextJSON decodes gettext JSON from r into GettextJSON.
// The reader is read in full, then parsed via ParseGettextJSONBytes so that
// the same repair path applies (PrepareJSONForParse, gjson fallback) as for
// file/bytes input. Converts JSON-decoded strings to PO format afterward.
func ParseGettextJSON(r io.Reader) (*GettextJSON, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return nil, fmt.Errorf("read gettext JSON: %w", err)
	}
	return ParseGettextJSONBytes(data)
}

// convertGettextJSONToPoFormat converts JSON-decoded strings (newline, tab) to PO format
// for header_meta, msgid/msgid_plural/msgid_previous, msgctxt, msgstr forms, and comment lines.
func convertGettextJSONToPoFormat(j *GettextJSON) {
	if j == nil {
		return
	}
	// HeaderComment uses newline as line separator; keep as-is.
	j.HeaderMeta = jsonDecodedToPoFormat(j.HeaderMeta)
	for i := range j.Entries {
		e := &j.Entries[i]
		e.MsgID = jsonDecodedToPoFormat(e.MsgID)
		e.MsgIDPlural = jsonDecodedToPoFormat(e.MsgIDPlural)
		if e.MsgCtxt != nil {
			s := jsonDecodedToPoFormat(*e.MsgCtxt)
			e.MsgCtxt = &s
		}
		for k := range e.MsgStr {
			e.MsgStr[k] = jsonDecodedToPoFormat(e.MsgStr[k])
		}
		for k := range e.Comments {
			e.Comments[k] = jsonDecodedToPoFormat(e.Comments[k])
		}
	}
}

// ParseGettextJSONBytes decodes gettext JSON from data.
// Uses PrepareJSONForParse and gjson fallback for malformed LLM-generated JSON.
// Empty or whitespace-only data yields an empty GettextJSON (no error) so msg-select
// and msg-cat do not fail on empty JSON input files.
func ParseGettextJSONBytes(data []byte) (*GettextJSON, error) {
	if len(bytes.TrimSpace(data)) == 0 {
		return &GettextJSON{Entries: []GettextEntry{}}, nil
	}
	var out GettextJSON
	if err := json.Unmarshal(data, &out); err != nil {
		prepared := PrepareJSONForParse(data, err)
		if err2 := json.Unmarshal(prepared, &out); err2 != nil {
			if parsed := parseGettextJSONWithGjson(prepared, err2); parsed != nil {
				convertGettextJSONToPoFormat(parsed)
				return parsed, nil
			}
			return nil, fmt.Errorf("decode gettext JSON: %w", err)
		}
	}
	if out.Entries == nil {
		out.Entries = []GettextEntry{}
	}
	convertGettextJSONToPoFormat(&out)
	return &out, nil
}

// ParseGettextJSONBytesForCompare parses gettext JSON with repair attempts (same as ParseGettextJSONBytes).
// When all repair attempts fail, returns FormatGettextJSONParseError for LLM-assisted file repair.
func ParseGettextJSONBytesForCompare(data []byte, path string) (*GettextJSON, error) {
	j, err := ParseGettextJSONBytes(data)
	if err != nil {
		return nil, FormatGettextJSONParseError(data, path, err)
	}
	return j, nil
}

// FormatGettextJSONParseError formats a parse error with path and content snippet for LLM repair.
// Used when JSON repair (BOM removal, markdown extraction, gjson fallback) all fail.
func FormatGettextJSONParseError(data []byte, path string, parseErr error) error {
	const snippetLen = 800
	snippet := string(data)
	if len(snippet) > snippetLen {
		snippet = snippet[:snippetLen] + "\n... (truncated, total " + strconv.Itoa(len(data)) + " bytes)"
	}
	return fmt.Errorf(`failed to parse gettext JSON file: %s

Parse error: %v

Repair attempts (BOM removal, markdown code block extraction, gjson fallback) all failed.
The file may have:
- Invalid JSON syntax (missing commas, brackets, quotes, trailing commas)
- Truncated or malformed content
- Incorrect gettext schema

Expected schema:
  {"header_comment":"","header_meta":"","entries":[{"msgid":"...","msgstr":["..."],"fuzzy":false,...}]}

Content snippet (first %d bytes):
---
%s
---

Please fix the JSON file to conform to the gettext JSON schema`, path, parseErr, snippetLen, snippet)
}

// EntryRangeForJSON applies the same range semantics as ParseEntryRange to a JSON entries slice.
// maxEntry is len(entries). Returns indices in ascending order (1-based content indices).
func EntryRangeForJSON(spec string, maxEntry int) ([]int, error) {
	return ParseEntryRange(spec, maxEntry)
}

// entryKey returns a key for deduplication: same key means same logical entry (msgctxt + msgid + msgid_plural).
func entryKey(e GettextEntry) string {
	ctxt := ""
	if e.MsgCtxt != nil {
		ctxt = *e.MsgCtxt
	}
	if e.MsgIDPlural != "" {
		return ctxt + "\x00" + e.MsgID + "\x00" + e.MsgIDPlural
	}
	return ctxt + "\x00" + e.MsgID + "\x00"
}

// MergeGettextJSON merges multiple GettextJSON sources. Header is taken from the first source.
// For entries, the first occurrence of each msgid (and msgid_plural for plurals) wins by file order.
func MergeGettextJSON(sources []*GettextJSON) *GettextJSON {
	if len(sources) == 0 {
		return &GettextJSON{}
	}
	seen := make(map[string]bool)
	var merged []GettextEntry
	for _, j := range sources {
		if j == nil {
			continue
		}
		for _, e := range j.Entries {
			k := entryKey(e)
			if seen[k] {
				continue
			}
			seen[k] = true
			merged = append(merged, e)
		}
	}
	return &GettextJSON{
		HeaderComment: sources[0].HeaderComment,
		HeaderMeta:    sources[0].HeaderMeta,
		Entries:       merged,
	}
}

// ClearFuzzyTagFromGettextJSON clears only the fuzzy marker from all entries.
// Sets entry.Fuzzy = false and strips "fuzzy" from #, flag lines in Comments.
// Translation content (msgstr array) is preserved.
func ClearFuzzyTagFromGettextJSON(j *GettextJSON) {
	if j == nil {
		return
	}
	for i := range j.Entries {
		j.Entries[i].Fuzzy = false
		var newComments []string
		for _, c := range j.Entries[i].Comments {
			trimmed := strings.TrimSpace(c)
			if strings.HasPrefix(trimmed, "#,") {
				stripped := StripFuzzyFromFlagLine(c)
				if stripped != "" {
					newComments = append(newComments, stripped+"\n")
				}
			} else {
				newComments = append(newComments, c)
			}
		}
		j.Entries[i].Comments = newComments
	}
}

// ClearFuzzyFromGettextJSON clears the fuzzy marker and empties translation
// msgstr for entries that were fuzzy. msgid and msgid_plural
// are preserved. Non-fuzzy entries are unchanged.
func ClearFuzzyFromGettextJSON(j *GettextJSON) {
	if j == nil {
		return
	}
	for i := range j.Entries {
		wasFuzzy := j.Entries[i].Fuzzy
		j.Entries[i].Fuzzy = false
		var newComments []string
		for _, c := range j.Entries[i].Comments {
			trimmed := strings.TrimSpace(c)
			if strings.HasPrefix(trimmed, "#,") {
				stripped := StripFuzzyFromFlagLine(c)
				if stripped != "" {
					newComments = append(newComments, stripped+"\n")
				}
			} else {
				newComments = append(newComments, c)
			}
		}
		j.Entries[i].Comments = newComments
		if wasFuzzy {
			for k := range j.Entries[i].MsgStr {
				j.Entries[i].MsgStr[k] = ""
			}
		}
	}
}

// LoadFileToGettextJSON loads file data (PO, POT, or gettext JSON) into GettextJSON.
// Format is detected by content (starts with '{' after trim). Used by ReadFileToGettextJSON,
// stat, and compare. For JSON parse failure, returns FormatGettextJSONParseError.
// Empty or whitespace-only file yields empty GettextJSON (msg-select/msg-cat safe).
func LoadFileToGettextJSON(data []byte, path string) (*GettextJSON, error) {
	trimmed := bytes.TrimLeft(data, " \t\r\n")
	if len(trimmed) == 0 {
		return &GettextJSON{Entries: []GettextEntry{}}, nil
	}
	if trimmed[0] == '{' {
		return ParseGettextJSONBytesForCompare(data, path)
	}
	// PO/POT
	po, err := ParsePoEntries(data)
	if err != nil {
		return nil, fmt.Errorf("parse PO %s: %w", path, err)
	}
	return GettextJSONFromGettextPO(po), nil
}

// GettextJSONFromEntries builds GettextJSON from header and entries (strips fuzzy from comments).
func GettextJSONFromEntries(headerComment, headerMeta string, entries []*GettextEntry) *GettextJSON {
	entriesForJSON := make([]GettextEntry, 0, len(entries))
	for _, e := range entries {
		ent := *e
		ent.Comments = nil
		for _, c := range e.Comments {
			if stripped := StripFuzzyFromCommentLine(c); stripped != "" {
				ent.Comments = append(ent.Comments, stripped)
			}
		}
		if ent.Comments == nil {
			ent.Comments = []string{}
		}
		entriesForJSON = append(entriesForJSON, ent)
	}
	return &GettextJSON{
		HeaderComment: headerComment,
		HeaderMeta:    headerMeta,
		Entries:       entriesForJSON,
	}
}

// ReadFileToGettextJSON reads a single file (PO, POT, or gettext JSON) and returns GettextJSON.
// Format is detected by content (starts with '{' after whitespace).
func ReadFileToGettextJSON(path string) (*GettextJSON, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", path, err)
	}
	return LoadFileToGettextJSON(data, path)
}

// MsgSelectFromFile implements the 3-step flow: Load → Filter → Save.
// 1. Load: reads PO or JSON file into GettextJSON (format auto-detected).
// 2. Filter: applies EntryStateFilter and range spec to the loaded data.
// 3. Save: writes filtered result as JSON (useJSON) or PO (noHeader for PO output).
// If filter is nil, DefaultFilter() is used. When no content entries match, nothing is
// written (empty file for both JSON and PO output).
// inputWasPO: when true, PO output matches MsgSelect format (trailing newline after last entry); when false, matches WriteGettextJSONToPO format.
// unsetFuzzy: remove fuzzy marker from entries, keep translations. clearFuzzy: remove fuzzy marker and clear msgstr for fuzzy entries.
func MsgSelectFromFile(path, rangeSpec string, w io.Writer, useJSON, noHeader, inputWasPO bool, unsetFuzzy, clearFuzzy bool, filter *EntryStateFilter) error {
	// Step 1: Load from PO or JSON
	j, err := ReadFileToGettextJSON(path)
	if err != nil {
		return err
	}
	// Step 2: Filter by state and range
	f := DefaultFilter()
	if filter != nil {
		f = *filter
	}
	filtered := FilterGettextEntries(j.Entries, f)
	maxEntry := len(filtered)
	indices, err := ParseEntryRange(rangeSpec, maxEntry)
	if err != nil {
		return fmt.Errorf("invalid range %q: %w", rangeSpec, err)
	}
	var selected []GettextEntry
	for _, idx := range indices {
		if idx > 0 && idx <= len(filtered) {
			selected = append(selected, filtered[idx-1])
		}
	}
	out := &GettextJSON{
		HeaderComment: j.HeaderComment,
		HeaderMeta:    j.HeaderMeta,
		Entries:       selected,
	}
	if unsetFuzzy {
		ClearFuzzyTagFromGettextJSON(out)
	}
	if clearFuzzy {
		ClearFuzzyFromGettextJSON(out)
	}
	// Step 3: Save in requested format
	if len(selected) == 0 {
		return nil // No content entries: write nothing (empty output file)
	}
	if useJSON {
		return WriteGettextJSONToJSON(out, w)
	}
	return WriteGettextJSONToPO(out, w, noHeader, inputWasPO)
}

// SelectGettextJSONFromFile reads a gettext JSON file, applies state filter and range.
// If filter is nil, DefaultFilter() is used. Range applies to the filtered list.
func SelectGettextJSONFromFile(jsonFile, rangeSpec string, w io.Writer, useJSON bool, filter *EntryStateFilter) error {
	data, err := os.ReadFile(jsonFile)
	if err != nil {
		return fmt.Errorf("failed to read %s: %w", jsonFile, err)
	}
	j, err := ParseGettextJSONBytes(data)
	if err != nil {
		return fmt.Errorf("failed to parse JSON %s: %w", jsonFile, err)
	}
	f := DefaultFilter()
	if filter != nil {
		f = *filter
	}
	filtered := FilterGettextEntries(j.Entries, f)
	maxEntry := len(filtered)
	indices, err := EntryRangeForJSON(rangeSpec, maxEntry)
	if err != nil {
		return fmt.Errorf("invalid range %q: %w", rangeSpec, err)
	}
	var selected []GettextEntry
	for _, idx := range indices {
		if idx > 0 && idx <= len(filtered) {
			selected = append(selected, filtered[idx-1])
		}
	}
	out := &GettextJSON{
		HeaderComment: j.HeaderComment,
		HeaderMeta:    j.HeaderMeta,
		Entries:       selected,
	}
	if len(selected) == 0 {
		return nil // No content entries: write nothing (empty output file)
	}
	if useJSON {
		enc := json.NewEncoder(w)
		enc.SetEscapeHTML(false)
		if err := enc.Encode(out); err != nil {
			return fmt.Errorf("encode JSON: %w", err)
		}
		return nil
	}
	return WriteGettextJSONToPO(out, w, false, false)
}

// GettextJSONToPoBytes converts GettextJSON to PO format bytes.
func GettextJSONToPoBytes(j *GettextJSON, noHeader bool) ([]byte, error) {
	var buf bytes.Buffer
	if err := WriteGettextJSONToPO(j, &buf, noHeader, false); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// WriteGettextJSONToPO writes the GettextJSON object as valid PO content to w.
// If noHeader is true, the header block is omitted (only content entries are written).
// If addTrailingNewline is true, adds newline after last entry (matches MsgSelect format).
// Header comment is written as raw lines (split on newline); header meta is written
// as msgid "" / msgstr "" with PO-escaped continuation lines. Each entry is written
// with comments, msgid/msgstr (multi-line with PO escaping when needed), and #, fuzzy if set.
func WriteGettextJSONToPO(j *GettextJSON, w io.Writer, noHeader, addTrailingNewline bool) error {
	if j == nil {
		return nil
	}
	if noHeader {
		// Write only content entries, no header block
		for ei, entry := range j.Entries {
			if err := writeGettextEntryToPO(w, entry); err != nil {
				return err
			}
			if ei < len(j.Entries)-1 || addTrailingNewline {
				if _, err := io.WriteString(w, "\n"); err != nil {
					return err
				}
			}
		}
		return nil
	}
	// Header comment: lines above first msgid ""
	if j.HeaderComment != "" {
		lines := strings.Split(strings.TrimSuffix(j.HeaderComment, "\n"), "\n")
		for _, line := range lines {
			if _, err := io.WriteString(w, line); err != nil {
				return err
			}
			if !strings.HasSuffix(line, "\n") {
				if _, err := io.WriteString(w, "\n"); err != nil {
					return err
				}
			}
		}
	}
	// Header block: msgid "" and msgstr "" with continuation lines
	if _, err := io.WriteString(w, "msgid \"\"\n"); err != nil {
		return err
	}
	if _, err := io.WriteString(w, "msgstr \"\"\n"); err != nil {
		return err
	}
	if j.HeaderMeta != "" {
		parts := strings.Split(j.HeaderMeta, "\\n")
		for i, part := range parts {
			if i < len(parts)-1 {
				if _, err := io.WriteString(w, "\""+poEscape(part)+"\\n\"\n"); err != nil {
					return err
				}
			} else if part != "" {
				if _, err := io.WriteString(w, "\""+poEscape(part)+"\"\n"); err != nil {
					return err
				}
			}
		}
	}
	if len(j.Entries) > 0 || j.HeaderComment != "" || j.HeaderMeta != "" {
		if _, err := io.WriteString(w, "\n"); err != nil {
			return err
		}
	}
	for ei, entry := range j.Entries {
		wroteFuzzyFlag := false
		commentPrefix := ""
		if entry.Obsolete {
			commentPrefix = "#~ "
		}
		for _, c := range entry.Comments {
			trimmed := strings.TrimSpace(c)
			prefix := commentPrefix
			if prefix != "" && (strings.HasPrefix(trimmed, "#~| ") || strings.HasPrefix(trimmed, "#| ")) {
				prefix = ""
			}
			if strings.HasPrefix(trimmed, "#,") {
				line := MergeFuzzyIntoFlagLine(c, entry.Fuzzy)
				if entry.Fuzzy {
					wroteFuzzyFlag = true
				}
				if _, err := io.WriteString(w, prefix+line+"\n"); err != nil {
					return err
				}
			} else if strings.HasPrefix(trimmed, "#~| ") || strings.HasPrefix(trimmed, "#| ") {
				linePrefix := "#| "
				if strings.HasPrefix(trimmed, "#~| ") {
					linePrefix = "#~| "
				}
				rest := trimmed[len(linePrefix):]
				if err := writePreviousLineToPO(w, linePrefix, rest); err != nil {
					return err
				}
			} else {
				if _, err := io.WriteString(w, prefix+c); err != nil {
					return err
				}
				if !strings.HasSuffix(c, "\n") {
					if _, err := io.WriteString(w, "\n"); err != nil {
						return err
					}
				}
			}
		}
		if entry.Fuzzy && !wroteFuzzyFlag {
			if _, err := io.WriteString(w, "#, fuzzy\n"); err != nil {
				return err
			}
		}
		prefix := ""
		if entry.Obsolete {
			prefix = "#~ "
		}
		if entry.MsgCtxt != nil {
			if err := writePoStringWithPrefix(w, prefix, "msgctxt", *entry.MsgCtxt); err != nil {
				return err
			}
		}
		if err := writePoStringWithPrefix(w, prefix, "msgid", entry.MsgID); err != nil {
			return err
		}
		if entry.MsgIDPlural != "" {
			if err := writePoStringWithPrefix(w, prefix, "msgid_plural", entry.MsgIDPlural); err != nil {
				return err
			}
		}
		if len(entry.MsgStr) > 1 || (entry.MsgIDPlural != "" && len(entry.MsgStr) > 0) {
			for i, s := range entry.MsgStr {
				if err := writePoStringWithPrefix(w, prefix, "msgstr["+strconv.Itoa(i)+"]", s); err != nil {
					return err
				}
			}
		} else if len(entry.MsgStr) == 1 {
			if err := writePoStringWithPrefix(w, prefix, "msgstr", entry.MsgStr[0]); err != nil {
				return err
			}
		} else {
			if err := writePoStringWithPrefix(w, prefix, "msgstr", ""); err != nil {
				return err
			}
		}
		if ei < len(j.Entries)-1 {
			if _, err := io.WriteString(w, "\n"); err != nil {
				return err
			}
		}
	}
	if addTrailingNewline && len(j.Entries) > 0 {
		if _, err := io.WriteString(w, "\n"); err != nil {
			return err
		}
	}
	return nil
}

// writePreviousLineToPO parses a #| or #~| line rest (e.g. "msgid \"val\"" or "msgctxt \"val\"")
// and writes it with proper poEscape so JSON roundtrip produces valid PO.
// Handles multi-line format: "msgid \"\"" followed by continuation "\"line\"".
func writePreviousLineToPO(w io.Writer, linePrefix, rest string) error {
	rest = strings.TrimSpace(rest)
	for _, kw := range []string{"msgctxt", "msgid_plural", "msgid"} {
		prefix := kw + " "
		if !strings.HasPrefix(rest, prefix) {
			continue
		}
		quoted := strings.TrimSpace(rest[len(prefix):])
		value := strDeQuote(quoted)
		value = poUnescape(value)
		// After poUnescape, value may still be wrapped in quotes (from JSON "\"val\"")
		value = strDeQuote(value)
		out := linePrefix + kw + " \"" + poEscape(value) + "\"\n"
		_, err := io.WriteString(w, out)
		return err
	}
	// Continuation line (multi-line #| msgid "" / #| msgctxt ""): rest is "value" or \"value\".
	// jsonDecodedToPoFormat may have turned " into \", so we must parse and re-output.
	if len(rest) >= 2 && (rest[0] == '"' || (rest[0] == '\\' && len(rest) >= 3 && rest[1] == '"')) {
		value := strDeQuote(poUnescape(rest))
		_, err := io.WriteString(w, linePrefix+"\""+poEscape(value)+"\"\n")
		return err
	}
	// Unknown format: write as-is
	_, err := io.WriteString(w, linePrefix+rest+"\n")
	return err
}

// writeGettextEntryToPO writes a single GettextEntry as PO content (used by noHeader path).
func writeGettextEntryToPO(w io.Writer, entry GettextEntry) error {
	wroteFuzzyFlag := false
	commentPrefix := ""
	if entry.Obsolete {
		commentPrefix = "#~ " // gettext-json-format 7.2 Option A: prepend #~ to comment lines when emitting obsolete entries
	}
	for _, c := range entry.Comments {
		trimmed := strings.TrimSpace(c)
		prefix := commentPrefix
		if prefix != "" && (strings.HasPrefix(trimmed, "#~| ") || strings.HasPrefix(trimmed, "#| ")) {
			prefix = "" // #~| and #| lines already have their prefix
		}
		if strings.HasPrefix(trimmed, "#,") {
			line := MergeFuzzyIntoFlagLine(c, entry.Fuzzy)
			if entry.Fuzzy {
				wroteFuzzyFlag = true
			}
			if _, err := io.WriteString(w, prefix+line+"\n"); err != nil {
				return err
			}
		} else if strings.HasPrefix(trimmed, "#~| ") || strings.HasPrefix(trimmed, "#| ") {
			// #| and #~| lines: parse and re-output with proper poEscape so JSON roundtrip
			// (which may store values with JSON escaping) produces valid PO.
			linePrefix := "#| "
			if strings.HasPrefix(trimmed, "#~| ") {
				linePrefix = "#~| "
			}
			rest := trimmed[len(linePrefix):]
			if err := writePreviousLineToPO(w, linePrefix, rest); err != nil {
				return err
			}
		} else {
			if _, err := io.WriteString(w, prefix+c); err != nil {
				return err
			}
			if !strings.HasSuffix(c, "\n") {
				if _, err := io.WriteString(w, "\n"); err != nil {
					return err
				}
			}
		}
	}
	if entry.Fuzzy && !wroteFuzzyFlag {
		if _, err := io.WriteString(w, "#, fuzzy\n"); err != nil {
			return err
		}
	}
	prefix := ""
	if entry.Obsolete {
		prefix = "#~ "
	}
	if entry.MsgCtxt != nil {
		if err := writePoStringWithPrefix(w, prefix, "msgctxt", *entry.MsgCtxt); err != nil {
			return err
		}
	}
	if err := writePoStringWithPrefix(w, prefix, "msgid", entry.MsgID); err != nil {
		return err
	}
	if entry.MsgIDPlural != "" {
		if err := writePoStringWithPrefix(w, prefix, "msgid_plural", entry.MsgIDPlural); err != nil {
			return err
		}
	}
	if len(entry.MsgStr) > 1 || (entry.MsgIDPlural != "" && len(entry.MsgStr) > 0) {
		for i, s := range entry.MsgStr {
			if err := writePoStringWithPrefix(w, prefix, "msgstr["+strconv.Itoa(i)+"]", s); err != nil {
				return err
			}
		}
	} else if len(entry.MsgStr) == 1 {
		if err := writePoStringWithPrefix(w, prefix, "msgstr", entry.MsgStr[0]); err != nil {
			return err
		}
	} else {
		if err := writePoStringWithPrefix(w, prefix, "msgstr", ""); err != nil {
			return err
		}
	}
	return nil
}

// writePoStringWithPrefix writes a keyword and value with optional prefix (e.g. "#~ " for obsolete).
// Value is in PO format; multi-line uses literal \n (backslash+n) as separator.
func writePoStringWithPrefix(w io.Writer, prefix, keyword, value string) error {
	// Consume escape pairs so a literal backslash before n stays intact.
	var parts []string
	start := 0
	for i := 0; i+1 < len(value); i++ {
		if value[i] != '\\' {
			continue
		}
		if value[i+1] == 'n' {
			parts = append(parts, value[start:i])
			start = i + 2
		}
		i++
	}
	parts = append(parts, value[start:])
	if len(parts) == 1 {
		_, err := io.WriteString(w, prefix+keyword+" \""+poEscape(value)+"\"\n")
		return err
	}
	if _, err := io.WriteString(w, prefix+keyword+" \"\"\n"); err != nil {
		return err
	}
	for i, p := range parts {
		if i < len(parts)-1 {
			if _, err := io.WriteString(w, prefix+"\""+poEscape(p)+"\\n\"\n"); err != nil {
				return err
			}
		} else if p != "" {
			if _, err := io.WriteString(w, prefix+"\""+poEscape(p)+"\"\n"); err != nil {
				return err
			}
		}
	}
	return nil
}
