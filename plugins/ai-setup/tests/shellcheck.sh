#!/bin/sh
# Lints the plugin's shell scripts with shellcheck: the sh scripts in scripts/
# and tests/, and the bash run scripts embedded in action.yml, in the ai-setup
# workflows and in the recipes' workflow templates, which shellcheck cannot
# read inside YAML.
#
# Each embedded script is linted from a file named <yaml file>:<line of its
# run key>, so a finding points back at the YAML.
set -eu

cd "$(dirname "$0")/.."

if ! command -v shellcheck > /dev/null; then
	echo "shellcheck.sh: shellcheck is not installed" >&2
	exit 1
fi

work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT INT TERM

# extract <yaml file> <name> writes each run script of the file, either a
# literal block (run: |) or a one-line value, to $work/<name>:<line> and
# appends that name to $work/embedded. A block keeps the lines indented
# deeper than its key, minus the first line's indentation; trailing blank
# lines are dropped, as YAML does.
extract() {
	mkdir -p "$work/$(dirname "$2")"
	awk -v out="$work/$2" -v name="$2" -v list="$work/embedded" '
		function indent(s) { match(s, /^ */); return RLENGTH }
		function start() { file = out ":" NR; print name ":" NR >> list }
		inblock {
			if ($0 ~ /^[[:space:]]*$/) { blanks = blanks "\n"; next }
			i = indent($0)
			if (i > key && (body < 0 || i >= body)) {
				if (body < 0) body = i
				printf "%s%s\n", blanks, substr($0, body + 1) > file
				blanks = ""
				next
			}
			close(file)
			inblock = 0
		}
		match($0, /^ *(- )?run:[ \t]*/) {
			value = substr($0, RLENGTH + 1)
			key = indent($0)
			if ($0 ~ /^ *- /) key += 2
			if (value ~ /^[|]-?[ \t]*$/) {
				start()
				inblock = 1
				body = -1
				blanks = ""
			} else if (value != "") {
				start()
				print value > file
				close(file)
			}
		}
	' "$1"
}

extract action.yml action.yml
for workflow in ../../.github/workflows/ai-setup*.yml; do
	extract "$workflow" ".github/workflows/${workflow##*/}"
done
for template in packs/*/recipes/*/templates/*.yml; do
	# Without templates the pattern stays literal.
	[ -f "$template" ] || continue
	extract "$template" "$template"
done

status=0
shellcheck scripts/* tests/* || status=1
(cd "$work" && xargs shellcheck -s bash < embedded) || status=1
exit "$status"
