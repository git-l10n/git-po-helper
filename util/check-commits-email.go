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
	personal, github, trailer bool
}

func (a *emailAdvice) checkTrailer(v *commitLog, i int) (message string, blocking bool) {
	line := v.Msg[i]
	colon := strings.IndexByte(line, ':')
	if colon <= 3 || !strings.EqualFold(line[colon-3:colon], "-by") || strings.ContainsAny(line[:colon], " \t") {
		return "", false
	}
	value := strings.TrimSpace(line[colon+1:])
	start, end := strings.IndexAny(value, "<>"), strings.LastIndexAny(value, "<>")
	email := ""
	if start >= 0 && end > start && value[start] == '<' && value[end] == '>' {
		email = value[start+1 : end]
	}
	problem := emailProblem(email)
	if problem == "" {
		return "", false
	}
	if email != "" {
		problem += " <" + email + ">"
	} else if strings.Contains(value, "@") {
		problem += " in " + value
	}
	blocking = strings.EqualFold(line[:colon+1], sobPrefix)
	tag := line[:colon]
	message = fmt.Sprintf("commit %s: line #%d: %s %s", v.CommitID(), i+1, tag, problem)
	if !blocking && !log.IsLevelEnabled(log.WarnLevel) {
		return message, false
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

func (a *emailAdvice) checkIdentities(v *commitLog, info commitInfo, errs []string) []string {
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
			errs = append(errs, fmt.Sprintf("commit %s: %s %s <%s>", v.CommitID(), role, problem, id.email))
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
	if !personal && !hosted {
		return errs
	}
	var hints []string
	if github != "" {
		hints = append(hints, github)
	}
	if hosted {
		hints = append(hints, "Fix: Commit locally and preserve the original author. GitHub may have committed on your behalf.")
	}
	if personal {
		hints = append(hints, "Fix: Amend your commit with a reachable public email address. Preserve other authors.")
		if !a.personal {
			a.personal = true
			hints = append(hints,
				"  Check and set your email for future commits:",
				"    git config --show-origin --get user.email",
				`    git config user.email "you@example.com"`,
				"  If you authored and committed the latest change, verify your identity",
				"  and staged changes before running:",
				"    git commit --amend --reset-author --no-edit",
				"  For earlier commits, use edit in interactive rebase. Check Signed-off-by separately.")
		}
	}
	errs[len(errs)-1] += "\n" + strings.Join(hints, "\n")
	return errs
}

func (a *emailAdvice) githubHint(email string) string {
	if !a.github && strings.HasSuffix(strings.ToLower(email), "@users.noreply.github.com") {
		a.github = true
		return `Possible cause: GitHub’s "Keep my email addresses private" setting or a local user.email setting.`
	}
	return ""
}
