#!/bin/sh

test_description="test git-po-helper team"

. ./lib/test-lib.sh

HELPER="po-helper --no-special-gettext-versions"

test_expect_success "setup" '
	git clone "$PO_HELPER_TEST_REPOSITORY" workdir &&
	(
		cd workdir &&
		git switch po-2.31.1 &&
		test -f po/TEAMS
	)
'

test_expect_success "check syntax of po/TEAMS" '
	test_expect_code 1 git -C workdir $HELPER team --check >out 2>&1 &&
	make_user_friendly_and_stable_output <out >actual &&

	cat >expect <<-EOF &&
	ERROR: bad syntax at po/TEAMS:83 (unknown key "Respository"): Respository:    https://github.com/l10n-tw/git-po
	ERROR: bad syntax at po/TEAMS:84 (need two tabs between k/v): Leader:     Yi-Jyun Pan <pan93412 AT gmail.com>
	ERROR: team command failed
	EOF

	test_cmp expect actual
'

test_expect_success "fixed po/TEAMS" '
	(
		cd workdir &&

		sed -e "s/^Respository:/Repository:/" \
			-e "s/^Leader: 	/Leader:		/" <po/TEAMS >po/TEAMS.new &&
		mv po/TEAMS.new po/TEAMS
	) &&

	git -C workdir $HELPER team --check >out 2>&1 &&
	make_user_friendly_and_stable_output <out >actual &&

	cat >expect <<-EOF &&
	EOF

	test_cmp expect actual
'

test_expect_success "show teams" '
	git -C workdir $HELPER team >out &&
	make_user_friendly_and_stable_output <out >actual &&

	cat >expect <<-EOF &&
	bg (Bulgarian)
	ca (Catalan)
	de (German)
	el (Greek)
	es (Spanish)
	fr (French)
	id (Indonesian)
	it (Italian)
	ko (Korean)
	pl (Polish)
	pt_PT (Portuguese - Portugal)
	ru (Russian)
	sv (Swedish)
	tr (Turkish)
	vi (Vietnamese)
	zh_CN (Simplified Chinese)
	zh_TW (Traditional Chinese)
	EOF

	test_cmp expect actual
'

test_expect_success "show team leaders" '
	git -C workdir $HELPER team --leader >out &&
	make_user_friendly_and_stable_output <out >actual &&

	cat >expect <<-\EOF &&
	Alexander Shopov <ash@kambanaria.org>
	Jordi Mas <jmas@softcatala.org>
	Matthias Rüster <matthias.ruester@gmail.com>
	Jimmy Angelakos <vyruss@hellug.gr>
	Christopher Díaz <christopher.diaz.riv@gmail.com>
	Jean-Noël Avila <jn.avila@free.fr>
	Bagas Sanjaya <bagasdotme@gmail.com>
	Alessandro Menti <alessandro.menti@alessandromenti.it>
	Gwan-gyeong Mun <elongbug@gmail.com>
	Arusekk <arek_koz@o2.pl>
	Daniel Santos <hello@brighterdan.com>
	Dimitriy Ryazantcev <DJm00n@mail.ru>
	Peter Krefting <peter@softwolves.pp.se>
	Emir SARI <bitigchi@me.com>
	Trần Ngọc Quân <vnwildman@gmail.com>
	Jiang Xin <worldhello.net@gmail.com>
	Yi-Jyun Pan <pan93412@gmail.com>
	EOF

	test_cmp expect actual
'

test_expect_success "show team members" '
	git -C workdir $HELPER team --members >out &&
	make_user_friendly_and_stable_output <out >actual &&

	cat >expect <<-EOF &&
	Alex Henrie <alexhenrie24@gmail.com>
	Ralf Thielow <ralf.thielow@gmail.com>
	Phillip Szelat <phillip.szelat@gmail.com>
	Sébastien Helleu <flashcode@flashtux.org>
	Changwoo Ryu <cwryu@debian.org>
	Sihyeon Jang <uneedsihyeon@gmail.com>
	insolor <insolor@gmail.com>
	Nguyễn Thái Ngọc Duy <pclouds@gmail.com>
	Ray Chen <oldsharp@gmail.com>
	依云 <lilydjwg@gmail.com>
	Fangyi Zhou <me@fangyi.io>
	Franklin Weng <franklin@goodhorse.idv.tw>
	EOF

	test_cmp expect actual
'

test_expect_success "show all team members (leader + members)" '
	git -C workdir $HELPER team --all >out &&
	make_user_friendly_and_stable_output <out >actual &&

	cat >expect <<-EOF &&
	Alexander Shopov <ash@kambanaria.org>
	Jordi Mas <jmas@softcatala.org>
	Alex Henrie <alexhenrie24@gmail.com>
	Matthias Rüster <matthias.ruester@gmail.com>
	Ralf Thielow <ralf.thielow@gmail.com>
	Phillip Szelat <phillip.szelat@gmail.com>
	Jimmy Angelakos <vyruss@hellug.gr>
	Christopher Díaz <christopher.diaz.riv@gmail.com>
	Jean-Noël Avila <jn.avila@free.fr>
	Sébastien Helleu <flashcode@flashtux.org>
	Bagas Sanjaya <bagasdotme@gmail.com>
	Alessandro Menti <alessandro.menti@alessandromenti.it>
	Gwan-gyeong Mun <elongbug@gmail.com>
	Changwoo Ryu <cwryu@debian.org>
	Sihyeon Jang <uneedsihyeon@gmail.com>
	Arusekk <arek_koz@o2.pl>
	Daniel Santos <hello@brighterdan.com>
	Dimitriy Ryazantcev <DJm00n@mail.ru>
	insolor <insolor@gmail.com>
	Peter Krefting <peter@softwolves.pp.se>
	Emir SARI <bitigchi@me.com>
	Trần Ngọc Quân <vnwildman@gmail.com>
	Nguyễn Thái Ngọc Duy <pclouds@gmail.com>
	Jiang Xin <worldhello.net@gmail.com>
	Ray Chen <oldsharp@gmail.com>
	依云 <lilydjwg@gmail.com>
	Fangyi Zhou <me@fangyi.io>
	Yi-Jyun Pan <pan93412@gmail.com>
	Franklin Weng <franklin@goodhorse.idv.tw>
	EOF

	test_cmp expect actual
'

test_expect_success "prepare team aliases and a team without a leader" '
	git init aliases &&
	mkdir aliases/po &&
	cat >aliases/po/TEAMS <<-EOF &&
	Language:	aa (First)
	Leader:		Old <old AT example.org>
	Members:	Member <member AT example.org>
	Language:	bb (Second)
	Members:	Other <other AT example.org>
	EOF
	cat >original <<-EOF &&
	Old <old@example.org>
	Member <member@example.org>
	Other <other@example.org>
	EOF
	echo "Leader <new@example.org> <old@example.org>" >root-map &&
	echo "File <file@example.org> <old@example.org>" >aliases/extra &&
	echo "Blob <blob@example.org> <old@example.org>" >blob-map &&
	blob=$(git -C aliases hash-object -w --stdin <blob-map)
'

test_expect_success "missing sources warn once only when displaying contacts" '
	git -C aliases $HELPER team --all >actual 2>err &&
	test_cmp original actual &&
	test_line_count = 1 err &&
	grep "no usable mailmap" err &&
	git -C aliases $HELPER team --no-use-mailmap --all >actual 2>err &&
	test_cmp original actual &&
	test_must_be_empty err &&
	git -C aliases $HELPER team --check 2>err &&
	test_must_be_empty err &&
	git -C aliases $HELPER team >actual 2>err &&
	test_must_be_empty err
'

test_expect_success "configured sources work independently of the root mailmap" '
	git -C aliases -c mailmap.file=extra $HELPER team -l >actual 2>err &&
	test_must_be_empty err &&
	echo "File <file@example.org>" >expect &&
	test_cmp expect actual &&
	git -C aliases -c mailmap.blob="$blob" $HELPER team -l >actual 2>err &&
	test_must_be_empty err &&
	echo "Blob <blob@example.org>" >expect &&
	test_cmp expect actual &&
	git -C aliases -c mailmap.file=missing -c mailmap.blob=HEAD:missing \
		$HELPER team -a >actual 2>err &&
	test_cmp original actual &&
	test_line_count = 1 err &&
	grep "no usable mailmap" err
'

test_expect_success "mapping preserves language headings, member selection and order" '
	cp root-map aliases/.mailmap &&
	git -C aliases $HELPER team -m >actual 2>err &&
	test_must_be_empty err &&
	echo "Member <member@example.org>" >expect &&
	test_cmp expect actual &&
	echo "Mapped <member@example.org>" >>aliases/.mailmap &&
	git -C aliases $HELPER team -a -L >actual 2>err &&
	test_must_be_empty err &&
	{
		echo "# aa (First):" &&
		printf "\\t%s\\n" "Leader <new@example.org>" "Mapped <member@example.org>" &&
		echo "# bb (Second):" &&
		printf "\\t%s\\n" "Other <other@example.org>"
	} >expect &&
	test_cmp expect actual &&
	git -C aliases $HELPER team -a --no-use-mailmap >actual 2>err &&
	test_cmp original actual &&
	test_must_be_empty err
'

test_expect_success "Git resolves conflicting mailmap sources" '
	git -C aliases -c mailmap.blob="$blob" -c mailmap.file=extra \
		$HELPER team -a >actual 2>err &&
	test_must_be_empty err &&
	git -C aliases -c mailmap.blob="$blob" -c mailmap.file=extra \
		check-mailmap --stdin <original >expect &&
	test_cmp expect actual
'

test_expect_success "bare repositories default to HEAD:.mailmap and honor overrides" '
	git -C aliases add .mailmap po/TEAMS &&
	git -C aliases commit -m "Record team and aliases" &&
	git clone --bare aliases bare.git &&
	(
		GIT_DIR="$PWD/bare.git" &&
		export GIT_DIR &&
		cd bare.git &&
		cp -R ../aliases/po . &&
		cp ../root-map .mailmap &&
		git $HELPER team -m >actual 2>err &&
		test_must_be_empty err &&
		echo "Mapped <member@example.org>" >expect &&
		test_cmp expect actual &&
		override=$(git hash-object -w --stdin <../blob-map) &&
		git -c mailmap.blob="$override" $HELPER team -l >actual 2>err &&
		test_must_be_empty err &&
		echo "Blob <blob@example.org>" >expect &&
		test_cmp expect actual &&
		git -c mailmap.blob=HEAD:missing $HELPER team -a >actual 2>err &&
		test_line_count = 1 err &&
		grep "no usable mailmap" err &&
		test_cmp ../original actual
	)
'

test_expect_success "an exported tree uses its mailmap without creating a repository there" '
	mkdir exported scratch &&
	git -C aliases archive HEAD >export.tar &&
	(
		GIT_CEILING_DIRECTORIES="$PWD" &&
		TMPDIR="$PWD/scratch" &&
		export GIT_CEILING_DIRECTORIES TMPDIR &&
		cd exported &&
		tar -xf ../export.tar &&
		test_must_fail git rev-parse --git-dir &&
		git $HELPER team -a >actual 2>err &&
		test_must_be_empty err &&
		git -C ../aliases check-mailmap --stdin <../original >expect &&
		test_cmp expect actual &&
		test_path_is_missing .git &&
		test_dir_is_empty "$TMPDIR" &&
		git $HELPER team -a --no-use-mailmap >actual 2>err &&
		test_must_be_empty err &&
		test_cmp ../original actual
	)
'

test_expect_success "team keeps Git trace separate from mailmap diagnostics" '
	GIT_TRACE=1 GIT_TRACE2_EVENT=1 git -C aliases $HELPER team -l >actual 2>err &&
	grep "trace: .*check-mailmap" err &&
	test_grep ! "WARNING: git check-mailmap" err &&
	echo "Leader <new@example.org>" >expect &&
	test_cmp expect actual
'

test_expect_success "team warns about an invalid blob while using the valid worktree map" '
	git -C aliases -c mailmap.blob=HEAD $HELPER team -l >actual 2>err &&
	test_line_count = 1 err &&
	grep "mailmap is not a blob" err &&
	echo "Leader <new@example.org>" >expect &&
	test_cmp expect actual
'

test_expect_success "failed or incomplete mapping falls back to the entire original batch" '
	mkdir bin &&
	write_script bin/git <<-\EOF &&
	if test "$1" = check-mailmap
	then
		echo "Partial <partial@example.org>"
		echo "fatal: test mailmap failure" >&2
		exit "$MAP_STATUS"
	fi
	exec "$REAL_GIT" "$@"
	EOF
	(
		REAL_GIT=$(command -v git) &&
		PATH="$PWD/bin:$PATH" &&
		export REAL_GIT PATH MAP_STATUS &&
		cd aliases &&
		for MAP_STATUS in 0 1
		do
			git-po-helper --no-special-gettext-versions team -a >actual 2>err &&
			test_cmp ../original actual &&
			test_line_count = 1 err &&
			grep "git check-mailmap" err || return 1
		done &&
		grep "fatal: test mailmap failure" err
	)
'

test_expect_success 'duplicate team declarations use physical line numbers' '
	mkdir po &&
	cat >po/TEAMS <<-\EOF &&
	Language:	pt_BR
	Leader:		One <one@example.org>
	Members:	Two <two@example.org>
	EOF
	printf "\t\tThree <three@example.org>\n" >>po/TEAMS &&
	cat >>po/TEAMS <<-\EOF &&
	Leader:		Four <four@example.org>
	Repository:	first
	Repository:	second
	Language:	PT-br (Brazilian Portuguese)
	EOF
	test_expect_code 1 git-po-helper team --check >out 2>&1 &&
	test_grep "TEAMS:5 (duplicate Leader)" out &&
	test_grep "TEAMS:7 (duplicate Repository)" out &&
	test_grep "TEAMS:8 (duplicate language .*pt_BR" out
'

test_done
