package util

import (
	"bufio"
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"strings"

	"github.com/git-l10n/git-po-helper/data"
	log "github.com/sirupsen/logrus"
)

var (
	oidRegex = regexp.MustCompile(`^[0-9a-f]{7,40}[0-9]*$`)
)

// ShowExecError will try to return error message of stderr
func ShowExecError(err error) {
	if err == nil {
		return
	}
	exitError, ok := err.(*exec.ExitError)
	if !ok {
		return
	}
	buf := bytes.NewBuffer(exitError.Stderr)
	for {
		line, eof := buf.ReadString('\n')
		if len(line) > 0 {
			log.Error(line)
		}
		if eof != nil {
			break
		}
	}
}

// parseLocale parses locale (lang_zone) and returns display name and validation errors.
func parseLocale(locale string) (displayName string, errs []error) {
	var (
		lang     string
		zone     string
		langName string
		zoneName string
	)
	items := strings.SplitN(locale, "_", 2)
	lang = items[0]
	if len(items) > 1 {
		zone = items[1]
		if zone == "" {
			errs = append(errs, fmt.Errorf("missing region or script after underscore in %q", locale))
		}
	}
	if lang != strings.ToLower(lang) {
		errs = append(errs, fmt.Errorf(
			`language code %q must be all lowercase`,
			lang))
		lang = strings.ToLower(lang)
	}
	langName = data.GetLanguageName(lang)
	if langName == "" {
		errs = append(errs, fmt.Errorf(
			`invalid language code for "%s", see ISO 639 for valid codes`,
			lang))
	}
	if zone != "" {
		locName, locCanon := data.GetLocationNameInsensitive(zone)
		scriptName, scriptCanon := data.GetScriptNameInsensitive(zone)
		if locName != "" {
			if zone != locCanon {
				errs = append(errs, fmt.Errorf(
					`region/territory code %q should be %q (ISO 3166)`,
					zone, locCanon))
			}
			zoneName = locName
		} else if scriptName != "" {
			if zone != scriptCanon {
				errs = append(errs, fmt.Errorf(
					`script code %q should be %q (ISO 15924)`,
					zone, scriptCanon))
			}
			zoneName = scriptName
		} else {
			errs = append(errs, fmt.Errorf(
				`invalid region/territory or script code for "%s", see ISO 3166 and ISO 15924 for valid codes`,
				zone))
		}
	}
	if zoneName != "" {
		return fmt.Sprintf("%s - %s", langName, zoneName), errs
	}
	return langName, errs
}

// ValidateLocale validates locale against ISO 639, ISO 3166, and ISO 15924.
func ValidateLocale(locale string) []error {
	_, errs := parseLocale(locale)
	return errs
}

// FormatLocaleName returns the display name for locale (e.g. "Chinese - China").
func FormatLocaleName(locale string) string {
	name, _ := parseLocale(locale)
	return name
}

// GetUserInput reads user input from stdin.
// Prompt is written to stderr so stdout remains clean for redirects (e.g. compare >file).
func GetUserInput(prompt, defaultValue string) string {
	fmt.Fprint(os.Stderr, prompt)

	reader := bufio.NewReader(os.Stdin)
	text, _ := reader.ReadString('\n')
	text = strings.TrimSpace(text)

	if text == "" {
		return defaultValue
	}
	return text
}

// AnswerIsTrue indicates answer is a true value
func AnswerIsTrue(answer string) bool {
	answer = strings.ToLower(strings.TrimSpace(answer))
	if answer == "y" ||
		answer == "yes" ||
		answer == "t" ||
		answer == "true" ||
		answer == "on" ||
		answer == "1" {
		return true
	}
	return false
}

// AbbrevCommit returns abbrev commit id
func AbbrevCommit(oid string) string {
	if oidRegex.MatchString(oid) {
		return oid[:7]
	}
	return oid
}
