#!/bin/sh
# Tests for docker/bin/build.sh. Runs the script in throwaway git repos with a
# fake `docker` on PATH, so nothing is built or pushed.
#
# Usage: sh docker/bin/build_test.sh

HERE=$(cd "$(dirname "$0")" && pwd)
SCRIPT="$HERE/build.sh"
FAILED=0
PASSED=0

# setup <tags...>: create a temp repo with the given tags; sets $T
setup() {
    T=$(mktemp -d)
    mkdir -p "$T/repo/docker/bin" "$T/fakebin"
    (
        cd "$T/repo" || exit 1
        git init -q
        git -c user.name=t -c user.email=t@t commit -q --allow-empty -m init
        for tag in "$@"; do git tag "$tag"; done
    )
    cp "$SCRIPT" "$T/repo/docker/bin/build.sh" 2>/dev/null
    cat > "$T/fakebin/docker" <<EOF
#!/bin/sh
echo "\$@" >> "$T/docker.log"
EOF
    chmod +x "$T/fakebin/docker"
}

# env_file <content>: write a pre-existing .build.env
env_file() {
    printf "$1\n" > "$T/repo/docker/bin/.build.env"
}

# run <stdin>: run the script; sets $STATUS
run() {
    printf "$1" | PATH="$T/fakebin:$PATH" sh "$T/repo/docker/bin/build.sh" \
        > "$T/out" 2> "$T/err"
    STATUS=$?
}

fail() {
    echo "FAIL $NAME: $1"
    [ -f "$T/out" ] && sed 's/^/  out| /' "$T/out"
    [ -f "$T/err" ] && sed 's/^/  err| /' "$T/err"
    [ -f "$T/docker.log" ] && sed 's/^/  docker| /' "$T/docker.log"
    FAILED=$((FAILED + 1))
    OK=0
}

assert_built() {
    log="$T/docker.log"
    [ -f "$log" ] || { fail "docker was not called"; return; }
    grep -q -- "--tag $1 " "$log" || grep -q -- "--tag $1\$" "$log" || fail "expected --tag $1"
    grep -q -- "--platform linux/amd64" "$log" || fail "expected --platform linux/amd64"
    grep -q -- "--push" "$log" || fail "expected --push"
    grep -q "^buildx build" "$log" || fail "expected buildx build"
}

assert_env() {
    grep -qx "$1" "$T/repo/docker/bin/.build.env" 2>/dev/null || fail "expected .build.env line: $1"
}

assert_err() {
    grep -qi "$1" "$T/err" || fail "expected stderr to mention: $1"
}

start() { NAME=$1; OK=1; }
finish() {
    [ "$OK" = 1 ] && { echo "PASS $NAME"; PASSED=$((PASSED + 1)); }
    rm -rf "$T"
}

start first_run_saves_registry
setup v1.1.4
run 'registry.mss.io\n\n\n'
assert_built registry.mss.io/miandju-papeworks-sync:1.1.4
assert_env REGISTRY=registry.mss.io
finish

start reuses_saved_values
setup v1.1.4
env_file 'REGISTRY=r.example\nREPOSITORY=foo'
run '\n\n\n'
assert_built r.example/foo:1.1.4
finish

start change_repo_is_saved
setup v1.1.4
env_file 'REGISTRY=r.example'
run '\nn\nbar\n\n'
assert_built r.example/bar:1.1.4
assert_env REPOSITORY=bar
finish

start picks_highest_semver
setup v1.1.2 v1.1.10 v1.1.4
env_file 'REGISTRY=r'
run '\n\n\n'
assert_built r/miandju-papeworks-sync:1.1.10
finish

start typed_version_with_v
setup v1.1.4
env_file 'REGISTRY=r'
run '\n\nn\nv2.0.0\n'
assert_built r/miandju-papeworks-sync:2.0.0
finish

start typed_version_without_v
setup v1.1.4
env_file 'REGISTRY=r'
run '\n\nn\n2.0.0\n'
assert_built r/miandju-papeworks-sync:2.0.0
finish

start rejects_malformed_version
setup v1.1.4
env_file 'REGISTRY=r'
run '\n\nn\n1.2\nlatest\n2.0.1\n'
assert_built r/miandju-papeworks-sync:2.0.1
assert_err invalid
finish

start no_tags_requires_version
setup
env_file 'REGISTRY=r'
run '\n\n\n3.0.0\n'
assert_built r/miandju-papeworks-sync:3.0.0
finish

start strips_trailing_slash_from_registry
setup v1.1.4
run 'r.example/\n\n\n'
assert_built r.example/miandju-papeworks-sync:1.1.4
finish

start offline_warns_and_uses_local_tags
setup v1.1.4
env_file 'REGISTRY=r'
run '\n\n\n'
assert_built r/miandju-papeworks-sync:1.1.4
assert_err warning
finish

start eof_aborts_without_building
setup v1.1.4
run ''
[ "$STATUS" -ne 0 ] || fail "expected non-zero exit"
[ ! -f "$T/docker.log" ] || fail "docker should not be called"
finish

start warns_when_head_is_not_the_tag
setup v1.1.4
(cd "$T/repo" && git -c user.name=t -c user.email=t@t commit -q --allow-empty -m newer)
env_file 'REGISTRY=r'
run '\n\n\n\n'
[ "$STATUS" -ne 0 ] || fail "expected abort when declining"
[ ! -f "$T/docker.log" ] || fail "docker should not be called"
assert_err "not at v1.1.4"
finish

start head_mismatch_can_be_accepted
setup v1.1.4
(cd "$T/repo" && git -c user.name=t -c user.email=t@t commit -q --allow-empty -m newer)
env_file 'REGISTRY=r'
run '\n\n\ny\n'
assert_built r/miandju-papeworks-sync:1.1.4
finish

start warns_on_uncommitted_changes
setup v1.1.4
(cd "$T/repo" && echo a > f && git add f && git -c user.name=t -c user.email=t@t commit -q -m f && git tag -f v1.1.4 >/dev/null && echo b > f)
env_file 'REGISTRY=r'
run '\n\n\n\n'
[ ! -f "$T/docker.log" ] || fail "docker should not be called"
assert_err "uncommitted"
finish

echo
echo "$PASSED passed, $FAILED failed"
[ "$FAILED" -eq 0 ]
