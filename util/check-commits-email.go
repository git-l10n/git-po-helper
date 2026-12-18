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

// Accumulate guidance once per checked range, not once per bad address.
type emailAdvice struct {
	personal, platform, github bool
}

func (a *emailAdvice) checkIdentities(v *commitLog, info commitInfo) bool {
	var errs []string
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
					a.note(email, isPlatform)
				}
			}
			return
		}
		if problem := emailProblem(id.email); problem != "" {
			errs = append(errs, fmt.Sprintf("commit %s: %s %s <%s>", v.CommitID(), role, problem, id.email))
			a.note(id.email, isPlatform)
		}
	}
	if info.author.raw != "" && info.committer.raw != "" && info.author.email == info.committer.email {
		check("author and committer email", info.committer, platform)
		if platform && info.author.raw != info.committer.raw {
			a.note(info.author.email, false)
		}
	} else {
		check("author", info.author, false)
		check("committer", info.committer, platform)
	}
	ReportDiagnostic("Author and committer", log.ErrorLevel, "", errs...)
	return len(errs) == 0
}

func (a *emailAdvice) note(email string, platform bool) {
	if platform {
		a.platform = true
	} else {
		a.personal = true
	}
	if strings.HasSuffix(strings.ToLower(email), "@users.noreply.github.com") {
		a.github = true
	}
}

func (a emailAdvice) report() {
	var hints []string
	if a.platform {
		hints = append(hints, "GitHub may have committed on your behalf. Commit locally and preserve the original author.")
	}
	if a.github {
		hints = append(hints, `GitHub web commits with "Keep my email addresses private" or a local user.email setting can use a GitHub privacy address.`)
	}
	if a.personal {
		hints = append(hints,
			"Use a public contact address where maintainers can reach you. Check your own settings for future commits:",
			"  git config --show-origin --get user.email",
			`  git config user.email "you@example.com"`,
			"Only if you authored and committed the latest change, check your identity and staged changes before running:",
			"  git commit --amend --reset-author --no-edit",
			"Use edit in interactive rebase for earlier commits. Preserve other authors and check Signed-off-by.")
	}
	ReportDiagnostic("Contact email", log.ErrorLevel, "", hints...)
}
