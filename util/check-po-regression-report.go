package util

import (
	"fmt"

	log "github.com/sirupsen/logrus"
)

func (c translationCoverage) String() string {
	return fmt.Sprintf("missing=%d fuzzy=%d empty=%d partial=%d complete=%d unknown=%d extra=%d rewritten=%d",
		c.states[translationMissing], c.states[translationFuzzy], c.states[translationEmpty], c.states[translationPartial], c.states[translationComplete], c.states[translationUnknown], c.extra, c.rewritten)
}

func (task *regressionTask) report(prompt string) {
	d := task.delta
	if d == nil {
		return
	}
	if d.unavailable != "" {
		reportDiagnostics("Translation statistics", log.WarnLevel, reportAlways, prompt, []diagnostic{{Message: "Comparison unavailable in part: " + diagnosticLine(d.unavailable)}})
	}
	if d.currentOnly {
		log.Infof("%s Translation coverage H: %s", prompt, d.after)
		return
	}
	log.Infof("%s Translation coverage M: %s", prompt, d.before)
	log.Infof("%s Translation coverage H: %s", prompt, d.after)
	if d.before.states[translationUnknown]+d.after.states[translationUnknown] == 0 {
		log.Debugf("%s Translation matrix M -> H: %v", prompt, d.matrix)
	} else {
		log.Infof("%s Full translation matrix unavailable", prompt)
	}
	log.Infof("%s Translation changes: completed=%d modified=%d regressions=%d", prompt, d.completed, d.modified, len(d.findings))
	if d.review != "" {
		reportDiagnostics("Translation review", log.ErrorLevel, reportAlways, prompt, []diagnostic{{Message: "review_required: " + d.review + "; verify the plural forms before merging."}})
	}
	for _, f := range d.findings {
		level := log.WarnLevel
		if f.rule == "translation.lost" {
			level = log.ErrorLevel
		}
		message := fmt.Sprintf("%s M:%d H:%d", f.rule, f.beforeLine, f.afterLine)
		if len(f.forms) > 0 {
			message += fmt.Sprintf(" forms=%v", f.forms)
		}
		if f.key.hasContext {
			message += fmt.Sprintf(" msgctxt=%q", truncateMsgid(f.key.context, 60))
		}
		message += fmt.Sprintf(" msgid=%q", truncateMsgid(f.key.id, 100))
		reportDiagnostics("Translation regression", level, reportAlways, prompt, []diagnostic{{Message: message}})
	}
}
