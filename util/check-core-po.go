package util

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	log "github.com/sirupsen/logrus"
)

// CheckCorePoFile checks syntax of "po/xx.po" against "po/git-core.pot"
func CheckCorePoFile(locale, poFile string) CheckResult {
	s := &checkSession{invocation: new(CheckInvocation)}
	return s.checkCorePoFile(locale, poFile)
}

func (s *checkSession) checkCorePoFile(locale, poFile string) CheckResult {
	var (
		assessment poAssessment
		prompt     = fmt.Sprintf("[%s.po (core)]", locale)
		errs       []string
		infos      []string
	)

	defer func() {
		const coreTitle = "Core PO vs git-core.pot"
		if len(infos) > 0 {
			ReportSection(coreTitle, true, log.InfoLevel, prompt, infos...)
		}
		if len(errs) > 0 {
			ReportSection(coreTitle, false, log.InfoLevel, prompt, errs...)
		}
		assessment.reportCompatibility(prompt)
	}()

	localeErrs := ValidateLocale(locale)
	for _, e := range localeErrs {
		errs = append(errs, e.Error())
	}
	if len(localeErrs) > 0 {
		return CheckFailed
	}

	msgs, ok := genCorePot()
	if !ok {
		errs = append(errs, msgs...)
		return CheckError
	}
	if len(msgs) > 0 {
		infos = append(infos, msgs...)
	}

	fin, err := os.Open(poFile)
	if err != nil {
		errs = append(errs, err.Error())
		return CheckError
	}
	defer fin.Close()

	fout, err := os.CreateTemp("", "tmp-core-po")
	if err != nil {
		errs = append(errs,
			fmt.Sprintf("fail to create tmpfile: %s", err))
		return CheckError
	}
	defer os.Remove(fout.Name())
	_, err = io.Copy(fout, fin)
	if closeErr := fout.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		errs = append(errs,
			fmt.Sprintf("fail to copy %s to tmpfile: %s", poFile, err))
		return CheckError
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
		return CheckError
	}

	native := collectPoSyntax(fout.Name())
	if s.formatsEnabled() {
		data, err := os.ReadFile(fout.Name())
		if err != nil {
			assessment.extractionErr = err
			assessment.status = CheckError
		} else {
			// Keep the original project path, but report the copy independently.
			assessment = s.assessFormats(native, &FileRevision{File: poFile}, locale, data)
		}
	}
	msgs, syntax := native.messages()
	if syntax == CheckPassed {
		infos = append(infos, msgs...)
	} else {
		errs = append(errs, msgs...)
	}
	return syntax.Merge(assessment.status)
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
