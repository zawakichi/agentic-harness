#!/bin/sh
set -eu

mux_dir=$(CDPATH='' cd -- "$(dirname "$0")/.." && pwd)
mux=${1:-"$mux_dir/bin/amux"}
root=$(mktemp -d /tmp/amux-test.XXXXXXXX)
socket=${root##*.}
call() { "$mux" -L "$socket" -f "$root/prefs [test].conf" "$@"; }
workspace_call() { "$mux" -L "workspace-$socket" -config "$root/shell-only.json" "$@"; }
cleanup() {
    workspace_call tmux kill-server >/dev/null 2>&1 || true
    call tmux kill-server >/dev/null 2>&1 || true
    rm -f -- "/tmp/harness-mux-$(id -u)/$socket.sock.startup-lock" \
        "/tmp/harness-mux-$(id -u)/workspace-$socket.sock.startup-lock"
    rm -rf -- "$root"
}
trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM

export HOME="$root" XDG_CONFIG_HOME="$root/.config" SHELL=/bin/sh
cat > "$root/prefs [test].conf" <<'CONF'
set -g @test_config native
set -g status-position top
set -g base-index 1
bind U display-message user-binding
CONF
cat > "$root/chief" <<'CHIEF'
#!/bin/sh
set -eu
test -r "$HARNESS_MUX_HARNESS_SKILL"
test -r "$HARNESS_MUX_CHIEF_PROMPT"
printf 'chief-ready %s %s %s\n' "$HARNESS_MUX_SESSION" "$1" "$2"
printf 'workdir=%s\n' "$PWD"
IFS= read -r line
case "$line" in
    done) exit 0 ;;
    stop) exit 7 ;;
    *) exit 1 ;;
esac
CHIEF
chmod +x "$root/chief"
# Start with the legacy profile, then verify precedence of the renamed profile.
mkdir -p "$XDG_CONFIG_HOME/harness-mux"
printf '{"chief":{"command":["%s","literal;","$(false)"]},"theme":"powerline"}\n' "$root/chief" > "$XDG_CONFIG_HOME/harness-mux/config.json"
workspace="$root/work #{workspace};"
mkdir "$workspace"
cd "$workspace"

call up -d demo &
first=$!
call up -d demo &
second=$!
wait "$first"
wait "$second"
[ "$(call tmux show-options -gv prefix)" = C-a ]
[ "$(call tmux show-options -gv mode-keys)" = vi ]
[ "$(call tmux show-options -gv @test_config)" = native ]
[ "$(call tmux show-options -gv status-position)" = top ]
[ "$(call tmux show-options -gv base-index)" = 1 ]
call tmux list-keys -T prefix U | grep -F user-binding >/dev/null
call tmux list-keys -T prefix h | grep -F 'select-pane -L' >/dev/null
call tmux list-keys -T copy-mode-vi y | grep -F 'copy-selection-and-cancel' >/dev/null
[ "$(call tmux list-windows -t '=demo' -F '#{window_index}:#{window_name}:#{window_panes}:#{window_active}')" = '1:chief:1:1' ]
pane=$(call tmux show-options -v -t demo @harness_mux_chief_pane)
[ -n "$pane" ]
[ "$(call tmux display-message -p -t '=demo:' '#{E:@harness_mux_chief_format}')" = running ]

await_pane() {
    for _ in $(seq 1 50); do
        if call tmux capture-pane -p -t "$pane" | grep -F "$1"; then
            return 0
        fi
        sleep 0.1
    done
    return 1
}
await_pane 'chief-ready demo literal; $(false)'
await_pane "workdir=$workspace"
chief_pid=$(call tmux display-message -p -t "$pane" '#{pane_pid}')
call tmux set-option -p -t "$pane" remain-on-exit on
call up -d demo
[ "$(call tmux show-options -pv -t "$pane" remain-on-exit)" = failed ]
[ "$(call tmux display-message -p -t "$pane" '#{pane_pid}')" = "$chief_pid" ]
call tmux send-keys -t "$pane" stop Enter
await_pane 'status 7'
call up -d demo
[ "$(call tmux display-message -p -t "$pane" '#{pane_dead}')" = 1 ]
[ "$(call tmux display-message -p -t '=demo:' '#{E:@harness_mux_chief_format}')" = exited ]
call chief demo
await_pane 'chief-ready demo literal; $(false)'
[ "$(call tmux display-message -p -t "$pane" '#{pane_dead}')" = 0 ]
[ "$(call tmux list-windows -t '=demo' -F '#{window_name}')" = chief ]

mkdir -p "$XDG_CONFIG_HOME/amux"
cp "$XDG_CONFIG_HOME/harness-mux/config.json" "$XDG_CONFIG_HOME/amux/config.json"
printf 'invalid JSON\n' > "$XDG_CONFIG_HOME/harness-mux/config.json"
call up -d other
[ "$(call tmux list-windows -t '=other' -F '#{window_index}:#{window_name}')" = '1:chief' ]
[ "$(call tmux show-options -v -t other @harness_mux_chief_pane)" != "$pane" ]

printf '{}\n' > "$root/shell-only.json"
printf '{"chief":{"command":["%s/missing"]}}\n' "$root" > "$root/invalid-chief.json"
"$mux" -L "$socket" -config "$root/shell-only.json" up -d shell-only
shell_pane=$(call tmux display-message -p -t '=shell-only:' '#{pane_id}')
[ "$(call tmux list-windows -t '=shell-only' -F '#{window_index}')" = 1 ]
if "$mux" -L "$socket" -config "$root/invalid-chief.json" up -d failed; then
    exit 1
fi
[ "$(call tmux list-windows -t '=failed' -F '#{window_index}')" = 1 ]
[ "$(call tmux display-message -p -t '=failed:' '#{pane_dead}')" = 0 ]
call chief shell-only
[ "$(call tmux list-windows -t '=shell-only' -F '#{window_index}')" = "$(printf '1\n2')" ]
[ "$(call tmux display-message -p -t '=shell-only:' '#{pane_id}')" = "$shell_pane" ]
call list | grep -F 'demo:' >/dev/null

workspace_roles() {
    workspace_call tmux list-panes -t "$1" -F '#{pane_left}:#{@amux_panel}:#{pane_active}' |
        sort -n | cut -d : -f 2-
}

await_workspace() {
    for _ in $(seq 1 80); do
        if [ "$(workspace_roles "$1")" = "$(printf 'agents:0\n:1\ncontext:0')" ]; then
            return 0
        fi
        sleep 0.1
    done
    workspace_roles "$1" >&2
    return 1
}

agent_list_pane() {
    workspace_call tmux list-panes -t "$1" -F '#{?#{==:#{@amux_panel},agents},#{pane_id},}' |
        sed '/^$/d'
}

await_agent() {
    for _ in $(seq 1 80); do
        if workspace_call tmux capture-pane -p -t "$1" | grep -F "$2" >/dev/null; then
            return 0
        fi
        sleep 0.1
    done
    workspace_call tmux capture-pane -p -t "$1" >&2
    return 1
}

await_workspace_windows() {
    for _ in $(seq 1 80); do
        if [ "$(workspace_call tmux list-windows -t '=workspace:' -F '#{window_id}')" = "$1" ]; then
            return 0
        fi
        sleep 0.1
    done
    workspace_call tmux list-windows -t '=workspace:' -F '#{window_id}:#{window_name}:#{window_panes}' >&2
    return 1
}

# Use a fresh server to verify the default profile independently of the legacy one.
for agent in codex claude; do
    printf '#!/bin/sh\nIFS= read -r line\n' > "$root/$agent"
    chmod +x "$root/$agent"
done
workspace_call up -d workspace
first_window=$(workspace_call tmux display-message -p -t '=workspace:' '#{window_id}')
first_work=$(workspace_call tmux display-message -p -t "$first_window" '#{pane_id}')
second_window=$(workspace_call tmux new-window -dP -F '#{window_id}' -t '=workspace:' -n worker)
second_work=$(workspace_call tmux display-message -p -t "$second_window" '#{pane_id}')
await_workspace "$first_window"
await_workspace "$second_window"
[ "$(workspace_call tmux show-options -gv prefix)" = C-a ]
[ "$(workspace_call tmux show-options -gv mode-keys)" = vi ]
workspace_call tmux list-keys -T prefix h | grep -F 'select-pane -L' >/dev/null
workspace_call tmux list-keys -T prefix l | grep -F 'select-pane -R' >/dev/null
workspace_call tmux send-keys -t "$first_work" -l "'$root/codex'"
workspace_call tmux send-keys -t "$first_work" Enter
workspace_call tmux send-keys -t "$second_work" -l "'$root/claude'"
workspace_call tmux send-keys -t "$second_work" Enter
first_agents=$(agent_list_pane "$first_window")
second_agents=$(agent_list_pane "$second_window")
await_agent "$first_agents" Codex
workspace_call tmux select-window -t "$second_window"
await_agent "$second_agents" 'Claude Code'
if workspace_call tmux capture-pane -p -t "$first_agents" | grep -F 'Claude Code'; then
    exit 1
fi
if workspace_call tmux capture-pane -p -t "$second_agents" | grep -F Codex; then
    exit 1
fi
workspace_call up -d workspace
await_workspace "$first_window"
await_workspace "$second_window"
[ "$(agent_list_pane "$first_window")" = "$first_agents" ]
[ "$(agent_list_pane "$second_window")" = "$second_agents" ]

# A theme upgrade must refresh the sidebar without respawning the work pane.
work_pid=$(workspace_call tmux display-message -p -t "$second_work" '#{pane_pid}')
sidebar_pid=$(workspace_call tmux display-message -p -t "$second_agents" '#{pane_pid}')
workspace_call tmux set-option -p -t "$second_agents" @amux_panel_revision 3
workspace_call tmux set-option -g @amux_appearance old
workspace_call tmux set-option -g status-left 'old theme'
workspace_call tmux set-option -g status-bg red
workspace_call tmux set-option -gw window-status-last-style 'fg=red'
workspace_call up -d workspace
[ "$(agent_list_pane "$second_window")" = "$second_agents" ]
[ "$(workspace_call tmux display-message -p -t "$second_work" '#{pane_pid}')" = "$work_pid" ]
[ "$(workspace_call tmux display-message -p -t "$second_agents" '#{pane_pid}')" != "$sidebar_pid" ]
[ "$(workspace_call tmux show-options -gv status-bg)" = default ]
[ "$(workspace_call tmux show-options -gwv window-status-last-style)" = default ]
workspace_call tmux show-options -gv status-left | grep -F AMUX >/dev/null
await_agent "$second_agents" 'Claude Code'

# Chief edits a target's card. Worker edits and verification stay in that window.
workspace_call brief -t "$second_window" --task 'review pane' --done 'visible after reconnect'
current_socket="/tmp/harness-mux-$(id -u)/workspace-$socket.sock"
TMUX="$current_socket,0,0" TMUX_PANE="$second_work" "$mux" brief --next 'patch docs' --blocked 'need review'
workspace_call brief -t "$second_window" | grep -F 'review pane' >/dev/null
workspace_call brief -t "$second_window" | grep -F 'patch docs' >/dev/null
if workspace_call brief -t "$first_window" | grep -F 'review pane'; then
    exit 1
fi
context=$(workspace_call tmux list-panes -t "$second_window" -F '#{?#{==:#{@amux_panel},context},#{pane_id},}' | sed '/^$/d')
workspace_call tmux resize-window -t "$second_window" -x 120 -y 40
await_agent "$context" '作業票'
await_agent "$context" 'review pane'
await_agent "$context" 'patch docs'
await_agent "$context" 'need review'
workspace_call brief -t "$second_window" check -label 'local smoke' -- /bin/sh -c 'printf verified' | grep -F verified >/dev/null
await_agent "$context" '成功'
if workspace_call tmux capture-pane -p -t "$context" | grep -F '▀'; then
    exit 1
fi

# An older context pane is refreshed on its own, retaining the work card.
context_pid=$(workspace_call tmux display-message -p -t "$context" '#{pane_pid}')
sidebar_pid=$(workspace_call tmux display-message -p -t "$second_agents" '#{pane_pid}')
workspace_call tmux set-option -p -t "$context" @amux_panel_revision 3
workspace_call up -d workspace
await_workspace "$second_window"
[ "$(workspace_call tmux display-message -p -t "$context" '#{pane_pid}')" != "$context_pid" ]
[ "$(workspace_call tmux display-message -p -t "$second_agents" '#{pane_pid}')" = "$sidebar_pid" ]
[ "$(workspace_call tmux display-message -p -t "$second_work" '#{pane_pid}')" = "$work_pid" ]
await_agent "$context" 'review pane'
await_agent "$context" 'local smoke'
status=0
workspace_call brief -t "$second_window" check -label 'failing check' -- /bin/sh -c 'exit 7' || status=$?
[ "$status" = 7 ]
await_agent "$context" '失敗 (7)'
workspace_call brief -t "$second_window" --blocked ''
if workspace_call brief -t "$second_window" | grep -F 'need review'; then
    exit 1
fi
workspace_call brief -t "$second_window" | grep -F 'failing check' >/dev/null
workspace_call brief -t "$second_window" --task 'different task'
if workspace_call brief -t "$second_window" | grep -F 'failing check'; then
    exit 1
fi
workspace_call tmux list-keys -T prefix '?' | grep -F 'display-menu' >/dev/null

# Removing the final work pane should close the window and its sidebars.
workspace_call tmux kill-pane -t "$second_work"
await_workspace_windows "$first_window"

# Normal Chief exit closes its dedicated window and sidebars, leaving the worker.
printf '{"chief":{"command":["%s","literal;","$(false)"]}}\n' "$root/chief" > "$root/workspace-chief.json"
start_workspace_chief() {
    "$mux" -L "workspace-$socket" -config "$root/workspace-chief.json" chief workspace
    chief_pane=$(workspace_call tmux show-options -v -t workspace @harness_mux_chief_pane)
    chief_window=$(workspace_call tmux display-message -p -t "$chief_pane" '#{window_id}')
    await_workspace "$chief_window"
}
start_workspace_chief

# The Chief tracks live agents in other windows and reads their current cards.
chief_agents=$(agent_list_pane "$chief_window")
workspace_call tmux resize-window -t "$chief_window" -x 120 -y 30
workspace_call tmux select-window -t "$chief_window"
await_agent "$chief_agents" '担当 1 件'
await_agent "$chief_agents" Chief
workspace_call tmux rename-window -t "$first_window" '実装班'
first_index=$(workspace_call tmux display-message -p -t "$first_window" '#{window_index}')
workspace_call brief -t "$first_window" --task '日本語で検証する'
await_agent "$chief_agents" "$first_index: 実装班"
await_agent "$chief_agents" '依頼 日本語で検証する'

worker_window=$(workspace_call tmux new-window -dP -F '#{window_id}' -t '=workspace:' -n '調査班')
await_workspace "$worker_window"
worker_pane=$(workspace_call tmux display-message -p -t "$worker_window" '#{pane_id}')
extra_pane=$(workspace_call tmux split-window -vdP -F '#{pane_id}' -t "$worker_pane")
shell_window=$(workspace_call tmux new-window -dP -F '#{window_id}' -t '=workspace:' -n shell-only)
await_workspace "$shell_window"
workspace_call up -d elsewhere
elsewhere_pane=$(workspace_call tmux display-message -p -t '=elsewhere:' '#{pane_id}')
for target in "$worker_pane" "$extra_pane" "$elsewhere_pane"; do
    workspace_call tmux send-keys -t "$target" -l "'$root/claude'"
    workspace_call tmux send-keys -t "$target" Enter
done
await_agent "$(agent_list_pane '=elsewhere:')" 'Claude Code'
await_agent "$chief_agents" '担当 3 件'
worker_index=$(workspace_call tmux display-message -p -t "$worker_window" '#{window_index}')
await_agent "$chief_agents" "$worker_index: 調査班"
await_agent "$chief_agents" '依頼未登録'
for target in "$worker_pane" "$extra_pane"; do
    index=$(workspace_call tmux display-message -p -t "$target" '#{pane_index}')
    await_agent "$chief_agents" "P$index Claude Code"
done

workspace_call tmux resize-window -t "$chief_window" -x 76 -y 15
workspace_call brief -t "$worker_window" --task '短い依頼'
await_agent "$chief_agents" '依頼 短い依頼'
if workspace_call tmux capture-pane -p -t "$chief_agents" | grep -E '依頼未登録|shell-only'; then
    exit 1
fi
workspace_call tmux resize-window -t "$chief_window" -x 76 -y 7
await_agent "$chief_agents" 'ほか 2 件'
workspace_call tmux resize-window -t "$chief_window" -x 76 -y 15
workspace_call tmux send-keys -t "$extra_pane" done Enter
await_agent "$chief_agents" '担当 2 件'
# Only the agent exited, so the shell and the window are still available.
[ "$(workspace_call tmux display-message -p -t "$extra_pane" '#{pane_dead}')" = 0 ]
workspace_call tmux kill-window -t "$worker_window"
await_agent "$chief_agents" '担当 1 件'
if workspace_call tmux capture-pane -p -t "$chief_agents" | grep -E '調査班|Claude Code'; then
    exit 1
fi
# A linked window counts at the index it has in the Chief's session.
workspace_call tmux link-window -d -s '=elsewhere:' -t '=workspace:9'
await_agent "$chief_agents" '担当 2 件'
elsewhere_name=$(workspace_call tmux display-message -p -t '=elsewhere:' '#{window_name}')
await_agent "$chief_agents" "9: $elsewhere_name"
workspace_call tmux unlink-window -t '=workspace:9'
await_agent "$chief_agents" '担当 1 件'
workspace_call tmux send-keys -t "$first_work" done Enter
await_agent "$chief_agents" '担当 0 件'
workspace_call tmux kill-window -t "$shell_window"
workspace_call tmux kill-session -t '=elsewhere'
workspace_call tmux send-keys -t "$chief_pane" done Enter
await_workspace_windows "$first_window"
[ "$(workspace_call tmux display-message -p -t '=workspace:' '#{E:@harness_mux_chief_format}')" = '' ]
await_workspace "$first_window"

# A work pane sharing the Chief's window survives the same normal exit.
start_workspace_chief
shared_worker=$(workspace_call tmux split-window -vdP -t "$chief_pane" -F '#{pane_id}')
workspace_call tmux select-pane -t "$shared_worker"
workspace_call tmux send-keys -t "$shared_worker" -l "'$root/claude'"
workspace_call tmux send-keys -t "$shared_worker" Enter
workspace_call tmux select-window -t "$chief_window"
chief_agents=$(agent_list_pane "$chief_window")
await_agent "$chief_agents" 'Claude Code'
await_agent "$chief_agents" '担当 0 件'
workspace_call tmux send-keys -t "$chief_pane" done Enter
await_workspace "$chief_window"
[ "$(workspace_call tmux display-message -p -t "$chief_window" '#{pane_id}')" = "$shared_worker" ]
await_agent "$chief_agents" 'エージェント'
for _ in $(seq 1 80); do
    if ! workspace_call tmux capture-pane -p -t "$chief_agents" | grep -Fq '担当'; then
        printf '%s\n' 'amux smoke passed'
        exit 0
    fi
    sleep 0.1
done
exit 1
