#!/usr/bin/env bash
# check-public.sh -- fail when a real-looking value lands in this public repo.
#
# Checks, in the working tree (default), the index (--staged) or every commit
# reachable from the given refs (--history, default --all):
#   1. any run of exactly 12 digits that is not an allowed placeholder;
#   2. any internal-name rule from the patterns file (case-insensitive).
# File contents are checked with git grep; file paths (git ls-files,
# git diff --cached --name-only, git log --format= --name-only) and, in
# --history mode, commit and annotated-tag messages are checked with the
# same rules. In --staged mode --message-file <path> also checks that file
# (for a commit-msg hook).
#
# Allowed placeholders are exactly: 123456789012, 111122223333, 999999999999,
# any number made of 12 identical digits, plus a short list of pre-existing
# fictional fixture numbers (see is_allowed below) that predate this guard.
# The go.sum / package-lock.json excludes apply only to the 12-digit rule;
# internal-name rules scan those files too.
#
# Internal-name patterns: if PICKROLE_GUARD_PATTERNS_FILE points to a readable
# file, it is used; otherwise $(git rev-parse --git-common-dir)/guard-patterns.txt
# is used when it exists. Each non-empty, non-comment line is an extended
# regex. That file is never committed.
#
# Output never prints the matched value, only its location and (for digits)
# the last four digits. For paths and messages it prints only "file name",
# "commit message" or "tag message" (plus a short commit), never the value.
# Exit: 0 = clean, 1 = something found, 2 = usage error.

set -u

usage() {
    echo "usage: scripts/check-public.sh [--staged [--message-file <path>] | --history [ref...]]" >&2
}

MODE=worktree
MESSAGE_FILE=
declare -a HISTORY_REFS=()
if [ "$#" -ge 1 ]; then
    case "$1" in
        --staged)
            MODE=staged
            shift
            if [ "$#" -ge 1 ]; then
                if [ "$1" = --message-file ] && [ "$#" -eq 2 ]; then
                    MESSAGE_FILE=$2
                    shift 2
                else
                    usage
                    exit 2
                fi
            fi
            ;;
        --history)
            MODE=history
            shift
            HISTORY_REFS=("$@")
            ;;
        *)
            usage
            exit 2
            ;;
    esac
fi

ROOT=$(git rev-parse --show-toplevel 2>/dev/null) || {
    echo "check-public: not inside a git work tree" >&2
    exit 2
}
cd "$ROOT" || exit 2

# History refs: default --all; a bare refs/tags token expands to --tags
# (refs/tags alone is not a revision).
declare -a REV_ARGS=()
if [ "$MODE" = history ]; then
    if [ "${#HISTORY_REFS[@]}" -eq 0 ]; then
        REV_ARGS=(--all)
    else
        for ref in "${HISTORY_REFS[@]}"; do
            if [ "$ref" = refs/tags ] || [ "$ref" = refs/tags/ ]; then
                REV_ARGS+=(--tags)
            else
                REV_ARGS+=("$ref")
            fi
        done
    fi
fi

# Internal-name patterns file. An explicitly configured but unreadable file
# is a hard error, never a silent skip of the pattern checks.
PATTERNS_FILE=
if [ -n "${PICKROLE_GUARD_PATTERNS_FILE:-}" ]; then
    if [ ! -r "$PICKROLE_GUARD_PATTERNS_FILE" ]; then
        echo "check-public: patterns file is not readable" >&2
        exit 2
    fi
    PATTERNS_FILE=$PICKROLE_GUARD_PATTERNS_FILE
else
    GIT_COMMON_DIR=$(git rev-parse --git-common-dir 2>/dev/null) || GIT_COMMON_DIR=.git
    if [ -r "$GIT_COMMON_DIR/guard-patterns.txt" ]; then
        PATTERNS_FILE="$GIT_COMMON_DIR/guard-patterns.txt"
    fi
fi

declare -a PATTERNS=()
if [ -n "$PATTERNS_FILE" ]; then
    while IFS= read -r pat || [ -n "$pat" ]; do
        pat=${pat%$'\r'}
        trimmed=$(printf '%s' "$pat" | sed 's/^[[:space:]]*//;s/[[:space:]]*$//')
        case "$trimmed" in
            ''|'#'*) continue ;;
        esac
        PATTERNS+=("$trimmed")
    done < "$PATTERNS_FILE"
fi

DIGIT_RE='(^|[^0-9])[0-9]{12}([^0-9]|$)'
EXCLUDES=(':(exclude)go.sum' ':(exclude)frontend/package-lock.json')

FOUND=0
FATAL=0

is_allowed() {
    # $1 is a maximal run of exactly 12 digits.
    case "$1" in
        123456789012|111122223333|999999999999) return 0 ;;
        # Pre-existing fictional fixtures (fake AWS accounts and a Maven
        # detection test) that predate this guard. Kept explicit and narrow:
        # these are the only other values allowed.
        111111111112|111111111113|222222222221|222222222223|333333333331|444455556666)
            return 0 ;;
        # 12 identical digits: 000000000000, 111111111111, ..., 999999999999.
        000000000000|111111111111|222222222222|333333333333|444444444444|\
        555555555555|666666666666|777777777777|888888888888|999999999999)
            return 0 ;;
    esac
    return 1
}

TMPFILE=$(mktemp) || exit 2
trap 'rm -f "$TMPFILE"' EXIT

# run_grep <insensitive:0|1> <ere> <exclude_lockfiles:0|1> [extra git-grep args...]
# Writes matching lines to $TMPFILE. Returns the git-grep exit code
# (0 = matches, 1 = no matches, other = error). Stderr is suppressed so a
# secret pattern can never leak through an error message.
run_grep() {
    local insensitive="$1" ere="$2" use_excludes="$3"
    shift 3
    local icase=()
    local -a exclude_args=()
    [ "$insensitive" = 1 ] && icase=(-i)
    [ "$use_excludes" = 1 ] && exclude_args=("${EXCLUDES[@]}")
    case "$MODE" in
        worktree)
            git grep -nIE "${icase[@]}" -e "$ere" "$@" -- . "${exclude_args[@]}" >"$TMPFILE" 2>/dev/null
            return $? ;;
        staged)
            git grep --cached -nIE "${icase[@]}" -e "$ere" "$@" -- . "${exclude_args[@]}" >"$TMPFILE" 2>/dev/null
            return $? ;;
        history)
            # "$@" holds one batch of commits.
            git grep -nIE "${icase[@]}" -e "$ere" "$@" -- . "${exclude_args[@]}" >"$TMPFILE" 2>/dev/null
            return $? ;;
    esac
}

# process_digit_lines: $TMPFILE holds git-grep output.
# Worktree/staged lines: path:line:content
# History lines:         commit:path:line:content
process_digit_lines() {
    local line commit rest path lineno content run seen
    while IFS= read -r line; do
        commit=
        rest=$line
        if [ "$MODE" = history ]; then
            commit=${rest%%:*}
            rest=${rest#*:}
        fi
        path=${rest%%:*}
        rest=${rest#*:}
        lineno=${rest%%:*}
        content=${rest#*:}
        seen=
        # Maximal digit runs of length 12 are exactly the bounded runs the
        # regex matched; checking them here applies the placeholder list.
        while IFS= read -r run; do
            [ "${#run}" -eq 12 ] || continue
            is_allowed "$run" && continue
            case " $seen " in
                *" $run "*) continue ;;
            esac
            seen="$seen $run"
            if [ -n "$commit" ]; then
                printf '%s:%s: 12-digit number ending in %s (commit %s)\n' \
                    "$path" "$lineno" "${run:8:4}" "${commit:0:7}"
            else
                printf '%s:%s: 12-digit number ending in %s\n' \
                    "$path" "$lineno" "${run:8:4}"
            fi
            FOUND=1
        done <<EOF
$(printf '%s' "$content" | grep -oE '[0-9]+' 2>/dev/null || true)
EOF
    done < "$TMPFILE"
}

# process_pattern_lines <rule-number>: locations only, never the content.
process_pattern_lines() {
    local rule=$1 line commit rest path lineno
    while IFS= read -r line; do
        commit=
        rest=$line
        if [ "$MODE" = history ]; then
            commit=${rest%%:*}
            rest=${rest#*:}
        fi
        path=${rest%%:*}
        rest=${rest#*:}
        lineno=${rest%%:*}
        if [ -n "$commit" ]; then
            printf '%s:%s: internal name rule #%s (commit %s)\n' \
                "$path" "$lineno" "$rule" "${commit:0:7}"
        else
            printf '%s:%s: internal name rule #%s\n' "$path" "$lineno" "$rule"
        fi
        FOUND=1
    done < "$TMPFILE"
}

# scan <insensitive:0|1> <ere> <digit|patternN>
# The lockfile excludes apply only to the digit rule.
scan() {
    local insensitive="$1" ere="$2" kind="$3" rc batch_start commits_text
    local use_excludes=0
    [ "$kind" = digit ] && use_excludes=1
    if [ "$MODE" != history ]; then
        run_grep "$insensitive" "$ere" "$use_excludes"
        rc=$?
        if [ "$rc" -gt 1 ]; then
            echo "check-public: search failed (rule: $kind)" >&2
            FATAL=1
            return
        fi
        [ "$rc" -eq 0 ] || return
        if [ "$kind" = digit ]; then
            process_digit_lines
        else
            process_pattern_lines "${kind#pattern}"
        fi
        return
    fi

    # History: walk every selected commit in batches of 100.
    commits_text=$(git rev-list "${REV_ARGS[@]}" 2>/dev/null) || commits_text=
    [ -n "$commits_text" ] || return
    local -a commits=() batch=()
    local c
    while IFS= read -r c; do
        [ -n "$c" ] && commits+=("$c")
    done <<EOF
$commits_text
EOF
    batch_start=0
    while [ "$batch_start" -lt "${#commits[@]}" ]; do
        batch=("${commits[@]:$batch_start:100}")
        run_grep "$insensitive" "$ere" "$use_excludes" "${batch[@]}"
        rc=$?
        if [ "$rc" -gt 1 ]; then
            echo "check-public: search failed (rule: $kind)" >&2
            FATAL=1
            return
        fi
        if [ "$rc" -eq 0 ]; then
            if [ "$kind" = digit ]; then
                process_digit_lines
            else
                process_pattern_lines "${kind#pattern}"
            fi
        fi
        batch_start=$((batch_start + 100))
    done
}

# check_text <label> <text>: apply both rules to one text (a path or a
# message). The label is a fixed descriptor and never contains the value.
check_text() {
    local label=$1 text=$2 run seen i
    seen=
    while IFS= read -r run; do
        [ "${#run}" -eq 12 ] || continue
        is_allowed "$run" && continue
        case " $seen " in
            *" $run "*) continue ;;
        esac
        seen="$seen $run"
        printf '%s: 12-digit number ending in %s\n' "$label" "${run:8:4}"
        FOUND=1
    done <<EOF
$(printf '%s' "$text" | grep -oE '[0-9]+' 2>/dev/null || true)
EOF
    for i in "${!PATTERNS[@]}"; do
        if printf '%s\n' "$text" | grep -qiIE -e "${PATTERNS[$i]}" 2>/dev/null; then
            printf '%s: internal name rule #%s\n' "$label" $((i + 1))
            FOUND=1
        fi
    done
}

# scan_paths: file paths from a list fed on stdin. Only "file name" is
# printed, never the path itself (it may be the matched value).
scan_paths() {
    local path
    while IFS= read -r path || [ -n "$path" ]; do
        [ -n "$path" ] || continue
        check_text "file name" "$path"
    done
}

# scan_commit_messages (history): commit messages of the selected refs.
# The stream is git log --format='%H%x00%B' plus an RS (%x1e) record
# terminator; only the short commit and "commit message" are printed.
scan_commit_messages() {
    local hash body
    while IFS= read -r -d '' hash || [ -n "$hash" ]; do
        while case "$hash" in $'\n'*|$'\r'*|$'\x1e'*) true ;; *) false ;; esac; do
            hash=${hash#?}
        done
        [ -n "$hash" ] || break
        IFS= read -r -d $'\x1e' body || true
        check_text "${hash:0:7}: commit message" "$body"
    done < <(git log "${REV_ARGS[@]}" --format='%H%x00%B%x1e' 2>/dev/null)
}

# scan_tag_messages (history): annotated-tag messages under refs/tags.
# With explicit refs, only tags named there are scanned, unless --all or
# refs/tags (expanded above to --tags) asks for every tag.
scan_tag_messages() {
    local scan_all_tags=0 ref tagref obj msg
    if [ "${#HISTORY_REFS[@]}" -eq 0 ]; then
        scan_all_tags=1
    else
        for ref in "${HISTORY_REFS[@]}"; do
            case "$ref" in
                --all|--tags|refs/tags|refs/tags/) scan_all_tags=1 ;;
            esac
        done
    fi
    local -a tagrefs=()
    if [ "$scan_all_tags" = 1 ]; then
        while IFS= read -r tagref || [ -n "$tagref" ]; do
            [ -n "$tagref" ] && tagrefs+=("$tagref")
        done < <(git for-each-ref refs/tags --format='%(refname)' 2>/dev/null)
    else
        for ref in "${HISTORY_REFS[@]}"; do
            case "$ref" in
                refs/tags/*) tagrefs+=("$ref") ;;
            esac
        done
    fi
    for tagref in "${tagrefs[@]}"; do
        obj=$(git for-each-ref --format='%(objectname)' "$tagref" 2>/dev/null)
        # git for-each-ref refs/tags --format='%(refname) %(contents)'
        # is the bulk form; per-ref keeps the lookup unambiguous.
        msg=$(git for-each-ref --format='%(contents)' "$tagref" 2>/dev/null)
        [ -n "$msg" ] || continue
        check_text "${obj:0:7}: tag message" "$msg"
    done
}

# 1. Twelve-digit numbers in file contents.
scan 0 "$DIGIT_RE" digit
[ "$FATAL" -eq 1 ] && exit 2

# 2. Internal-name patterns in file contents, when a patterns file is set.
for i in "${!PATTERNS[@]}"; do
    scan 1 "${PATTERNS[$i]}" "pattern$((i + 1))"
    [ "$FATAL" -eq 1 ] && exit 2
done

# 3. File paths, with the same rules. Never prints the path itself.
case "$MODE" in
    worktree)
        scan_paths < <(git ls-files 2>/dev/null)
        ;;
    staged)
        scan_paths < <(git diff --cached --name-only 2>/dev/null)
        ;;
    history)
        scan_paths < <(git log "${REV_ARGS[@]}" --format= --name-only 2>/dev/null | sort -u)
        ;;
esac

# 4. Commit messages: a --message-file in staged mode (commit-msg hook),
# or every selected commit and annotated tag in history mode.
if [ "$MODE" = staged ] && [ -n "$MESSAGE_FILE" ]; then
    if [ ! -r "$MESSAGE_FILE" ]; then
        echo "check-public: message file is not readable" >&2
        exit 2
    fi
    check_text "commit message" "$(cat "$MESSAGE_FILE")"
fi

if [ "$MODE" = history ]; then
    scan_commit_messages
    scan_tag_messages
fi

exit "$FOUND"
