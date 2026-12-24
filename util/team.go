package util

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"unicode/utf8"

	log "github.com/sirupsen/logrus"
	"github.com/spf13/viper"
)

var (
	reUserEmail = regexp.MustCompile(`^(.*) <(.+@.+\..+)>`)
)

const (
	l10nTestLanguage = "is (Icelandic)"
)

// User contains user name and email.
type User struct {
	Name  string
	Email string
}

// Team contains infomation for a l10n team.
type Team struct {
	Language   string
	Repository string
	Leader     User
	Members    []User
}

func parseUser(line string) (User, error) {
	line = strings.Replace(line, " AT ", "@", 1)
	m := reUserEmail.FindStringSubmatch(line)
	if m == nil {
		return User{}, fmt.Errorf(`"%s" is not a valid user/email`, line)
	}
	return User{Name: m[1], Email: m[2]}, nil
}

// ParseTeams implements parse of "po/TEAMS" file.
func ParseTeams(fileName string) ([]Team, []error) {
	teams, diagnostics, err := parseTeams(fileName, false)
	if err != nil {
		diagnostics = append(diagnostics, err)
	}
	return teams, diagnostics
}

func parseTeams(fileName string, includeTestTeam bool) ([]Team, []error, error) {
	if fileName == "" {
		fileName = filepath.Join("po", "TEAMS")
	}
	f, err := os.Open(fileName)
	if err != nil {
		return nil, nil, fmt.Errorf("fail to open %s: %w", fileName, err)
	}
	defer f.Close()
	return readTeams(f, includeTestTeam)
}

func readTeams(r io.Reader, includeTestTeam bool) ([]Team, []error, error) {
	var teams []Team
	var team Team
	var errors []error
	nr := 0
	languages := make(map[string]bool)
	fields := make(map[string]bool)
	finish := func() {
		if team.Language != "" && (includeTestTeam || team.Language != l10nTestLanguage) {
			teams = append(teams, team)
		}
		team = Team{}
		clear(fields)
	}
	reader := bufio.NewReader(r)
	isHead := true
	for {
		line, err := reader.ReadString('\n')
		if err != nil && err != io.EOF {
			return nil, errors, err
		}
		nr++
		if line == "" && err != nil {
			break
		}
		line = strings.TrimRight(line, "\n")
		if line == "" {
			continue
		}
		if !utf8.ValidString(line) {
			errors = append(errors,
				fmt.Errorf(`invalid utf-8 in: %s`, line))
		}
		kv := strings.SplitN(line, ":", 2)
		if len(kv) != 2 {
			if isHead {
				continue
			} else {
				errors = append(errors,
					fmt.Errorf(`bad syntax at po/TEAMS:%d (no column): %s`,
						nr, line))
				break
			}
		}
		if len(kv[1]) < 2 {
			errors = append(errors,
				fmt.Errorf(`bad syntax at po/TEAMS:%d (too short value): %s`,
					nr, line))
		} else if kv[0] == "Leader" { // Skip two tabs
			if kv[1][0] != '\t' || kv[1][1] != '\t' {
				errors = append(errors,
					fmt.Errorf(`bad syntax at po/TEAMS:%d (need two tabs between k/v): %s`,
						nr, line))
				kv[1] = strings.TrimSpace(kv[1])
			} else {
				kv[1] = kv[1][2:]
			}
		} else { // skip one tab
			if kv[1][0] != '\t' {
				errors = append(errors,
					fmt.Errorf(`bad syntax at po/TEAMS:%d (need tab between k/v): %s`,
						nr, line))
				kv[1] = strings.TrimSpace(kv[1])
			} else {
				kv[1] = kv[1][1:]
			}
		}
		if strings.TrimSpace(kv[1]) != kv[1] {
			errors = append(errors,
				fmt.Errorf(`bad syntax at po/TEAMS:%d (too many spaces): %s`,
					nr, line))
		}

		key := kv[0]
		if key == "Leader" || key == "Repository" {
			if fields[key] {
				errors = append(errors, fmt.Errorf("bad syntax at po/TEAMS:%d (duplicate %s)", nr, key))
				continue
			}
			fields[key] = true
		}
		switch key {
		case "Language":
			finish()
			code := teamLanguageCode(kv[1])
			if languages[code] {
				errors = append(errors, fmt.Errorf("bad syntax at po/TEAMS:%d (duplicate language %q)", nr, code))
			}
			languages[code] = true
			team.Language = kv[1]
		case "Repository":
			team.Repository = kv[1]
		case "Leader":
			user, err := parseUser(kv[1])
			if err != nil {
				errors = append(errors,
					fmt.Errorf(`bad syntax at po/TEAMS:%d (fail to parse user): %s`,
						nr, line),
					fmt.Errorf("\t%s", err))
			} else {
				team.Leader = user
			}
		case "Members":
			user, err := parseUser(kv[1])
			if err != nil {
				errors = append(errors,
					fmt.Errorf(`bad syntax at po/TEAMS:%d (fail to parse user): %s`,
						nr, line),
					fmt.Errorf("\t%s", err))
			} else {
				team.Members = append(team.Members, user)
			}
			for {
				buf, err := reader.Peek(2)
				if err != nil && err != io.EOF {
					return nil, errors, err
				}
				if err != nil || buf[0] != '\t' || buf[1] != '\t' {
					break
				}
				line, err := reader.ReadString('\n')
				if err != nil && err != io.EOF {
					return nil, errors, err
				}
				nr++
				line = line[2:]
				user, err := parseUser(line)
				if err != nil {
					errors = append(errors,
						fmt.Errorf(`bad syntax at po/TEAMS:%d (fail to parse user): %s`,
							nr, line))
				} else {
					team.Members = append(team.Members, user)
				}
			}
		default:
			if isHead {
				continue
			} else {
				errors = append(errors,
					fmt.Errorf(`bad syntax at po/TEAMS:%d (unknown key "%s"): %s`,
						nr, kv[0], line))
			}
		}
		isHead = false

		if err != nil {
			break
		}
	}
	finish()
	return teams, errors, nil
}

// teamLanguageCode returns the first field of a Language value.
func teamLanguageCode(language string) string {
	fields := strings.Fields(language)
	if len(fields) == 0 {
		return ""
	}
	if base, suffix := languageParts(fields[0]); base != "" && suffix == "" {
		return base
	}
	return fields[0]
}

func previousTeamLanguages(commit, path string) (map[string]bool, error) {
	languages := make(map[string]bool)
	// Read the actual parent even when shallow history hides it from rev-list.
	rawCommit, err := exec.Command("git", "cat-file", "commit", commit).Output()
	if err != nil {
		return nil, err
	}
	headers := strings.SplitN(string(rawCommit), "\n", 3)
	if len(headers) < 2 || !strings.HasPrefix(headers[0], "tree ") {
		return nil, fmt.Errorf("invalid commit headers for %s", commit)
	}
	if strings.HasPrefix(headers[1], "author ") {
		return languages, nil
	}
	if !strings.HasPrefix(headers[1], "parent ") || strings.TrimSpace(headers[1]) == "parent" {
		return nil, fmt.Errorf("cannot determine first parent of %s", commit)
	}
	parent := &FileRevision{Revision: strings.TrimPrefix(headers[1], "parent "), File: path}
	defer parent.Cleanup()
	fileName, err := parent.GetFile()
	if errors.Is(err, ErrFileNotInRevision) {
		// The blob lookup can also fail when a tracked blob is unavailable.
		// Check the tree before treating this as the first version of TEAMS.
		out, treeErr := exec.Command("git", "ls-tree", "--full-tree", parent.Revision, "--", parent.File).Output()
		if treeErr != nil {
			return nil, treeErr
		}
		if len(out) == 0 {
			return languages, nil
		}
	}
	if err != nil {
		return nil, err
	}
	content, err := os.ReadFile(fileName)
	if err != nil {
		return nil, err
	}
	return teamLanguageSet(content), nil
}

func teamLanguageSet(content []byte) map[string]bool {
	languages := make(map[string]bool)
	// Only read Language declarations so malformed historical fields do not
	// prevent a contribution from repairing the file.
	for _, line := range strings.Split(string(content), "\n") {
		fields := strings.SplitN(line, ":", 2)
		if len(fields) == 2 && fields[0] == "Language" {
			languages[teamLanguageCode(fields[1])] = true
		}
	}
	return languages
}

func checkNewTeams(teams []Team, existingLanguages map[string]bool) []diagnostic {
	var errs []diagnostic
	for _, team := range teams {
		code := teamLanguageCode(team.Language)
		if code == "" || existingLanguages[code] {
			continue
		}
		if strings.TrimSpace(team.Leader.Name) == "" || team.Leader.Email == "" {
			errs = append(errs, diagnostic{
				Message: fmt.Sprintf("po/TEAMS: new team %q needs a valid Leader", team.Language),
				Details: []diagnosticDetail{
					{"Impact", []string{"A team without a Leader is inactive and will not receive notification emails."}},
					{"Fix", []string{"Put the team creator in the Leader field."}},
				},
			})
			continue
		}
		for _, member := range team.Members {
			if strings.EqualFold(team.Leader.Email, member.Email) {
				errs = append(errs, diagnostic{
					Message: fmt.Sprintf("po/TEAMS: new team %q lists the Leader email %q in Members", team.Language, team.Leader.Email),
					Details: []diagnosticDetail{
						{"Fix", []string{"Remove the duplicate address from Members. Keep it in Leader."}},
					},
				})
				break
			}
		}
	}
	return errs
}

// ShowTeams will show leader/members of a team.
func ShowTeams(args ...string) CheckResult {
	var (
		optLeader   = viper.GetBool("team-leader")
		optMembers  = viper.GetBool("team-members")
		optAll      = viper.GetBool("all-team-members")
		optLanguage = viper.GetBool("show-language")
		ret         = CheckPassed
	)
	teams, diagnostics, err := parseTeams("", false)
	for _, diagnostic := range diagnostics {
		log.Error(diagnostic)
	}
	if err != nil {
		log.Error(err)
		return CheckError
	}
	if len(diagnostics) != 0 {
		ret = CheckFailed
	}
	log.Debugf(`get %d teams from "po/TEAMS"`, len(teams))
	if viper.GetBool("team-check") {
		return ret
	}
	if ret == CheckFailed {
		ret = CheckError
	}
	// Keep team boundaries while mapping all displayed contacts in one batch.
	var contacts []string
	ends := make([]int, len(teams))
	for i, team := range teams {
		if (optLeader || optAll) && team.Leader.Name != "" {
			contacts = append(contacts, fmt.Sprintf("%s <%s>", team.Leader.Name, team.Leader.Email))
		}
		// Only --all includes members of teams without a leader.
		if (optMembers && team.Leader.Name != "") || optAll {
			for _, member := range team.Members {
				contacts = append(contacts, fmt.Sprintf("%s <%s>", member.Name, member.Email))
			}
		}
		ends[i] = len(contacts)
	}
	if len(contacts) > 0 && !viper.GetBool("team-no-use-mailmap") {
		mapped, err := mapTeamContacts(contacts)
		if err != nil {
			log.Warnf("%v; showing original identities from po/TEAMS", err)
		} else {
			contacts = mapped
		}
	}
	start := 0
	for i, team := range teams {
		prefix := ""
		if optLanguage {
			fmt.Printf("# %s:\n", team.Language)
			prefix = "\t"
		} else if !optLeader && !optMembers && !optAll {
			fmt.Println(team.Language)
		}
		for _, contact := range contacts[start:ends[i]] {
			fmt.Println(prefix + contact)
		}
		start = ends[i]
	}
	return ret
}
