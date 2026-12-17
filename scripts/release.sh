#!/usr/bin/env bash
# Tags, builds and publishes a GitHub release of keyprobe.
#
# Version scheme: vMAJOR.MINOR.PATCH.DATE, e.g. v1.0.4.261217 — the date is
# YYMMDD, the day the release was cut, not a version component that gets
# compared. It rides along purely so a tag name on its own tells you when a
# build was made without needing to dig through git log.
#
# keyprobe is a Go module installed with `go install ...@latest`, and Go only
# understands plain semver tags. So each release also gets a vMAJOR.MINOR.PATCH
# tag on the same commit; that is the one `go install` resolves.
#
# Releases before this script were plain semver (v1.0.0 to v1.0.3). When no
# dated tag exists yet, the bump continues from the latest plain one.
#
# Every release looks at the most recently created matching tag and asks how
# to bump it. Each question takes a single key press, no Enter:
#
#   1  patch   v1.0.0 -> v1.0.1   (bug fixes, small changes)
#   2  minor   v1.0.1 -> v1.1.0   (new features)
#   3  major   v1.1.0 -> v2.0.0   (breaking / ground-up changes)
#   q  quit
#
# then y to go ahead (n, Enter or anything else stops).
#
# Ships static binaries for macOS, Linux and Windows on amd64 and arm64, plus
# a SHA256SUMS file, then updates the Homebrew formula in datumbrain/homebrew-tap
# through scripts/update-tap.sh.

set -euo pipefail
SOURCE_ROOT="$(git rev-parse --show-toplevel)"
cd "$SOURCE_ROOT"
RELEASE_COMMIT="$(git rev-parse HEAD)"

# key reads one key press into KEY without waiting for Enter or echoing it.
# Enter reads as an empty KEY.
key() {
	KEY=""
	IFS= read -rsn1 KEY || true
}

APP="keyprobe"
PLATFORMS=(darwin/arm64 darwin/amd64 linux/amd64 linux/arm64 windows/amd64 windows/arm64)
TAG_PATTERN='^v[0-9]+\.[0-9]+\.[0-9]+\.[0-9]{6}$'
SEMVER_PATTERN='^v[0-9]+\.[0-9]+\.[0-9]+$'

# --- sanity checks ----------------------------------------------------------

if ! command -v gh >/dev/null 2>&1; then
	echo "error: gh (GitHub CLI) is not installed — https://cli.github.com" >&2
	exit 1
fi

if ! gh auth status >/dev/null 2>&1; then
	echo "error: gh is not authenticated — run 'gh auth login' first" >&2
	exit 1
fi

# gh resolves the repository from the git remote, but the release is built in
# a temporary clone whose origin is a local path, so name it explicitly.
GH_REPO="$(gh repo view --json nameWithOwner -q .nameWithOwner)"
export GH_REPO

if [ -n "$(git status --porcelain)" ]; then
	echo "==> Ignoring uncommitted changes; releasing committed files only"
fi

BRANCH="$(git rev-parse --abbrev-ref HEAD)"
if [ "$BRANCH" = "HEAD" ]; then
	echo "error: not on a branch. Check out the branch to release from first." >&2
	exit 1
fi

# --- work out the next version ----------------------------------------------

# gh release create tags on the remote directly and doesn't leave a matching
# local tag behind, so version detection has to see the remote's tags too —
# otherwise every release after the first would look like the first release
# again, proposing v1.0.0.<today> a second time instead of actually bumping.
echo "==> Fetching tags"
git fetch --tags --force origin >/dev/null

# A version bump must not publish the same commit again under a new tag.
# --points-at handles both lightweight and annotated tags after the fetch.
RELEASE_TAGS_AT_HEAD="$(git tag --points-at "$RELEASE_COMMIT" | grep -E "$TAG_PATTERN" || true)"
if [ -n "$RELEASE_TAGS_AT_HEAD" ]; then
	echo "error: commit ${RELEASE_COMMIT:0:7} already has a release tag — nothing to release:" >&2
	printf '  %s\n' "$RELEASE_TAGS_AT_HEAD" >&2
	exit 1
fi

LAST_TAG="$(git for-each-ref refs/tags --sort=-creatordate --format='%(refname:short)' \
	| grep -E "$TAG_PATTERN" | head -n1 || true)"
if [ -z "$LAST_TAG" ]; then
	# No dated release yet: continue from the plain semver releases that came
	# before this script, highest version first.
	LAST_TAG="$(git tag --list 'v*' --sort=-version:refname | grep -E "$SEMVER_PATTERN" | head -n1 || true)"
fi

DATE_SUFFIX="$(date +%y%m%d)"

if [ -z "$LAST_TAG" ]; then
	echo "No existing vX.Y.Z.DATE tag found — this is the first release."
	MAJOR=1
	MINOR=0
	PATCH=0
else
	# Strip the leading "v" and any trailing .DATE, keep MAJOR.MINOR.PATCH.
	VERSION_CORE="${LAST_TAG#v}"
	if [[ "$LAST_TAG" =~ $TAG_PATTERN ]]; then
		VERSION_CORE="${VERSION_CORE%.*}"
	fi
	IFS='.' read -r MAJOR MINOR PATCH <<< "$VERSION_CORE"

	echo "Last release: $LAST_TAG"
	echo "What kind of release is this?"
	echo "  1  patch   v${MAJOR}.${MINOR}.${PATCH} -> v${MAJOR}.${MINOR}.$((PATCH + 1))   (bug fixes, small changes)"
	echo "  2  minor   v${MAJOR}.${MINOR}.${PATCH} -> v${MAJOR}.$((MINOR + 1)).0   (new features)"
	echo "  3  major   v${MAJOR}.${MINOR}.${PATCH} -> v$((MAJOR + 1)).0.0   (breaking / ground-up changes)"
	echo "  q  quit"
	printf "Press 1, 2 or 3: "

	# Wrong keys are ignored; the prompt waits for a valid one.
	while :; do
		key
		case "$KEY" in
			1)
				echo "patch"
				PATCH=$((PATCH + 1))
				break
				;;
			2)
				echo "minor"
				MINOR=$((MINOR + 1))
				PATCH=0
				break
				;;
			3)
				echo "major"
				MAJOR=$((MAJOR + 1))
				MINOR=0
				PATCH=0
				break
				;;
			q | Q)
				echo "quit"
				echo "Aborted."
				exit 1
				;;
		esac
	done
fi

NEW_VERSION="v${MAJOR}.${MINOR}.${PATCH}.${DATE_SUFFIX}"
GO_VERSION="v${MAJOR}.${MINOR}.${PATCH}"

# Two releases cut on the same day with the same bump would otherwise
# collide on this exact tag — check both locally and on the remote rather
# than letting gh release create fail partway through, after the push and
# the build already happened. The Go tag must be new too.
for TAG in "$NEW_VERSION" "$GO_VERSION"; do
	if git rev-parse -q --verify "refs/tags/$TAG" >/dev/null \
		|| git ls-remote --exit-code --tags origin "refs/tags/$TAG" >/dev/null 2>&1; then
		echo "error: $TAG already exists — nothing to release" >&2
		exit 1
	fi
done

echo
echo "Releasing $NEW_VERSION (go install: $GO_VERSION) from $BRANCH (${RELEASE_COMMIT:0:7})"
printf "Continue? [y/N] "
key
if [[ "$KEY" =~ ^[Yy]$ ]]; then
	echo "yes"
else
	echo "no"
	echo "Aborted."
	exit 1
fi

# --- build and test the committed source ------------------------------------
# Everything is checked before anything is pushed, so a failing test leaves
# the remote untouched. The build runs in a disposable clone of the captured
# commit, so uncommitted edits never ship.

RELEASE_DIR="$(mktemp -d)"
trap 'rm -rf "$RELEASE_DIR"' EXIT
echo "==> Preparing committed source ${RELEASE_COMMIT:0:7}"
git clone --quiet --no-hardlinks --no-checkout "$SOURCE_ROOT" "$RELEASE_DIR/source"
git -C "$RELEASE_DIR/source" remote set-url origin "$(git remote get-url origin)"
cd "$RELEASE_DIR/source"
git checkout --quiet --detach "$RELEASE_COMMIT"

echo "==> Checking"
make check

mkdir -p dist
ASSETS=()
for PLATFORM in "${PLATFORMS[@]}"; do
	GOOS="${PLATFORM%/*}"
	GOARCH="${PLATFORM#*/}"
	echo "==> Building ${GOOS}/${GOARCH}"
	NAME="${APP}-${NEW_VERSION}-${GOOS}-${GOARCH}"
	STAGE="$RELEASE_DIR/stage/$NAME"
	mkdir -p "$STAGE"
	BIN="$APP"
	[ "$GOOS" != windows ] || BIN="${APP}.exe"
	CGO_ENABLED=0 GOOS="$GOOS" GOARCH="$GOARCH" go build -trimpath \
		-ldflags "-s -w -X main.version=${NEW_VERSION#v}" -o "$STAGE/$BIN" .
	cp LICENSE README.md "$STAGE/"
	if [ "$GOOS" = windows ]; then
		ARCHIVE="dist/${NAME}.zip"
		(cd "$RELEASE_DIR/stage" && zip -qr "$RELEASE_DIR/source/$ARCHIVE" "$NAME")
	else
		ARCHIVE="dist/${NAME}.tar.gz"
		tar -C "$RELEASE_DIR/stage" -czf "$ARCHIVE" "$NAME"
	fi
	ASSETS+=("$ARCHIVE")
done

# The binary for this machine must report the version it is released as.
HOST_BIN="$RELEASE_DIR/stage/${APP}-${NEW_VERSION}-$(go env GOOS)-$(go env GOARCH)/${APP}"
if [ -x "$HOST_BIN" ] && [ "$("$HOST_BIN" --version)" != "${APP} ${NEW_VERSION}" ]; then
	echo "error: built binary reports '$("$HOST_BIN" --version)', expected '${APP} ${NEW_VERSION}'" >&2
	exit 1
fi

# Checksums travel with the release, named for the version like the archives,
# so a downloaded pair can be verified without looking anything up.
SUMS="dist/${APP}-${NEW_VERSION}-SHA256SUMS.txt"
(cd dist && shasum -a 256 "${ASSETS[@]##*/}") > "$SUMS"

# Keep artifacts available in the original checkout for upload retries.
mkdir -p "$SOURCE_ROOT/dist"
cp "${ASSETS[@]}" "$SUMS" "$SOURCE_ROOT/dist/"

# --- publish ----------------------------------------------------------------
# Push the captured commit, and use that same SHA as the release target so
# later branch changes cannot change which source the release tags.

echo "==> Pushing $BRANCH"
git -C "$SOURCE_ROOT" push origin "$RELEASE_COMMIT:refs/heads/$BRANCH"

echo "==> Tagging $GO_VERSION for go install"
git -C "$SOURCE_ROOT" tag -a "$GO_VERSION" -m "$NEW_VERSION" "$RELEASE_COMMIT"
git -C "$SOURCE_ROOT" push origin "refs/tags/$GO_VERSION"

NOTES="$(cat <<MD
## Install

\`\`\`sh
brew install datumbrain/tap/keyprobe
# or
go install github.com/datumbrain/keyprobe@${GO_VERSION}
\`\`\`

Or download the archive for your platform below, unpack it and put \`${APP}\` on your PATH.

| file | for |
|---|---|
| \`${APP}-${NEW_VERSION}-darwin-arm64.tar.gz\` | macOS, Apple Silicon |
| \`${APP}-${NEW_VERSION}-darwin-amd64.tar.gz\` | macOS, Intel |
| \`${APP}-${NEW_VERSION}-linux-amd64.tar.gz\` | Linux, x86-64 |
| \`${APP}-${NEW_VERSION}-linux-arm64.tar.gz\` | Linux, ARM64 |
| \`${APP}-${NEW_VERSION}-windows-amd64.zip\` | Windows, x86-64 |
| \`${APP}-${NEW_VERSION}-windows-arm64.zip\` | Windows, ARM64 |
| \`${APP}-${NEW_VERSION}-SHA256SUMS.txt\` | checksums |

The macOS binaries are not notarized. If macOS blocks the first run, clear the quarantine flag with \`xattr -d com.apple.quarantine ${APP}\`.
MD
)"

echo "==> Publishing $NEW_VERSION"
gh release create "$NEW_VERSION" "${ASSETS[@]}" "$SUMS" \
	--title "$NEW_VERSION" \
	--notes "$NOTES" \
	--generate-notes \
	--latest \
	--target "$RELEASE_COMMIT"

git -C "$SOURCE_ROOT" fetch --tags --quiet origin

# The GitHub release is already out, so a failure here is reported rather
# than fatal; the script can be rerun on its own.
echo "==> Updating Homebrew formula"
(cd "$SOURCE_ROOT" && scripts/update-tap.sh "$NEW_VERSION") \
	|| echo "warning: Homebrew tap update failed — retry with: scripts/update-tap.sh $NEW_VERSION" >&2

echo
echo "Released $NEW_VERSION: $(gh release view "$NEW_VERSION" --json url -q .url)"
