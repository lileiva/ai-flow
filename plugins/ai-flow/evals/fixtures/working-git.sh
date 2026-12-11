# Sourced by the qa scripts. Inside the eval sandbox the git found on PATH can be the macOS xcrun shim, which fails
# there (it cannot write its cache under /var/folders), so git runs through the first candidate that answers --version.
qa_working_git() {
  local candidate
  while IFS= read -r candidate; do
    if [ -x "$candidate" ] && "$candidate" --version >/dev/null 2>&1; then
      echo "$candidate"
      return 0
    fi
  done < <(type -ap git; printf '%s\n' /opt/homebrew/bin/git /usr/local/bin/git \
    /Applications/Xcode.app/Contents/Developer/usr/bin/git /Library/Developer/CommandLineTools/usr/bin/git)
  return 1
}

if ! qa_git="$(qa_working_git)"; then
  echo "qa: no working git (tried PATH, Homebrew, Xcode and the Command Line Tools)" >&2
  exit 3
fi
git() { "$qa_git" "$@"; }
