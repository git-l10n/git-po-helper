package util

import (
	"fmt"
	"os/exec"
	"strings"

	log "github.com/sirupsen/logrus"
)

func (v *commitLog) trailerStart() int {
	for i := len(v.Msg) - 1; i > 0; i-- {
		if v.Msg[i] == "" {
			return i + 1
		}
	}
	return 1
}

type signer struct {
	line        int
	raw, mapped string
}

type prCommit struct {
	entry       *commitLog
	parsed      bool
	raw, mapped mappedIdentities
	signers     []signer
}

func (c *prCommit) collectContacts() {
	v := c.entry
	header := func(role string) string {
		value, _ := v.Meta[role].(string)
		m := commitIdentityRE.FindStringSubmatch(value)
		if m == nil || !validMappedContact(m[1]) {
			return ""
		}
		name, _, _ := strings.Cut(m[1], "<")
		return strings.TrimSpace(name) + " <" + m[2] + ">"
	}
	c.raw = mappedIdentities{header("author"), header("committer")}
	if v.isMergeCommit() {
		return
	}
	for i := v.trailerStart(); i < len(v.Msg); i++ {
		if value, ok := strings.CutPrefix(v.Msg[i], sobPrefix+" "); ok {
			if contact, _, problem := trailerContact(value, true); problem == "" {
				c.signers = append(c.signers, signer{line: i + 1, raw: contact})
			}
		}
	}
}

// Each output slot belongs to one role or trailer in one specific commit.
// Publish none of the mappings until Git has returned the entire batch.
func mapPRContacts(data []byte, records []*prCommit) error {
	var contacts []string
	var slots []*string
	for _, c := range records {
		if c.entry == nil {
			continue
		}
		name := c.entry.Encoding()
		enc := commitTextEncoding(name)
		add := func(raw string, slot *string) error {
			if raw == "" {
				return nil
			}
			if !sameEncoding(name, defaultEncoding) {
				if enc == nil {
					return fmt.Errorf("unsupported contact encoding")
				}
				var err error
				raw, err = enc.NewDecoder().String(raw)
				if err != nil || strings.ContainsRune(raw, '\uFFFD') {
					return fmt.Errorf("cannot decode contact")
				}
			}
			if !validMappedContact(raw) {
				return fmt.Errorf("invalid contact")
			}
			contacts = append(contacts, raw)
			slots = append(slots, slot)
			return nil
		}
		if err := add(c.raw.author, &c.mapped.author); err != nil {
			return err
		}
		if err := add(c.raw.committer, &c.mapped.committer); err != nil {
			return err
		}
		for i := range c.signers {
			s := &c.signers[i]
			if err := add(s.raw, &s.mapped); err != nil {
				return err
			}
		}
	}
	if len(contacts) == 0 {
		return nil
	}
	mapped, err := mapBaseContacts(data, contacts)
	if err != nil {
		return err
	}
	for i, slot := range slots {
		*slot = mapped[i]
	}
	return nil
}

func (p *prCoverage) baseMailmap() ([]byte, error) {
	tree, err := p.policy.snapshot(p.base)
	if err != nil {
		return nil, err
	}
	entry, ok := tree.entries[".mailmap"]
	if !ok {
		return nil, nil
	}
	if tree.collision(".mailmap") || (entry.newMode != "100644" && entry.newMode != "100755") {
		return nil, fmt.Errorf("invalid base .mailmap")
	}
	return exec.Command("git", "cat-file", "blob", entry.newOID).Output()
}

func (c *prCommit) checkSigners(info commitInfo, uncertain bool) CheckResult {
	if len(c.signers) == 0 || !c.parsed || c.raw.author == "" || c.raw.committer == "" ||
		emailProblem(info.author.email) != "" || emailProblem(info.committer.email) != "" {
		return CheckPassed
	}
	id := c.entry.CommitID()
	match := func(raw, mapped string) (int, string) {
		for _, s := range c.signers {
			if s.raw == raw {
				return s.line, "raw"
			}
		}
		for _, s := range c.signers {
			if mapped != "" && s.mapped == mapped {
				return s.line, "mapped"
			}
		}
		return 0, "unmatched"
	}
	if line, mode := match(c.raw.author, c.mapped.author); line != 0 {
		log.Debugf("commit %s: Signed-off-by line #%d matches author (%s)", id, line, mode)
		return CheckPassed
	}
	if uncertain {
		log.Debugf("commit %s: Signed-off-by match unknown", id)
		return CheckPassed
	}
	const title = "Signed-off-by"
	if line, mode := match(c.raw.committer, c.mapped.committer); line != 0 {
		reportFindings(title, log.WarnLevel, []string{fmt.Sprintf("commit %s: signoff.author-unmatched: line #%d matches only the committer (%s). Check whether the patch was forwarded.", id, line, mode)})
		return CheckPassed
	}
	for _, s := range c.signers {
		if strings.HasSuffix(s.raw, "<"+info.author.email+">") || strings.HasSuffix(s.raw, "<"+info.committer.email+">") {
			reportFindings(title, log.InfoLevel, []string{fmt.Sprintf("commit %s: signoff.name-mismatch: line #%d matches an email but the name differs. Check for an alias.", id, s.line)})
			return CheckPassed
		}
	}
	reportFindings(title, log.ErrorLevel, []string{fmt.Sprintf("commit %s: signoff.review: no signer matches the author or committer. Review the contribution chain.", id)})
	return CheckFailed
}
