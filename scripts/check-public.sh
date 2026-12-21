#!/usr/bin/env bash
# check-public.sh -- fail when a real-looking value lands in this public repo.
#
# Checks, in the working tree (default), the index (--staged) or every commit
# reachable from any ref (--history):
#   1. any run of exactly 12 digits that is not an allowed placeholder;
#   2. any internal-name rule from the patterns file (case-insensitive).
#
# Allowed placeholders are exactly: 123456789012, 111122223333, 999999999999,
# any number made of 12 identical digits, plus a short list of pre-existing
# fictional fixture numbers (see is_allowed below) that predate this guard.
#
# Internal-name patterns: if PICKROLE_GUARD_PATTERNS_FILE points to a readable
# file, it is used; otherwise .git/guard-patterns.txt is used when it exists.
# Each non-empty, non-comment line is an extended regex. That file is never
# committed.
#
# Output never prints the matched value, only its location and (for digits)
# the last four digits. Exit: 0 = clean, 1 = something found, 2 = usage error.

set -u

usage() {
    echo "usage: scripts/check-public.sh [--staged | --history]" >&2
}

MODE=worktree
if [ "$#" -gt 1 ]; then
    usage
    exit 2
fi
if [ "$#" -eq 1 ]; then
    case "$1" in
        --staged)  MODE=staged ;;
        --history) MODE=history ;;
        *)         usage; exit 2 ;;
    esac
fi

ROOT=$(git rev-parse --show-toplevel 2>/dev/null) || {
    echo "check-public: not inside a git work tree" >&2
    exit 2
}
cd "$ROOT" || exit 2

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

# run_grep <insensitive:0|1> <ere> [extra git-grep args...]
# Writes matching lines to $TMPFILE. Returns the git-grep exit code
# (0 = matches, 1 = no matches, other = error). Stderr is suppressed so a
# secret pattern can never leak through an error message.
run_grep() {
    local insensitive="$1" ere="$2"
    shift 2
    local icase=()
    [ "$insensitive" = 1 ] && icase=(-i)
    case "$MODE" in
        worktree)
            git grep -nIE "${icase[@]}" -e "$ere" "$@" -- . "${EXCLUDES[@]}" >"$TMPFILE" 2>/dev/null
            return $? ;;
        staged)
            git grep --cached -nIE "${icase[@]}" -e "$ere" "$@" -- . "${EXCLUDES[@]}" >"$TMPFILE" 2>/dev/null
            return $? ;;
        history)
            # "$@" holds one batch of commits.
            git grep -nIE "${icase[@]}" -e "$ere" "$@" -- . "${EXCLUDES[@]}" >"$TMPFILE" 2>/dev/null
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
scan() {
    local insensitive="$1" ere="$2" kind="$3" rc batch_start commits_text
    if [ "$MODE" != history ]; then
        run_grep "$insensitive" "$ere"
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

    # History: walk every commit of every ref in batches of 100.
    commits_text=$(git rev-list --all 2>/dev/null) || commits_text=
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
        run_grep "$insensitive" "$ere" "${batch[@]}"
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

# 1. Twelve-digit numbers.
scan 0 "$DIGIT_RE" digit
[ "$FATAL" -eq 1 ] && exit 2

# 2. Internal-name patterns, when a patterns file is configured.
PATTERNS_FILE=
if [ -n "${PICKROLE_GUARD_PATTERNS_FILE:-}" ]; then
    [ -r "$PICKROLE_GUARD_PATTERNS_FILE" ] && PATTERNS_FILE=$PICKROLE_GUARD_PATTERNS_FILE
elif [ -r .git/guard-patterns.txt ]; then
    PATTERNS_FILE=.git/guard-patterns.txt
fi

if [ -n "$PATTERNS_FILE" ]; then
    RULE=0
    while IFS= read -r pat || [ -n "$pat" ]; do
        pat=${pat%$'\r'}
        trimmed=$(printf '%s' "$pat" | sed 's/^[[:space:]]*//;s/[[:space:]]*$//')
        case "$trimmed" in
            ''|'#'*) continue ;;
        esac
        RULE=$((RULE + 1))
        scan 1 "$trimmed" "pattern$RULE"
        [ "$FATAL" -eq 1 ] && exit 2
    done < "$PATTERNS_FILE"
fi

exit "$FOUND"
