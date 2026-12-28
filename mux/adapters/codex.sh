#!/bin/sh
set -eu
prompt=$(cat "$HARNESS_MUX_CHIEF_PROMPT")
exec codex "$@" "$prompt

Agentic Harness instructions: $HARNESS_MUX_HARNESS_SKILL"
