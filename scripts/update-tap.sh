#!/usr/bin/env bash
# Publishes the Homebrew formula for a keyprobe release to datumbrain/homebrew-tap,
# so `brew install datumbrain/tap/keyprobe` installs it.
#
#   scripts/update-tap.sh v1.0.4.261217
#
# scripts/release.sh runs this after the GitHub release. It can be rerun on its
# own if that step failed. It reads the checksums from
# dist/keyprobe-<tag>-SHA256SUMS.txt, or downloads that file from the release.

set -euo pipefail

TAG="${1:?usage: scripts/update-tap.sh <tag, e.g. v1.0.4.261217>}"
APP="keyprobe"
REPO="datumbrain/keyprobe"
TAP_REPO="datumbrain/homebrew-tap"
VERSION="${TAG#v}"

SOURCE_ROOT="$(git rev-parse --show-toplevel)"
WORK="$(mktemp -d)"
trap 'rm -rf "$WORK"' EXIT

SUMS="$SOURCE_ROOT/dist/${APP}-${TAG}-SHA256SUMS.txt"
if [ ! -f "$SUMS" ]; then
	echo "==> Downloading checksums for $TAG"
	gh release download "$TAG" --repo "$REPO" --pattern "${APP}-${TAG}-SHA256SUMS.txt" --dir "$WORK"
	SUMS="$WORK/${APP}-${TAG}-SHA256SUMS.txt"
fi

sum_for() {
	local file="${APP}-${TAG}-$1.tar.gz"
	local sum
	sum="$(awk -v f="$file" '$2 == f { print $1 }' "$SUMS")"
	if [ -z "$sum" ]; then
		echo "error: no checksum for $file in $(basename "$SUMS")" >&2
		exit 1
	fi
	echo "$sum"
}

DARWIN_ARM64="$(sum_for darwin-arm64)"
DARWIN_AMD64="$(sum_for darwin-amd64)"
LINUX_ARM64="$(sum_for linux-arm64)"
LINUX_AMD64="$(sum_for linux-amd64)"

echo "==> Cloning $TAP_REPO"
gh repo clone "$TAP_REPO" "$WORK/tap" -- --quiet
cd "$WORK/tap"
mkdir -p Formula

URL="https://github.com/${REPO}/releases/download/v#{version}/${APP}-v#{version}"
cat > "Formula/${APP}.rb" <<RUBY
class Keyprobe < Formula
  desc "Check whether LLM API keys work, have credit, and which models they reach"
  homepage "https://datumbrain.github.io/keyprobe/"
  version "${VERSION}"
  license "MIT"

  on_macos do
    on_arm do
      url "${URL}-darwin-arm64.tar.gz"
      sha256 "${DARWIN_ARM64}"
    end
    on_intel do
      url "${URL}-darwin-amd64.tar.gz"
      sha256 "${DARWIN_AMD64}"
    end
  end

  on_linux do
    on_arm do
      url "${URL}-linux-arm64.tar.gz"
      sha256 "${LINUX_ARM64}"
    end
    on_intel do
      url "${URL}-linux-amd64.tar.gz"
      sha256 "${LINUX_AMD64}"
    end
  end

  livecheck do
    url :stable
    strategy :github_latest
  end

  def install
    bin.install "keyprobe"
  end

  test do
    assert_match "keyprobe v#{version}", shell_output("#{bin}/keyprobe --version")
  end
end
RUBY

# List the formula in the tap's README once, below the existing apps.
ROW="| [keyprobe](https://github.com/${REPO}) | Check whether LLM API keys work, have credit, and which models they reach | \`brew install datumbrain/tap/keyprobe\` |"
if ! grep -q "datumbrain/tap/keyprobe" README.md; then
	# Insert after the last table row of the apps table.
	LAST_ROW="$(grep -n '^| \[' README.md | tail -n1 | cut -d: -f1)"
	if [ -n "$LAST_ROW" ]; then
		awk -v n="$LAST_ROW" -v row="$ROW" '{ print } NR == n { print row }' README.md > README.md.new
		mv README.md.new README.md
	else
		printf '\n%s\n' "$ROW" >> README.md
	fi
fi

git add "Formula/${APP}.rb" README.md
if git diff --cached --quiet; then
	echo "==> Tap already has ${APP} ${VERSION}"
	exit 0
fi
git commit --quiet -m "chore: ${APP} ${VERSION}"
echo "==> Pushing ${APP} ${VERSION} to $TAP_REPO"
git push --quiet origin HEAD

echo "Homebrew: brew install datumbrain/tap/${APP}"
