package util

import "testing"

func TestFixedPathInPo(t *testing.T) {
	msgs, _ := checkTyposInPoEntry("ga", "use .gitattributes only from the index", "bain úsáid as .gitattributs ach ón innéacs")
	if len(msgs) != 4 || msgs[0] != `fixed path: expected ".gitattributes", found ".gitattributs"` {
		t.Fatalf("expected one diagnostic for the misspelled filename: %q", msgs)
	}
}

func TestFixedPathWithKoreanParticle(t *testing.T) {
	for _, tc := range []struct {
		source, target, observed string
	}{
		{"read .gitattributes in working directory", "작업 폴더의 .gitattributes를 읽습니다", ""},
		{"use .gitattributes only from the index", "인덱스에서만 .gitattributes를 사용합니다", ""},
		{"read .gitattributes", "작업 폴더의 .gitattributesx를 읽습니다", ".gitattributesx를"},
		{"read .gitattributes", "작업 폴더의 '.gitattributes를' 읽습니다", ".gitattributes를"},
	} {
		f := typoForm{locale: "ko", source: tc.source, target: tc.target}
		got := compareTypoFields(f, fixedPathFields(f), nil)
		if tc.observed == "" && len(got) != 0 || tc.observed != "" && (len(got) != 1 || got[0].observed != tc.observed) {
			t.Errorf("%q: got %+v, want %q", tc.target, got, tc.observed)
		}
	}
}

func TestFixedPathFields(t *testing.T) {
	for _, tc := range []struct {
		src, dst string
		want     [][2]string
	}{
		{"read .gitattributes", "lire .gitattributs", [][2]string{{".gitattributes", ".gitattributs"}}},
		{"read .gitattributes", "lire les attributs", [][2]string{{".gitattributes", ""}}},
		{"check .git/objects/info/alternates", "vérifier .git/objets/info/alternatives", [][2]string{{"objects", "objets"}, {"alternates", "alternatives"}}},
		{"check .git/objects/info/alternates", "vérifier .git/objects/info", [][2]string{{"alternates", ""}}},
		{"<directory>/.git/", "<目录>/.gti/", [][2]string{{".git", ".gti"}}},
		{"<directory>/.git/", "<répertoire>/.git/", nil},
		{"read <dir>/.gitattributes.", "读取 <目录>/.gitattributes。", nil},
		{"version.gitattributes and .gitattributes.example", "texte libre", nil},
		{"read .gitattributes and check .git/objects/info/alternates", "检查 .git/objects/info/alternates，再读取 .gitattributes", nil},
		{"read .gitattributes", "lire .gitattr ou .gitattrib", nil},
	} {
		f := typoForm{source: tc.src, target: tc.dst}
		got := compareTypoFields(f, fixedPathFields(f), nil)
		if len(got) != len(tc.want) {
			t.Errorf("%q -> %q: %+v, want %v", tc.src, tc.dst, got, tc.want)
			continue
		}
		for i, want := range tc.want {
			if got[i].expected != want[0] || got[i].observed != want[1] {
				t.Errorf("%q -> %q: %+v, want %v", tc.src, tc.dst, got[i], want)
			}
		}
	}
}
