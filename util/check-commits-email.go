package util

import (
	"fmt"
	"strings"
	"unicode"

	log "github.com/sirupsen/logrus"
)

// Check obvious contact problems offline, without attempting delivery.
func emailProblem(email string) string {
	if email == "" {
		return "has no email address"
	}
	parts := strings.Split(email, "@")
	if len(parts) != 2 || parts[0] == "" || strings.ContainsAny(email, "<>") ||
		strings.IndexFunc(email, unicode.IsSpace) >= 0 || !strings.Contains(parts[1], ".") ||
		strings.HasPrefix(parts[1], ".") || strings.HasSuffix(parts[1], ".") || strings.Contains(parts[1], "..") {
		return "has an invalid email address"
	}
	lower := strings.ToLower(email)
	if strings.Contains(lower, "noreply") || strings.Contains(lower, "no-reply") {
		return "uses a no-reply address"
	}
	return ""
}

// Remember which explanations have already accompanied a visible finding.
type emailAdvice struct {
	history         adviceHistory
	github, trailer bool
}

func trailerContact(value string, signoff bool) (contact, email, problem string) {
	value = strings.TrimSpace(value)
	start, end := strings.IndexAny(value, "<>"), strings.LastIndexAny(value, "<>")
	if start >= 0 && end > start && value[start] == '<' && value[end] == '>' {
		email = value[start+1 : end]
	}
	if problem = emailProblem(email); problem != "" {
		return "", email, problem
	}
	name := strings.TrimSpace(value[:start])
	if signoff {
		switch {
		case name == "":
			return "", email, "has no signer name"
		case end != len(value)-1:
			return "", email, "has extra text after the email address"
		case strings.ContainsAny(value, "\x00\r\n"):
			return "", email, "contains an invalid control character"
		}
	}
	return name + " <" + email + ">", email, ""
}

func (a *emailAdvice) checkTrailer(v *commitLog, i int) (message string, blocking bool) {
	line := v.Msg[i]
	colon := strings.IndexByte(line, ':')
	if colon <= 3 || !strings.EqualFold(line[colon-3:colon], "-by") || strings.ContainsAny(line[:colon], " \t") {
		return "", false
	}
	blocking = strings.EqualFold(line[:colon+1], sobPrefix)
	value := strings.TrimSpace(line[colon+1:])
	_, email, problem := trailerContact(value, blocking)
	if problem == "" {
		return "", false
	}
	if blocking && emailProblem(email) == "" {
		return fmt.Sprintf("commit %s: line #%d: %s %s\nFix: Use Signed-off-by: Your Name <you@example.com> with no trailing text.",
			v.CommitID(), i+1, line[:colon], problem), true
	}
	if email != "" {
		problem += " <" + email + ">"
	} else if strings.Contains(value, "@") {
		problem += " in " + value
	}
	tag := line[:colon]
	message = fmt.Sprintf("commit %s: line #%d: %s %s", v.CommitID(), i+1, tag, problem)
	level := log.WarnLevel
	if blocking {
		level = log.ErrorLevel
	}
	if !log.IsLevelEnabled(level) {
		return message, blocking
	}
	message += fmt.Sprintf("\nFix: Edit the %s trailer to use a reachable address confirmed by the signer.", tag)
	if !a.trailer {
		message += "\nNote: Changing user.email or using --no-edit leaves existing trailers unchanged."
		a.trailer = true
	}
	if hint := a.githubHint(email); hint != "" {
		message += "\n" + hint
	}
	return message, blocking
}

func (a *emailAdvice) checkIdentities(v *commitLog, info commitInfo, items []diagnostic) bool {
	var personal, hosted bool
	var github string
	addHint := func(email string, isPlatform bool) {
		if isPlatform {
			hosted = true
		} else {
			personal = true
		}
		if hint := a.githubHint(email); hint != "" {
			github = hint
		}
	}
	platform := info.committer.raw == "GitHub <noreply@github.com>"
	check := func(role string, id commitIdentity, isPlatform bool) {
		if id.raw == "" {
			// The format diagnostic already covers this header. Offer
			// advice only if we can identify a bad address in it.
			value, _ := v.Meta[role].(string)
			start, end := strings.IndexByte(value, '<'), strings.LastIndexByte(value, '>')
			if start >= 0 && end > start {
				email := value[start+1 : end]
				if emailProblem(email) != "" {
					addHint(email, isPlatform)
				}
			}
			return
		}
		if problem := emailProblem(id.email); problem != "" {
			items = append(items, diagnostic{Message: fmt.Sprintf("commit %s: %s %s <%s>", v.CommitID(), role, problem, id.email)})
			addHint(id.email, isPlatform)
		}
	}
	if info.author.raw != "" && info.committer.raw != "" && info.author.email == info.committer.email {
		check("author and committer email", info.committer, platform)
		if platform && info.author.raw != info.committer.raw {
			addHint(info.author.email, false)
		}
	} else {
		check("author", info.author, false)
		check("committer", info.committer, platform)
	}
	if len(items) == 0 {
		return true
	}
	var hints []string
	if github != "" {
		hints = append(hints, github)
	}
	if hosted {
		hints = append(hints, "Fix: Commit locally and preserve the original author. GitHub may have committed on your behalf.")
	}
	last := &items[len(items)-1]
	last.Details = append(last.Details, diagnosticDetail{Lines: hints})
	const title = "Author and committer"
	if !personal {
		reportDiagnostics(title, log.ErrorLevel, reportFiltered, "", items)
		return false
	}
	brief := diagnosticDetail{"Fix", []string{"Amend your commit with a reachable public email address. Preserve other authors."}}
	full := []diagnosticDetail{brief, {Lines: []string{
		"  Check and set your email for future commits:",
		"    git config --show-origin --get user.email",
		`    git config user.email "you@example.com"`,
		"  If you authored and committed the latest change, verify your identity",
		"  and staged changes before running:",
		"    git commit --amend --reset-author --no-edit",
		"  For earlier commits, use edit in interactive rebase. Check Signed-off-by separately.",
	}}}
	a.history.report(adviceKey{rule: "personal-email"}, title, log.ErrorLevel, reportFiltered, "", items, full, []diagnosticDetail{brief})
	return false
}

func (a *emailAdvice) githubHint(email string) string {
	if !a.github && log.IsLevelEnabled(log.ErrorLevel) && strings.HasSuffix(strings.ToLower(email), "@users.noreply.github.com") {
		a.github = true
		return `Possible cause: GitHub’s "Keep my email addresses private" setting or a local user.email setting.`
	}
	return ""
}
