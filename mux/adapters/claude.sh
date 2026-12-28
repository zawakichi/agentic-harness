#!/bin/sh
set -eu
prompt=$(cat "$HARNESS_MUX_CHIEF_PROMPT")
exec claude --plugin-dir "$HARNESS_MUX_HARNESS_DIR" "$@" -- "$prompt

Agentic Harness instructions: $HARNESS_MUX_HARNESS_SKILL"
