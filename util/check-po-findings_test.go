package util

import (
	"reflect"
	"slices"
	"testing"

	log "github.com/sirupsen/logrus"
)

func TestFormatFindingsMerge(t *testing.T) {
	key := FormatFindingKey{
		Path: "po/fr.po", Revision: "head-id", Locale: "fr", FirstLine: 2, LastLine: 6,
		MsgID: "%s", Phase: "translation", Rule: "format.argument-mismatch",
		Family: "c", Reason: "type", Argument: 1, Expected: "string", Actual: "int",
	}
	var set FormatFindings
	set.Add(FormatFinding{FormatFindingKey: key, Level: log.WarnLevel, Sources: []string{"history/native"}, NativeDetails: []string{"file:5: type\n  note"}})
	set.Add(FormatFinding{FormatFindingKey: key, Level: log.ErrorLevel, Sources: []string{"history/go"}, TargetGroups: []string{"old"}})
	set.Add(FormatFinding{FormatFindingKey: key, Level: log.WarnLevel, Sources: []string{"final/template"}, TargetGroups: []string{"old", "new"}})
	want := FormatFinding{FormatFindingKey: key, Level: log.ErrorLevel,
		Sources:      []string{"history/native", "history/go", "final/template"},
		TargetGroups: []string{"old", "new"}, NativeDetails: []string{"file:5: type\n  note"}}
	set.Add(want)
	if got := set.Ordered(); !reflect.DeepEqual(got, []FormatFinding{want}) {
		t.Fatalf("merged findings = %+v", got)
	}
}

func TestFormatFindingsIdentity(t *testing.T) {
	keys := []FormatFindingKey{
		{}, {Path: "second.po"}, {Revision: "second"}, {Snapshot: "second"},
		{Locale: "fr"}, {FirstLine: 1}, {LastLine: 2}, {HasContext: true},
		{HasContext: true, Context: "verb"}, {MsgID: "id"}, {MsgIDPlural: "ids"},
		{EntryInstance: 2}, {HasForm: true}, {HasForm: true, Form: 1},
		{Phase: "source"}, {Rule: "flags"}, {Family: "perl"}, {Reason: "missing"},
		{Argument: 1}, {Argument: 2}, {Variable: "HOME"}, {Occurrence: 2},
		{Expected: "int"}, {Actual: "string"},
	}
	var set FormatFindings
	for _, key := range keys {
		set.Add(FormatFinding{FormatFindingKey: key, Level: log.ErrorLevel})
	}
	if got := len(set.Ordered()); got != len(keys) {
		t.Fatalf("got %d findings, want %d", got, len(keys))
	}
}

func TestFormatFindingsOrder(t *testing.T) {
	keys := []FormatFindingKey{
		{Reason: "z"}, {Reason: "a"}, {Variable: "A"}, {Variable: "B"},
		{Argument: 2}, {Argument: 10}, {HasForm: true, Form: 1},
		{Rule: "z"}, {FirstLine: 2}, {Path: "b"},
	}
	var set FormatFindings
	for i, key := range slices.Backward(keys) {
		set.Add(FormatFinding{FormatFindingKey: key, Level: log.WarnLevel})
		if i == 2 {
			// A display pass must not invalidate the merge index.
			set.Ordered()
			set.Add(FormatFinding{FormatFindingKey: key, Level: log.ErrorLevel})
		}
	}
	keys[0], keys[1] = keys[1], keys[0] // equal sort fields keep insertion order
	for i, item := range set.Ordered() {
		if item.FormatFindingKey != keys[i] || (item.Level == log.ErrorLevel) != (i == 2) {
			t.Fatalf("finding %d = %+v", i, item)
		}
	}
}
