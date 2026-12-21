package util

import (
	"bytes"
	"fmt"
	"os/exec"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/git-l10n/git-po-helper/flag"
	"github.com/mattn/go-runewidth"
	log "github.com/sirupsen/logrus"
	"golang.org/x/text/encoding"
	"golang.org/x/text/encoding/htmlindex"
	"golang.org/x/text/encoding/ianaindex"
)

// commitMsgRunewidth applies the Git 72-column rule using non-East-Asian cell
// widths so results do not depend on the builder's locale (RUNEWIDTH_EASTASIAN
// / CJK locale would otherwise count ambiguous punctuation as width 2).
var commitMsgRunewidth = &runewidth.Condition{
	EastAsianWidth:     false,
	StrictEmojiNeutral: true,
}

// commitMsgDisplayWidth returns the visual width of s for commit-message
// limits, not len(s) in bytes. Uses a fixed width condition so UTF-8
// punctuation such as U+201C counts as one column regardless of locale.
func commitMsgDisplayWidth(s string) int {
	return commitMsgRunewidth.StringWidth(s)
}

func getDuration(s int64) string {
	seconds := fmt.Sprintf("%ds", s)
	d, err := time.ParseDuration(seconds)
	if err != nil {
		log.Errorf("fail to parse duration: %s: %s", seconds, err)
		return seconds
	}
	return d.String()
}

func (v *commitLog) checkCommitDate(role, date string, ts int64, oldDates *[]diagnostic) diagnostic {
	problem := diagnostic{}
	prefix := fmt.Sprintf("commit %s: bad %s date: ", v.CommitID(), role)
	// Timestamp of a commit is in UTC
	if ts < 0 {
		return diagnostic{prefix + "bad timestamp: " + date, []diagnosticDetail{
			{"Fix", []string{"Inspect the raw timestamp with git cat-file commit " + v.CommitID()}},
		}}
	}
	currentTS := time.Now().UTC().Unix()
	if ts > currentTS {
		// Allow 15 minutes' drift for github actions
		if flag.GitHubActionEvent() == "" || ts-currentTS > 900 {
			problem.Message = prefix + "date is in the future, " + getDuration(ts-currentTS) + " from now"
			problem.Details = []diagnosticDetail{
				{"Possible cause", []string{"An incorrect clock or an explicitly set date."}}, v.inspectDates(),
			}
		}
	} else if currentTS-ts > 3600*24*180 /* a half year earlier */ {
		*oldDates = append(*oldDates, diagnostic{
			Message: fmt.Sprintf("commit %s: too old commit date (%s date)", v.CommitID(), role),
			Details: []diagnosticDetail{{"Age", []string{getDuration(currentTS - ts)}}},
		})
	}
	return problem
}

func (v *commitLog) inspectDates() diagnosticDetail {
	return diagnosticDetail{"Fix", []string{"Check the clock and recorded dates.", "git show --no-patch --format=fuller " + v.CommitID()}}
}

type commitIdentity struct {
	raw, email string
	timestamp  int64 // Unix seconds, or -1 for an unparseable timestamp
}

type commitInfo struct {
	author, committer commitIdentity
	isMerge           bool
	rootPaths         string // NUL-separated paths for grouping root additions
}

var commitIdentityRE = regexp.MustCompile(`^(\S[^<>]+ <(\S+@.+\.\S+)>) ([0-9]+)( [+-][0-9]+)?$`)

func (v *commitLog) checkIdentity(role string, oldDates *[]diagnostic) (commitIdentity, diagnostic) {
	value, ok := v.Meta[role].(string)
	if !ok {
		return commitIdentity{}, diagnostic{Message: fmt.Sprintf("commit %s: cannot find %s field in commit", v.CommitID(), role)}
	}
	m := commitIdentityRE.FindStringSubmatch(value)
	if m == nil {
		return commitIdentity{}, diagnostic{
			Message: fmt.Sprintf("commit %s: bad format for %s field: %s", v.CommitID(), role, value),
			Details: []diagnosticDetail{{"Expected", []string{"Name <email> timestamp timezone"}}},
		}
	}
	id := commitIdentity{raw: m[1], email: m[2]}
	ts, err := strconv.ParseInt(m[3], 10, 64)
	if err != nil {
		ts = -1
	}
	id.timestamp = ts
	return id, v.checkCommitDate(role, m[3], ts, oldDates)
}

func (v *commitLog) checkAuthorCommitter(advice *emailAdvice, mapped *mappedIdentities) (commitInfo, bool) {
	const title = "Author and committer"
	var oldDates []diagnostic
	author, authorErr := v.checkIdentity("author", &oldDates)
	committer, committerErr := v.checkIdentity("committer", &oldDates)
	// Only parsed identities can have date errors. Keep both messages
	// but print matching guidance once, after the second date.
	if author.raw != "" && committer.raw != "" && len(authorErr.Details) > 0 &&
		reflect.DeepEqual(authorErr.Details, committerErr.Details) {
		authorErr.Details = nil
	}
	reportDiagnostics("Commit date", log.WarnLevel, reportFiltered, "", oldDates,
		diagnosticDetail{"Note", []string{"This can be expected when checking older history."}}, v.inspectDates())
	info := commitInfo{author: author, committer: committer, isMerge: v.isMergeCommit()}
	sameIdentity := author.raw == committer.raw
	if mapped != nil && author.raw != "" && committer.raw != "" {
		sameIdentity = mapped.author == mapped.committer
	}
	if !sameIdentity {
		reportDiagnostics(title, log.WarnLevel, reportAlways, "", []diagnostic{{
			Message: fmt.Sprintf("commit %s: author and committer are different", v.CommitID()),
			Details: []diagnosticDetail{
				{"Author", []string{author.raw}},
				{"Committer", []string{committer.raw}},
				{"Note", []string{"Applying patches can explain this. Verify both identities if unexpected."}},
			},
		}})
	}
	var errs []diagnostic
	if authorErr.Message != "" {
		errs = append(errs, authorErr)
	}
	if committerErr.Message != "" {
		errs = append(errs, committerErr)
	}
	return info, advice.checkIdentities(v, info, errs)
}

func abbrevMsg(line string) string {
	var (
		pos   = 0
		begin = 0
		width = len(line)
	)

	for ; pos < width; pos++ {
	inner:
		switch line[pos] {
		case ' ':
			fallthrough
		case '(':
			fallthrough
		case '"':
			break inner
		default:
			begin++
			continue
		}
		if begin > 0 && pos > 7 {
			break
		}
	}
	if pos == width {
		return line
	}
	return line[:pos] + " ..."
}

func (v *commitLog) checkSubject(workflowOnly bool) bool {
	var errs, warns []diagnostic
	defer func() {
		reportDiagnostics("Commit subject", log.WarnLevel, reportAlways, "", warns)
		reportDiagnostics("Commit subject", log.ErrorLevel, reportAlways, "", errs)
	}()
	add := func(message, fix string, example ...string) {
		details := []diagnosticDetail{{"Fix", []string{fix}}}
		if len(example) > 0 {
			details = append(details, diagnosticDetail{"Example", example})
		}
		errs = append(errs, diagnostic{"commit " + v.CommitID() + ": " + message, details})
	}
	if len(v.Msg) == 0 {
		add("do not have any commit message", "Write a subject describing the change.")
		return false
	}
	subject := v.Msg[0]
	preview := abbrevMsg(diagnosticLine(subject))
	example := "l10n: zh_CN: update translation"
	if v.isMergeCommit() {
		example = "Merge translations"
	}
	if len(v.Msg) > 1 && v.Msg[1] != "" {
		add("no blank line between subject and body of commit message",
			"Separate the subject and body with one blank line.", "", example, "", "Update translations for the new release.")
	}

	const space = " followed by an ASCII space."
	switch {
	case v.isMergeCommit():
		if !strings.HasPrefix(subject, "Merge ") {
			add(`merge commit does not have prefix "Merge" in subject`, `Start with "Merge"`+space, example)
		}
	case strings.HasPrefix(subject, commitSubjectPrefix+" "):
	case workflowOnly:
		if !strings.HasPrefix(subject, "ci: ") {
			add(fmt.Sprintf(`subject ("%s") must start with "ci:" or "%s" followed by a space`, preview, commitSubjectPrefix),
				`Use lowercase "ci:" or "l10n:"`+space, "ci: adjust checks")
		}
	default:
		add(fmt.Sprintf(`subject ("%s") does not have prefix "%s"`, preview, commitSubjectPrefix),
			`Start with lowercase "l10n:"`+space, example)
	}

	width := commitMsgDisplayWidth(subject)
	if width == 0 {
		add("subject is empty", "Write a nonempty subject on the first line.")
		return false
	}
	if finding, ok := v.subjectLength(width, preview); ok {
		if width > subjectWidthHardLimit {
			errs = append(errs, finding)
		} else {
			warns = append(warns, finding)
		}
	}
	if subject[width-1] == '.' {
		add("subject should not end with period", "Remove the final period.")
	}
	for _, c := range subject {
		if c > unicode.MaxASCII || !unicode.IsPrint(c) {
			add(fmt.Sprintf(`subject has non-ascii character "%c"`, c), "Use only printable ASCII characters in the subject.")
			break
		}
	}
	return len(errs) == 0
}

func (v *commitLog) subjectLength(width int, preview string) (diagnostic, bool) {
	for _, band := range []struct{ limit, percent int }{{subjectWidthHardLimit, 98}, {64, 90}, {50, 63}} {
		if width <= band.limit {
			continue
		}
		message := fmt.Sprintf("commit %s: subject length %d > %d", v.CommitID(), width, band.limit)
		fix := "Consider shortening the subject to 50 characters or fewer."
		var details []diagnosticDetail
		if width > subjectWidthHardLimit {
			message = fmt.Sprintf("commit %s: subject is too long (%d > %d)", v.CommitID(), width, band.limit)
			details = append(details, diagnosticDetail{"Subject", []string{preview}})
			fix = fmt.Sprintf("Shorten the subject to %d characters or fewer. Prefer 50 and move details into the body.", band.limit)
		}
		details = append(details, diagnosticDetail{"Reason", []string{
			"Long subjects make commit history harder to scan.",
			fmt.Sprintf("About %d%% of commits have subjects shorter than %d characters.", band.percent, band.limit),
		}}, diagnosticDetail{"Fix", []string{fix}})
		return diagnostic{message, details}, true
	}
	return diagnostic{}, false
}

var signoffCandidate = regexp.MustCompile(`(?i)^signed-off-by([ \t]*:|[ \t]+[^<>]*<[^<>]*>$)`)

func (v *commitLog) reportMissingSignoff(history *adviceHistory, title string, errors []diagnostic) {
	// A misplaced or malformed sign-off needs editing, not another trailer.
	for _, line := range v.Msg[1:] {
		if signoffCandidate.MatchString(strings.TrimSpace(line)) {
			reportDiagnostics(title, log.ErrorLevel, reportFiltered, "", errors,
				diagnosticDetail{"Fix", []string{"Correct the existing sign-off and place it in the final trailer block."}},
				diagnosticDetail{"Example", []string{"Signed-off-by: Your Name <you@example.com>"}})
			return
		}
	}
	fix := diagnosticDetail{"Fix", []string{"Add your own Signed-off-by trailer in the final block after a blank line."}}
	history.report(adviceKey{rule: "missing-signoff"}, title, log.ErrorLevel, reportFiltered, "", errors,
		[]diagnosticDetail{
			{"Reason", []string{"Signing off certifies your contribution under the Developer Certificate of Origin (DCO)."}},
			fix,
			{"Example", []string{"Signed-off-by: Your Name <you@example.com>"}},
			{"Note", []string{"Sign only for yourself and only if you can certify the contribution.",
				"For a new commit:",
				"  git commit -s",
				"For your own latest commit, check your identity and staged changes first:",
				"  git commit --amend -s --no-edit",
				"For earlier commits, use edit in an interactive rebase."}},
			{"See", []string{"https://github.com/git/git/blob/master/Documentation/SubmittingPatches"}},
		}, []diagnosticDetail{fix})
}

func (v *commitLog) checkBody(advice *emailAdvice) bool {
	var (
		nr        = len(v.Msg)
		width     int
		bodyStart int
		bodyEnd   int
		sigStart  int
		errs      []diagnostic
		warns     []string
		missing   bool
		wide      bool
	)

	defer func() {
		const title = "Commit message body"
		reportFindings(title, log.WarnLevel, warns)
		if missing {
			v.reportMissingSignoff(&advice.history, title, errs)
		} else {
			reportDiagnostics(title, log.ErrorLevel, reportFiltered, "", errs)
		}
	}()

	if nr == 0 {
		// Already checked this case when checking subject.
		return false
	}

	if nr == 1 {
		if v.isMergeCommit() {
			errs = append(errs, diagnostic{
				Message: fmt.Sprintf("commit %s: empty body of the commit message", v.CommitID()),
				Details: []diagnosticDetail{
					{"Fix", []string{"Add a summary explaining the merge."}},
					{"Note", []string{"Set merge.log=true to include a shortlog in future merge messages."}},
				},
			})
		} else {
			missing = true
			errs = append(errs, diagnostic{Message: fmt.Sprintf("commit %s: empty body of the commit message, no s-o-b signature",
				v.CommitID())})
		}
		return false
	}
	if v.Msg[nr-1] == "" {
		errs = append(errs, diagnostic{
			Message: fmt.Sprintf("commit %s: empty line at the end of the commit message", v.CommitID()),
			Details: []diagnosticDetail{{"Fix", []string{fmt.Sprintf("Remove trailing blank line #%d.", nr)}}},
		})
		return false
	}
	emptyLines := 0
	for idx, line := range v.Msg {
		if line == "" {
			emptyLines++
		} else {
			emptyLines = 0
		}
		if emptyLines > 1 {
			errs = append(errs, diagnostic{
				Message: fmt.Sprintf("commit %s: too many empty lines found at line #%d", v.CommitID(), idx),
				Details: []diagnosticDetail{{"Fix", []string{fmt.Sprintf("Remove extra blank line #%d.", idx+1)}}},
			})
			return false
		}
	}

	// For a merge commit, do not check s-o-b signature and width of body.
	if v.isMergeCommit() {
		// no news is good news
		return len(errs) == 0
	}

	if v.Msg[1] != "" {
		// Error about no empty line between subject and body has been reported
		// when checking subject of commit log.
		bodyStart = 1
	} else {
		bodyStart = 2
	}

	// Signature is at the last part of the body, and has an empty line before it.
	sigStart = bodyStart
	for i := bodyStart; i < nr; i++ {
		if len(v.Msg[i]) == 0 {
			sigStart = i + 1
		}
	}

	// Check if has a s-o-b signature
	hasSobPrefix := false
	for i := sigStart; i < nr; i++ {
		if strings.HasPrefix(v.Msg[i], sobPrefix+" ") {
			hasSobPrefix = true
		}
		if msg, blocking := advice.checkTrailer(v, i); blocking {
			lines := strings.Split(msg, "\n")
			errs = append(errs, diagnostic{lines[0], []diagnosticDetail{{Lines: lines[1:]}}})
		} else if msg != "" {
			warns = append(warns, msg)
		}
	}
	if hasSobPrefix {
		// Signature may have a email address longer than 80 characters, ignore them.
		bodyEnd = sigStart
	} else {
		// No signature, so needs to scan width of lines to end of the body.
		bodyEnd = nr
	}
	if !hasSobPrefix {
		missing = true
		errs = append(errs, diagnostic{Message: fmt.Sprintf(`commit %s: cannot find "%s" signature`,
			v.CommitID(),
			sobPrefix)})
	}

	// Scan width of lines.
	for i := bodyStart; i < bodyEnd; i++ {
		width = commitMsgDisplayWidth(v.Msg[i])
		if width > bodyWidthHardLimit {
			wide = true
			errs = append(errs, diagnostic{Message: fmt.Sprintf(`commit %s: line #%d ("%s") is too long: %d > %d`,
				v.CommitID(),
				i+1,
				abbrevMsg(v.Msg[i]),
				width,
				bodyWidthHardLimit)})
		}
	}

	if wide {
		last := &errs[len(errs)-1]
		last.Details = []diagnosticDetail{{"Fix", []string{"Wrap the commit body at 72 characters."}}}
	}

	// Make sure all signatures are in format "key: value".
	if hasSobPrefix {
		for i := sigStart; i < nr; i++ {
			if !strings.Contains(v.Msg[i], ": ") {
				errs = append(errs, diagnostic{
					Message: fmt.Sprintf(`commit %s: no colon in signature at line #%d: "%s"`, v.CommitID(), i+1, abbrevMsg(v.Msg[i])),
					Details: []diagnosticDetail{{"Fix", []string{"Format the trailer as Key: value with a colon and a space."}}},
				})
				break
			}
		}
	}

	return len(errs) == 0
}

func (v *commitLog) checkGpg(history *adviceHistory) CheckResult {
	if flag.NoGPG() || !v.hasGpgSig() {
		return CheckPassed
	}
	var status bytes.Buffer
	cmd := exec.Command("git", "verify-commit", "--raw", v.oid)
	cmd.Stderr = &status
	err := cmd.Run()
	result, reason := signatureResult(status.String(), err)
	if reason == "" {
		return result
	}
	if result == CheckError && err != nil {
		reason += ": " + err.Error()
	}
	v.reportSignature(history, reason, result)
	return result
}

func (v *commitLog) reportSignature(history *adviceHistory, reason string, result CheckResult) {
	const title = "GPG signature"
	items := []diagnostic{{Message: fmt.Sprintf("commit %s: %s", v.CommitID(), reason)}}
	switch result {
	case CheckPassed:
		impact := diagnosticDetail{Label: "Impact", Lines: []string{"This environment cannot establish signature validity."}}
		brief := diagnosticDetail{Label: "Fix", Lines: []string{"Verify the signer's public key and retry verification."}}
		if !v.openPGP {
			reportDiagnostics(title, log.WarnLevel, reportFiltered, "", items, impact, brief)
			return
		}
		fix := diagnosticDetail{Label: "Fix", Lines: []string{
			"Obtain the signer's public key from a trusted source.",
			"   Verify its fingerprint before importing it.",
			"     gpg --import <public-key-file>",
			"     git verify-commit " + v.CommitID(),
		}}
		history.report(adviceKey{rule: "missing-openpgp-key"}, title, log.WarnLevel, reportFiltered, "",
			items, []diagnosticDetail{impact, fix}, []diagnosticDetail{brief})
	case CheckFailed:
		reportDiagnostics(title, log.ErrorLevel, reportFiltered, "", items,
			diagnosticDetail{Label: "Fix", Lines: []string{"Verify the commit's origin and integrity before accepting it."}})
	case CheckError:
		reportDiagnostics(title, log.ErrorLevel, reportFiltered, "", items,
			diagnosticDetail{Label: "Fix", Lines: []string{"Check the signature verification backend and its configuration."}})
	}
}

// Only a completed verification with unambiguous BADSIG evidence
// establishes a content violation. Other backends may emit no GPG status.
func signatureResult(status string, err error) (CheckResult, string) {
	var gpg, good, valid, bad bool
	var missingKey, sigError, failed, malformed, gpgExit bool
	for _, line := range strings.Split(status, "\n") {
		fields := strings.Fields(line)
		if len(fields) == 0 || fields[0] != "[GNUPG:]" {
			continue
		}
		gpg = true
		if len(fields) < 2 {
			malformed = true
			continue
		}
		switch fields[1] {
		case "GOODSIG", "VALIDSIG", "BADSIG", "NO_PUBKEY", "ERRSIG":
			if len(fields) < 3 {
				malformed = true
				continue
			}
			switch fields[1] {
			case "BADSIG":
				bad = true
			case "NO_PUBKEY":
				missingKey = true
			case "ERRSIG":
				sigError = true
			default:
				good = true
				valid = valid || fields[1] == "VALIDSIG"
			}
		case "FAILURE":
			// GnuPG can append a summary after ERRSIG and NO_PUBKEY.
			if len(fields) == 4 && fields[2] == "gpg-exit" {
				gpgExit = true
			} else {
				failed = true
			}
		case "ERROR", "NODATA",
			"EXPSIG", "EXPKEYSIG", "REVKEYSIG":
			failed = true
		}
	}
	// ERRSIG may precede or follow NO_PUBKEY. Resolve the full stream
	// before choosing a cause, with independent execution failures first.
	const unknown = "signature verification failed, cannot determine signature validity"
	exit, exited := err.(*exec.ExitError)
	switch {
	case err != nil && (!exited || !exit.Exited()), failed, malformed, gpgExit && !missingKey:
		return CheckError, unknown
	case good && bad, (good || bad) && (missingKey || sigError), err == nil && (bad || missingKey || sigError):
		return CheckError, "inconsistent verification status, cannot determine signature validity"
	case missingKey && exited && exit.ExitCode() == 1:
		return CheckPassed, "cannot verify signature, public key unavailable"
	case err == nil && (!gpg || valid):
		return CheckPassed, ""
	case bad && exited && exit.ExitCode() == 1:
		return CheckFailed, "invalid GPG signature"
	}
	return CheckError, unknown
}

func sameEncoding(enc1, enc2 string) bool {
	enc1 = strings.Replace(strings.ToLower(enc1), "-", "", -1)
	enc2 = strings.Replace(strings.ToLower(enc2), "-", "", -1)
	return enc1 == enc2
}

// commitEncodingValidator returns nil for unsupported encoding names.
func commitEncodingValidator(name string) func(string) bool {
	if sameEncoding(defaultEncoding, name) {
		return utf8.ValidString
	}
	switch strings.ToLower(name) {
	case "ascii", "us-ascii":
		return func(s string) bool {
			for i := 0; i < len(s); i++ {
				if s[i] >= utf8.RuneSelf {
					return false
				}
			}
			return true
		}
	}

	enc, err := ianaindex.IANA.Encoding(name)
	if err != nil || enc == nil {
		// Also recognize common aliases such as CP1252 and GB2312.
		enc, err = htmlindex.Get(name)
		if err != nil || enc == encoding.Replacement {
			return nil
		}
	}
	decoder := enc.NewDecoder()
	return func(line string) bool {
		decoded, err := decoder.String(line)
		if err != nil {
			return false
		}
		// Decoders silently replace malformed bytes with U+FFFD. Only
		// round-trip ambiguous lines so valid noncanonical bytes pass.
		if strings.ContainsRune(decoded, utf8.RuneError) {
			original, err := enc.NewEncoder().String(decoded)
			return err == nil && original == line
		}
		return true
	}
}

func (v *commitLog) checkEncoding() bool {
	name := v.Encoding()
	valid := commitEncodingValidator(name)
	var errs []diagnostic
	fix := "Check the original bytes and save the commit text in the declared encoding."
	if valid == nil {
		errs = append(errs, diagnostic{
			Message: fmt.Sprintf("commit %s: unsupported encoding %q in encoding header", v.CommitID(), name),
		})
		fix = "Check the encoding header and use a supported encoding for the commit text."
	} else {
		if sameEncoding(defaultEncoding, name) {
			name = "UTF-8"
		}
		check := func(location, line string) {
			if !valid(line) {
				errs = append(errs, diagnostic{
					Message: fmt.Sprintf("commit %s: bad %s characters in: %q", v.CommitID(), name, line),
					Details: []diagnosticDetail{{"Location", []string{location}}},
				})
			}
		}
		check("author header", v.Meta["author"].(string))
		check("committer header", v.Meta["committer"].(string))
		for i, line := range v.Msg {
			check(fmt.Sprintf("message line #%d", i+1), line)
		}
	}
	reportDiagnostics("Commit log encoding", log.ErrorLevel, reportAlways, "", errs,
		diagnosticDetail{"Fix", []string{fix, "git config --show-origin --get i18n.commitEncoding"}})
	return len(errs) == 0
}

func checkCommitLog(commit string, workflowOnly bool, advice *emailAdvice, mapped *mappedIdentities) (commitInfo, CheckResult) {
	var (
		ok        = true
		commitLog = newCommitLog(commit)
	)
	cmd := exec.Command("git",
		"cat-file",
		"commit",
		commit)
	data, err := cmd.Output()
	if err != nil {
		log.Errorf("Fail to get commit log of %s", commit)
		return commitInfo{}, CheckError
	}
	if !commitLog.Parse(bytes.NewReader(data)) {
		ok = false
	}
	if commitLog.Meta["author"] == nil || commitLog.Meta["committer"] == nil {
		log.Errorf("Fail to get commit log of %s", commit)
		return commitInfo{}, CheckError
	}

	info, valid := commitLog.checkAuthorCommitter(advice, mapped)
	ok = valid && ok
	if commitLog.Meta["parent"] == nil {
		// Root commits normally expose only TEAMS to file checks. Compare
		// against the empty tree for the subject prefix and translation groups.
		paths, err := exec.Command("git", "diff-tree", "--root", "-r", "-z",
			"--no-commit-id", "--name-only", commit).Output()
		if err != nil {
			log.Errorf("commit %s: cannot list root paths: %s", commitLog.CommitID(), err)
			return info, CheckError
		}
		info.rootPaths = string(paths)
		workflowOnly = info.rootPaths == l10nWorkflow+"\x00"
	}
	ok = commitLog.checkSubject(workflowOnly) && ok
	ok = commitLog.checkBody(advice) && ok
	ok = commitLog.checkEncoding() && ok
	result := commitLog.checkGpg(&advice.history)
	if !ok {
		return info, result.Merge(CheckFailed)
	}
	return info, result
}
