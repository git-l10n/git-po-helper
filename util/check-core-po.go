package util

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"

	log "github.com/sirupsen/logrus"
)

// Drop temporary names from filesystem errors and copy-only parser offsets.
func coreIOError(err error) error {
	if e, ok := errors.AsType[*os.PathError](err); ok {
		return e.Err
	}
	return err
}

// During msgcat recovery even the "original" input is the msgmerge copy.
var coreParseOffset = regexp.MustCompile(` at (copy |original )?line [0-9]+`)

// CheckCorePoFile checks syntax of "po/xx.po" against "po/git-core.pot"
func CheckCorePoFile(locale, poFile string) CheckResult {
	s := &checkSession{invocation: new(CheckInvocation)}
	return s.checkCorePoFile(locale, poFile)
}

func (s *checkSession) checkCorePoFile(locale, poFile string) (result CheckResult) {
	var (
		assessment poAssessment
		prompt     = diagnosticLine(catalogPrompt(poFile, "")) + coreSuffix
		errs       []string
		infos      []string
	)

	defer func() {
		const coreTitle = "Core PO vs git-core.pot"
		if len(infos) > 0 {
			ReportSection(coreTitle, true, log.InfoLevel, prompt, infos...)
		}
		if len(errs) > 0 {
			outputFor(result).reportResultMessages(coreTitle, log.ErrorLevel, prompt, errs, true)
		}
		assessment.reportCatalog(prompt, prompt, coreTitle)
	}()

	localeErrs := ValidateLocale(locale)
	for _, e := range localeErrs {
		errs = append(errs, e.Error())
	}
	if len(localeErrs) > 0 {
		currentPOFile().count("format", "core.locale", log.ErrorLevel, len(localeErrs))
		return CheckFailed
	}

	msgs, ok := genCorePot()
	if !ok {
		errs = append(errs, msgs...)
		return currentPOFile().executionError("core")
	}
	if len(msgs) > 0 {
		infos = append(infos, msgs...)
	}
	if f := currentPOFile(); f != nil && f.core != nil {
		// Statistics must describe the original catalog, even when msgmerge
		// fills missing entries or fails before the copy can be checked.
		if data, err := os.ReadFile(filepath.Join(PoDir, CorePot)); err == nil {
			if pot, err := parseCatalogWithWarnings(data, true, false, func(string, ...any) {}); err == nil {
				f.core.measure(pot, s.invocation.poReport.coreSource)
			}
		}
	}

	original, err := os.ReadFile(poFile)
	if err != nil {
		errs = append(errs, err.Error())
		return currentPOFile().executionError("core")
	}

	fout, err := os.CreateTemp("", "tmp-core-po")
	if err != nil {
		errs = append(errs,
			fmt.Sprintf("fail to create tmpfile: %s", coreIOError(err)))
		return currentPOFile().executionError("core")
	}
	defer os.Remove(fout.Name())
	_, err = fout.Write(original)
	if closeErr := fout.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		errs = append(errs,
			fmt.Sprintf("fail to copy %s to tmpfile: %s", poFile, coreIOError(err)))
		return currentPOFile().executionError("core")
	}

	cmd := exec.Command("msgmerge",
		"--add-location=file",
		"--backup=off",
		"-U",
		fout.Name(),
		filepath.Join(PoDir, CorePot))
	if err = cmd.Run(); err != nil {
		errs = append(errs,
			fmt.Sprintf("fail to update core po file: %s", err))
		return currentPOFile().executionError("core")
	}

	native := collectPoSyntax(fout.Name())
	assessment.native = native
	data, err := os.ReadFile(fout.Name())
	if s.formatsEnabled() {
		if err != nil {
			assessment.extractionErr = fmt.Errorf("fail to read core PO: %s", coreIOError(err))
			assessment.status = CheckError
		} else {
			// Keep the original project path, but report the copy independently.
			assessment = s.assessFormats(native, &FileRevision{File: poFile}, locale, data)
			if assessment.extractionErr != nil {
				assessment.extractionErr = errors.New(coreParseOffset.ReplaceAllString(assessment.extractionErr.Error(), ""))
			}
		}
	}
	assessment.core = newCoreLocations(original, data, fout.Name())
	return native.status.Merge(assessment.status)
}

// genCorePot will generate "po/git-core.pot"
func genCorePot() ([]string, bool) {
	var (
		corePotFile    = filepath.Join(PoDir, CorePot)
		err            error
		localizedFiles = []string{
			"builtin/checkout.c",
			"builtin/clone.c",
			"builtin/index-pack.c",
			"builtin/push.c",
			"builtin/reset.c",
			"remote.c",
			"wt-status.c",
		}
		cmdArgs []string
		cmd     *exec.Cmd
		msgs    []string
	)

	cmd = exec.Command("make", "-n", "po/git-core.pot")
	if err = cmd.Run(); err == nil {
		cmdArgs = []string{"make", "po/git-core.pot"}
		log.Debugf(`creating %s: %s`, corePotFile, strings.Join(cmdArgs, " "))
		cmd = exec.Command(cmdArgs[0], cmdArgs[1:]...)
		if err = cmd.Run(); err != nil {
			msgs = append(msgs,
				fmt.Sprintf(`fail to create "%s": %s`,
					corePotFile, err))
			return msgs, false
		} else {
			return msgs, true
		}
	}

	cmdArgs = []string{
		"xgettext",
		"--force-po",
		"--add-comments=TRANSLATORS:",
		"--package-name=Git",
		"--msgid-bugs-address",
		"Git Mailing List <git@vger.kernel.org>",
		"--language=C",
		"--keyword=_",
		"--keyword=N_",
		"--keyword='Q_:1,2'",
		"-o",
		corePotFile,
	}
	cmdArgs = append(cmdArgs, localizedFiles...)
	log.Debugf(`creating %s: %s`, corePotFile, "xgettext ...")
	cmd = exec.Command(cmdArgs[0], cmdArgs[1:]...)
	if err := cmd.Run(); err != nil {
		msgs = append(msgs,
			fmt.Sprintf(`fail to create "%s": %s`,
				corePotFile, err))
		os.Remove(corePotFile)
		return msgs, false
	}
	return msgs, true
}
