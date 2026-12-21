package cmd

import (
	"reflect"
	"testing"
)

func TestSplitCommitArgs(t *testing.T) {
	for _, tt := range []struct {
		dash                   int
		args, revisions, paths []string
	}{
		{-1, []string{"HEAD"}, []string{"HEAD"}, nil},
		{0, nil, nil, nil},
		{1, []string{"HEAD", "--"}, []string{"HEAD"}, []string{"--"}},
		{0, []string{"-1"}, []string{"-1"}, nil},
		{0, []string{"--all", "--grep=a/b"}, []string{"--all", "--grep=a/b"}, nil},
		{0, []string{"unknown-name", "fr.po"}, []string{"unknown-name", "fr.po"}, nil},
		{0, []string{"fr.po", "HEAD"}, nil, []string{"fr.po", "HEAD"}},
		{0, []string{"-1", "HEAD", "--", "--force"}, []string{"-1", "HEAD"}, []string{"--force"}},
		{0, []string{"--", "README"}, []string{}, []string{"README"}},
		{0, []string{"po/README", "--"}, []string{"po/README"}, []string{}},
	} {
		revs, paths := splitCommitArgs(tt.args, tt.dash)
		if !reflect.DeepEqual(revs, tt.revisions) || !reflect.DeepEqual(paths, tt.paths) {
			t.Errorf("splitCommitArgs(%q, %d) = %q, %q; want %q, %q",
				tt.args, tt.dash, revs, paths, tt.revisions, tt.paths)
		}
	}
}
