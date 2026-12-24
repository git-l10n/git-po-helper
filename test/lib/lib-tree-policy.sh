setup_tree () {
	git init "$@" &&
	mkdir po &&
	printf "%s\n" "*.po filter=gettext-no-location" "it.po -filter" "ko.po -filter" >po/.gitattributes &&
	cat >po/fr.po <<-\EOF &&
	msgid ""
	msgstr ""
	"Project-Id-Version: Git\n"
	"Language: fr\n"
	"Content-Transfer-Encoding: 8bit\n"
	"Content-Type: text/plain; charset=UTF-8\n"

	msgid "hello"
	msgstr "bonjour"
	EOF
	sed "s/Language: fr/Language: it/" po/fr.po >po/it.po &&
	sed "s/Language: fr/Language: ko/" po/fr.po >po/ko.po &&
	git add po &&
	git commit -m base &&
	git tag base
}

check_range () {
	expected=$1 &&
	shift &&
	base=$(git rev-parse base) &&
	head=$(git rev-parse HEAD) &&
	test_expect_code "$expected" git-po-helper check-commits --pot-file=no --github-action-event=pull_request_target "$@" -- "$base..$head" >out 2>&1
}

save_tree () {
	git add -A po &&
	git commit -s -m "l10n: update"
}
