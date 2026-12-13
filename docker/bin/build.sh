#!/bin/sh
#
# Build the site's Docker image for linux/amd64 and push it to a registry.
#
# Asks for (and confirms) three things on every run:
#   1. Registry         – saved in docker/bin/.build.env
#   2. Repository name  – saved in docker/bin/.build.env
#   3. Version          – defaults to the latest vX.Y.Z git tag
#
# The image is tagged <registry>/<repository>:<version> with the leading "v"
# removed, e.g. git tag v1.1.4 -> registry.mss.io/miandju-papeworks-sync:1.1.4
#
# Usage: docker/bin/build.sh

# Resolve this script's directory (handles spaces and symlinked cwd)
SCRIPTPATH=$(cd "$(dirname "$0")" && pwd)
ENV_FILE="$SCRIPTPATH/.build.env"
DEFAULT_REPOSITORY="miandju-papeworks-sync"

# Run from the repository root (where the Dockerfile lives)
cd "$SCRIPTPATH/../.." || exit 1

REGISTRY=""
REPOSITORY=""

# Load saved values (simple KEY=value lines; not sourced, so nothing is executed)
if [ -f "$ENV_FILE" ]; then
    while IFS='=' read -r key value; do
        case "$key" in
            REGISTRY) REGISTRY=$value ;;
            REPOSITORY) REPOSITORY=$value ;;
        esac
    done < "$ENV_FILE"
fi

save_env() {
    {
        echo "REGISTRY=$REGISTRY"
        echo "REPOSITORY=$REPOSITORY"
    } > "$ENV_FILE"
}

# read_line: read one line into $LINE; abort on end of input
read_line() {
    if ! IFS= read -r LINE; then
        echo >&2
        echo "Aborted: no input." >&2
        exit 1
    fi
}

# ask_new <label>: ask for a non-empty value; result in $ANSWER
ask_new() {
    while :; do
        printf '%s: ' "$1"
        read_line
        if [ -n "$LINE" ]; then
            ANSWER=$LINE
            return
        fi
        echo "A value is required." >&2
    done
}

# ask_value <label> <default>: confirm the default or ask for a new value;
# result in $ANSWER
ask_value() {
    if [ -z "$2" ]; then
        ask_new "$1"
        return
    fi
    while :; do
        printf '%s: %s. Correct? [Y/n] ' "$1" "$2"
        read_line
        case "$LINE" in
            "" | y | Y | yes | YES) ANSWER=$2; return ;;
            n | N | no | NO) ask_new "$1"; return ;;
            *) echo "Please answer y or n." >&2 ;;
        esac
    done
}

# 1. Registry
ask_value "Registry" "$REGISTRY"
# Drop trailing slashes so the image ref never contains "//"
REGISTRY=$(printf '%s' "$ANSWER" | sed 's#/*$##')
save_env

# 2. Repository name
ask_value "Repository name" "${REPOSITORY:-$DEFAULT_REPOSITORY}"
REPOSITORY=$ANSWER
save_env

# 3. Version (latest vX.Y.Z tag, after fetching tags from GitHub)
if ! git fetch origin --tags --quiet 2>/dev/null; then
    echo "Warning: could not fetch tags from origin; using local tags." >&2
fi
LATEST_TAG=$(git tag -l 'v[0-9]*.[0-9]*.[0-9]*' --sort=-v:refname | head -n 1)

if [ -n "$LATEST_TAG" ]; then
    printf 'Latest tag: %s. Build this version? [Y/n] ' "$LATEST_TAG"
    read_line
    case "$LINE" in
        "" | y | Y | yes | YES) VERSION=$LATEST_TAG ;;
        *) VERSION="" ;;
    esac
else
    echo "No vX.Y.Z tag found."
    VERSION=""
fi

while ! printf '%s' "$VERSION" | grep -Eq '^v?[0-9]+\.[0-9]+\.[0-9]+$'; do
    [ -n "$VERSION" ] && echo "Invalid version: $VERSION (expected X.Y.Z or vX.Y.Z)" >&2
    printf 'Version: '
    read_line
    VERSION=$LINE
done
VERSION=${VERSION#v}

# Safety check: the image is built from the working tree, so make sure it
# actually matches the version being pushed.
PROBLEMS=""
TAG_COMMIT=$(git rev-parse -q --verify "v$VERSION^{commit}" 2>/dev/null)
if [ -n "$TAG_COMMIT" ] && [ "$TAG_COMMIT" != "$(git rev-parse HEAD)" ]; then
    PROBLEMS="yes"
    echo "Warning: the checked-out commit is not at v$VERSION." >&2
fi
if [ -n "$(git status --porcelain --untracked-files=no)" ]; then
    PROBLEMS="yes"
    echo "Warning: there are uncommitted changes in the working tree." >&2
fi
if [ -n "$PROBLEMS" ]; then
    printf 'The image may not match version %s. Continue anyway? [y/N] ' "$VERSION"
    read_line
    case "$LINE" in
        y | Y | yes | YES) ;;
        *) echo "Aborted." >&2; exit 1 ;;
    esac
fi

IMAGE="$REGISTRY/$REPOSITORY:$VERSION"

# 4. Build and push
echo "Building and pushing $IMAGE"
exec docker buildx build \
    --platform linux/amd64 \
    --tag "$IMAGE" \
    --push .
