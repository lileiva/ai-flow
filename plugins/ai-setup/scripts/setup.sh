#!/bin/sh
# Carries out the steps of the setup skill that touch git and GitHub, so the
# rules that keep them safe live in one tested place: `start` checks that a
# pull request can be opened before it creates the recipe's branch, and
# `publish` opens exactly one pull request from that branch, only after the
# recipe's checks report what its mode expects. Nothing here pushes another
# branch, merges, or changes GitHub settings.
set -eu

usage='usage: setup.sh show|start <recipe-id> [--enforce] | check | diff | publish <title> (body on stdin)'

here=$(CDPATH='' cd -- "$(dirname -- "$0")" && pwd -P)
root=$(dirname -- "$here")

die() {
	code=$1
	shift
	echo "setup.sh: $*" >&2
	exit "$code"
}

launcher() {
	sh "$here/ai-setup" "$@"
}

# text <expr> <file>: the JSON string the expression selects, unquoted; the
# launcher's query exits 3 when nothing is there.
text() {
	value=$(launcher query "$1" "$2") || return
	value=${value#\"}
	printf '%s\n' "${value%\"}"
}

# items <expr> <file>: the strings of a JSON list, one per line.
items() {
	n=0
	while item=$(text "$1[$n]" "$2") || { [ $? -eq 3 ] && return 0; exit 1; }; do
		printf '%s\n' "$item"
		n=$((n + 1))
	done
}

recipe_ids() {
	for manifest in "$root"/packs/*/recipes/*/recipe.json; do
		recipe_dir=${manifest%/recipe.json}
		echo "$(basename -- "$(dirname -- "$(dirname -- "$recipe_dir")")")/$(basename -- "$recipe_dir")"
	done
}

# joined <lines>: the lines on one line, separated by spaces.
joined() {
	printf '%s\n' "$1" | tr '\n' ' ' | sed 's/ $//'
}

recipe_list() {
	joined "$(recipe_ids)"
}

# resolve <id>: sets recipe (the full id), dir and manifest from a full id
# (pack/name) or a name alone.
resolve() {
	recipe='' dir=''
	for id in $(recipe_ids); do
		case $1 in
		"$id" | "${id#*/}") ;;
		*) continue ;;
		esac
		[ -z "$recipe" ] || die 2 "recipe $1 is ambiguous ($recipe or $id); give the full id"
		recipe=$id dir=$root/packs/${id%%/*}/recipes/${id#*/}
	done
	[ -n "$recipe" ] || die 2 "unknown recipe $1; the recipes are: $(recipe_list)"
	manifest=$dir/recipe.json
}

# recipe_args <args>: reads `<recipe-id> [--enforce]` into the recipe and
# enforce.
recipe_args() {
	requested='' enforce=''
	for arg do
		case $arg in
		--enforce) enforce=1 ;;
		-*) die 2 "unknown option $arg; $usage" ;;
		*)
			[ -z "$requested" ] || die 2 "one recipe at a time; $usage"
			requested=$arg
			;;
		esac
	done
	[ -n "$requested" ] || die 2 "name a recipe: $(recipe_list); $usage"
	resolve "$requested"
	modes=$(items .modes "$manifest")
	fixes=$(items .fixes "$manifest")
}

has_mode() {
	printf '%s\n' "$modes" | grep -qx "$1"
}

# A recipe with both modes goes in advisory first and is enforced in a later
# pull request, so each mode has its own branch.
two_modes() {
	has_mode advisory && has_mode enforce
}

# branch_for <mode>: the branch of the recipe in that mode.
branch_for() {
	base=$(text .branch "$manifest")
	if two_modes; then echo "$base-$1"; else echo "$base"; fi
}

# on_recipe_branch: sets the recipe and its mode from the current branch,
# which start named after them.
on_recipe_branch() {
	branch=$(git symbolic-ref --quiet --short HEAD) || branch=''
	for candidate in $(recipe_ids); do
		resolve "$candidate"
		[ "$(text .scope "$manifest")" = in-repo ] || continue
		modes=$(items .modes "$manifest")
		for mode in $modes; do
			if [ "$branch" = "$(branch_for "$mode")" ]; then
				fixes=$(items .fixes "$manifest")
				return
			fi
		done
	done
	die 1 "not on a recipe branch (on ${branch:-a detached HEAD}); run start first"
}

default_branch() {
	default=$(gh repo view --json defaultBranchRef --jq .defaultBranchRef.name) && [ -n "$default" ] ||
		die 1 "cannot read the repository's default branch with gh repo view"
}

# audit_fixes: runs the recipe's checks offline into $tmp/report.json and
# $tmp/report.md.
audit_fixes() {
	set --
	for fix in $fixes; do
		set -- "$@" --check "$fix"
	done
	launcher audit "$PWD" --offline "$@" --json "$tmp/report.json" --md "$tmp/report.md"
}

# status_of <check-id>: the check's status in the report; missing when its
# pack was not detected.
status_of() {
	n=0
	while checked=$(text ".checks[$n].id" "$tmp/report.json"); do
		if [ "$checked" = "$1" ]; then
			text ".checks[$n].status" "$tmp/report.json"
			return
		fi
		n=$((n + 1))
	done
	echo missing
}

# expected <mode> <check-id>: the status the recipe expects from the check
# in that mode; fails when the mode expects nothing of it.
expected() {
	text ".expect.$1[\"$2\"]" "$manifest"
}

# meets <mode>: whether every check the mode names reports what it expects.
meets() {
	for fix in $fixes; do
		want=$(expected "$1" "$fix") || continue
		[ "$(status_of "$fix")" = "$want" ] || return 1
	done
}

print_statuses() {
	for fix in $fixes; do
		if want=$(expected "$mode" "$fix"); then
			echo "$fix: $(status_of "$fix"), want $want"
		fi
	done
}

print_templates() {
	n=0
	while source=$(text ".templates[$n].source" "$manifest"); do
		target=$(text ".templates[$n].target" "$manifest")
		for_mode=$(text ".templates[$n].mode" "$manifest") || for_mode=$mode
		[ "$for_mode" != "$mode" ] || echo "template: $dir/$source -> $target"
		n=$((n + 1))
	done
}

require_gh() {
	command -v gh >/dev/null 2>&1 || die 1 "gh is not installed; install the GitHub CLI and run gh auth login"
	gh auth status >/dev/null 2>&1 || die 1 "gh is not signed in; run gh auth login, then run the skill again"
}

# open_pull_request: the URL of the open pull request from the branch, if any.
open_pull_request() {
	gh pr list --head "$branch" --state open --json url --jq '.[].url' ||
		die 1 "cannot list the open pull requests with gh pr list"
}

with_temp_dir() {
	tmp=$(mktemp -d)
	trap 'rm -rf "$tmp"' EXIT
}

# judge: runs the recipe's checks and prints their statuses; when they do
# not report what the mode wants it prints the report, evidence included,
# and fails.
judge() {
	audit_fixes
	print_statuses
	if ! meets "$mode"; then
		cat "$tmp/report.md"
		return 1
	fi
}

run_show() {
	recipe_args "$@"
	echo "recipe: $recipe"
	echo "title: $(text .title "$manifest")"
	echo "scope: $(text .scope "$manifest")"
	echo "modes: $(joined "$modes")"
	echo "fixes: $(joined "$fixes")"
	echo "instructions: $dir/RECIPE.md"
	if [ -f .ai-flow.json ]; then
		echo "ai-flow: .ai-flow.json found; offer /ai-flow:flow-new"
	fi
}

run_start() {
	recipe_args "$@"
	[ "$(text .scope "$manifest")" = in-repo ] ||
		die 2 "$recipe is out of repository: its instructions in $dir/RECIPE.md are for a human, and nothing in the repository changes"

	require_gh
	prefix=$(git rev-parse --show-prefix 2>/dev/null) || die 1 "not in a git repository; run the skill from the root of the repository"
	[ -z "$prefix" ] || die 1 "run the skill from the root of the repository, not from $prefix"
	[ -z "$(git status --porcelain)" ] || die 1 "the working tree has uncommitted changes; commit or stash them first"
	default_branch
	[ "$(git symbolic-ref --quiet --short HEAD)" = "$default" ] || die 1 "switch to $default, the default branch, first"
	ahead=$(git rev-list --count "refs/remotes/origin/$default..HEAD" 2>/dev/null) ||
		die 1 "origin/$default is unknown; run git fetch origin first"
	[ "$ahead" -eq 0 ] || die 1 "$default has $ahead commits not on origin; push them or drop them first"

	with_temp_dir
	audit_fixes
	if [ -n "$enforce" ]; then
		has_mode enforce || die 2 "$recipe has no enforce mode"
		mode=enforce
	elif two_modes; then
		if meets advisory; then mode=enforce; else mode=advisory; fi
	else
		mode=$(printf '%s\n' "$modes" | head -n 1)
	fi
	if meets "$mode" || { [ "$mode" = advisory ] && meets enforce; }; then
		print_statuses
		echo "nothing to do: the repository already meets $recipe"
		return
	fi

	branch=$(branch_for "$mode")
	open=$(open_pull_request)
	[ -z "$open" ] || die 1 "a pull request for $branch is already open: $open"
	if git show-ref --verify --quiet "refs/heads/$branch"; then
		die 1 "branch $branch already exists. If its pull request was merged on GitHub, $default here is out of date, because start never fetches: run git pull (or git switch $default && git pull) and run the skill again. Otherwise finish $branch or delete it first"
	fi

	git switch -c "$branch"
	echo "recipe: $recipe"
	echo "instructions: $dir/RECIPE.md"
	echo "mode: $mode"
	echo "branch: $branch (from $default)"
	print_templates
	print_statuses
}

run_check() {
	[ $# -eq 0 ] || die 2 "$usage"
	on_recipe_branch
	with_temp_dir
	judge || die 1 "the checks do not report what $recipe wants in $mode mode yet"
	echo "check passed: $recipe in $mode mode"
}

# run_diff shows the change on the branch, new files included, without
# staging anything.
run_diff() {
	[ $# -eq 0 ] || die 2 "$usage"
	on_recipe_branch
	git status --short
	git diff HEAD
	git ls-files --others --exclude-standard | while IFS= read -r file; do
		git diff --no-index -- /dev/null "$file" || true
	done
}

# run_publish <title>, with the body on stdin: commits the change, pushes
# the recipe's branch and opens its one pull request, only when the checks
# pass and no pull request from the branch is open.
run_publish() {
	[ $# -eq 1 ] || die 2 "$usage"
	title=$1
	case $title in
	'' | '<'*) die 2 "write the pull request's title in place of the placeholder" ;;
	esac
	with_temp_dir
	cat >"$tmp/body.md"
	if ! grep -q '[^[:space:]]' "$tmp/body.md" || grep -qx '<pull request body>' "$tmp/body.md"; then
		die 2 "write the pull request's body in place of the placeholder"
	fi
	on_recipe_branch
	require_gh
	default_branch
	[ "$branch" != "$default" ] || die 1 "$branch is the default branch; nothing is pushed to it"
	judge || die 1 "the checks do not report what $recipe wants in $mode mode; no pull request"
	open=$(open_pull_request)
	[ -z "$open" ] || die 1 "a pull request for $branch is already open: $open; nothing published"

	if [ -n "$(git status --porcelain)" ]; then
		git add --all
		git commit --quiet -m "$title"
	fi
	[ "$(git rev-list --count "refs/remotes/origin/$default..HEAD")" -gt 0 ] ||
		die 1 "$branch has no change over origin/$default; nothing to propose"
	git push --quiet -u origin "refs/heads/$branch"
	gh pr create --base "$default" --head "$branch" --title "$title" --body-file "$tmp/body.md"
}

case ${1:-} in
show | start | check | diff | publish)
	command=$1
	shift
	"run_$command" "$@"
	;;
*) die 2 "$usage" ;;
esac
