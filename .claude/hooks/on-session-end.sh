#!/usr/bin/env bash
# on-session-end.sh
# Triggered by SessionEnd hook.
# Cleans up the session marker, checks for source file changes,
# and prints a reminder if documentation may be out of sync.

set -euo pipefail

# ── Parse session input ───────────────────────────────────────────────────────
INPUT=$(cat)

if command -v jq &>/dev/null; then
  SESSION_ID=$(echo "$INPUT" | jq -r '.session_id // "unknown"')
  CWD=$(echo "$INPUT" | jq -r '.cwd // "."')
elif command -v python3 &>/dev/null; then
  SESSION_ID=$(echo "$INPUT" | python3 -c "import sys,json; d=json.load(sys.stdin); print(d.get('session_id','unknown'))")
  CWD=$(echo "$INPUT" | python3 -c "import sys,json; d=json.load(sys.stdin); print(d.get('cwd','.'))")
else
  SESSION_ID="unknown"
  CWD="."
fi

# ── Clean up session marker ───────────────────────────────────────────────────
rm -f "/tmp/.claude_session_${SESSION_ID}"

# ── Change to project directory ───────────────────────────────────────────────
cd "$CWD" 2>/dev/null || exit 0

# ── Check for changed source files ───────────────────────────────────────────
# Only check if this is a git repo
if ! git rev-parse --git-dir &>/dev/null; then
  exit 0
fi

SOURCE_PATTERN='\.(go|sql)$'

# Staged + unstaged changes against HEAD
CHANGED=$(
  {
    git diff --name-only HEAD 2>/dev/null
    git diff --name-only 2>/dev/null
  } | grep -E "$SOURCE_PATTERN" | sort -u
)

if [[ -z "$CHANGED" ]]; then
  exit 0
fi

echo ""
echo "┌─────────────────────────────────────────────────────┐"
echo "│  Source files changed this session:                 │"
echo "├─────────────────────────────────────────────────────┤"
while IFS= read -r f; do
  printf "│  • %-51s│\n" "$f"
done <<< "$CHANGED"
echo "├─────────────────────────────────────────────────────┤"
echo "│  Run /update-docs to sync README.md files.          │"
echo "└─────────────────────────────────────────────────────┘"
echo ""
