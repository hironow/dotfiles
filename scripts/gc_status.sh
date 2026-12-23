#!/usr/bin/env bash

# ==============================================================================
# Disk-GC status across both self-hosted runners (ADR 0035)
# ------------------------------------------------------------------------------
# Answers one question: *is the collection actually happening?*
#
# This exists because "installed" and "working" turned out to be different
# things. The job-completed hook sat in `.env` looking correct for 877 jobs
# while the runner rejected it every single time — the runner validates the
# hook path and refuses anything not ending in .sh/.ps1/.js, and the failure
# only ever surfaced inside the job's own Worker log. So this reports the
# *effect* (did a run happen, did the hook execute) rather than the presence of
# the wiring, and it re-checks the extension explicitly.
#
# Read-only. Shows the Windows and WSL legs together when run from Windows.
# ==============================================================================

set -eu

DISTRO="${RUNNER_GC_WSL_DISTRO:-Ubuntu}"
TASK="${RUNNER_GC_TASK_NAME:-dotfiles-runner-gc}"
AUTOTASK="${RUNNER_GC_AUTOSTART_TASK_NAME:-dotfiles-wsl-autostart}"

_win=0
case "$(uname -s)" in
  MINGW* | MSYS* | CYGWIN*) _win=1 ;;
esac

# Captured ONCE, before either leg runs: the WSL probe itself boots the
# distro, so any check made after it would always read "running" — an
# order-dependent silent pass. --quiet keeps the output to bare names, and
# WSL_UTF8=1 (with a \0-strip fallback) tames wsl.exe's UTF-16 default.
_distro_running=unknown
if [ "$_win" -eq 1 ]; then
  if MSYS_NO_PATHCONV=1 MSYS2_ARG_CONV_EXCL='*' WSL_UTF8=1 \
      wsl.exe --list --quiet --running 2>/dev/null | tr -d '\r\0' | grep -qxF "$DISTRO"; then
    _distro_running=yes
  else
    _distro_running=no
  fi
fi

_ok()   { printf '  \033[32mOK\033[0m    %s\n' "$1"; }
_warn() { printf '  \033[33mWARN\033[0m  %s\n' "$1"; }
_bad()  { printf '  \033[31mFAIL\033[0m  %s\n' "$1"; }
_info() { printf '        %s\n' "$1"; }

# The runner rejects a hook whose path does not end in one of these, so a value
# that "looks fine" can still never run. Anything with arguments is a command
# line, not a path, and fails the same validation.
_check_hook() {
  case "$1" in
    '')            _bad  "hook: not set" ;;
    *' '*)         _bad  "hook: has arguments, so it is not a path — the runner rejects it: $1" ;;
    *.sh | *.ps1 | *.js) _ok "hook: $1" ;;
    *)             _bad  "hook: missing a .sh/.ps1/.js extension — the runner rejects it: $1" ;;
  esac
}

# --- WSL leg ----------------------------------------------------------------
# The rendered probe output is CAPTURED (not streamed) into _WSL_RAW so later
# sections can consult what this leg found without re-probing. The `|| ...`
# guards are load-bearing: under `set -e` a failing command substitution in an
# assignment aborts the whole script, where the old direct pipeline merely
# returned non-zero.
_WSL_RAW=""
_wsl_status() {
  echo "── WSL leg (distro '${DISTRO}') ─────────────────────────────"
  if [ "$_win" -eq 1 ]; then
    _WSL_RAW="$(MSYS_NO_PATHCONV=1 MSYS2_ARG_CONV_EXCL='*' \
      wsl.exe -d "$DISTRO" -u root -e bash -lc "$(_wsl_probe)" 2>&1 | tr -d '\r\0')" || \
      { _bad "could not query the distro"; _WSL_RAW=""; }
  else
    # shellcheck disable=SC2091  # deliberately executing the generated probe
    _WSL_RAW="$(eval "$(_wsl_probe)")" || _WSL_RAW=""
  fi
  [ -n "$_WSL_RAW" ] && printf '%s\n' "$_WSL_RAW"
  echo
}

# Emitted as one script so it runs in a single wsl.exe round trip.
_wsl_probe() {
  cat <<'PROBE'
_ok()   { printf '  \033[32mOK\033[0m    %s\n' "$1"; }
_warn() { printf '  \033[33mWARN\033[0m  %s\n' "$1"; }
_bad()  { printf '  \033[31mFAIL\033[0m  %s\n' "$1"; }
_info() { printf '        %s\n' "$1"; }

if systemctl is-active runner-gc.timer >/dev/null 2>&1; then
  _ok "timer: active ($(systemctl is-enabled runner-gc.timer 2>/dev/null))"
  systemctl list-timers runner-gc.timer --no-pager --no-legend 2>/dev/null |
    awk '{print "next "$1" "$2" "$3", last "$5" "$6" "$7}' | while read -r l; do _info "$l"; done
else
  _bad "timer: not active (run: just runner-gc-install)"
fi

_res="$(systemctl show runner-gc.service -p Result --value 2>/dev/null)"
if [ "$_res" = "success" ]; then
  _ok "last timer run: success"
else
  _warn "last timer run: ${_res:-unknown}"
fi

# Effect, not wiring: did an unattended run actually collect anything?
_ran="$(journalctl -u runner-gc.service --since '-24 hours' -o cat 2>/dev/null | grep -c 'start (retention' || true)"
_skip="$(journalctl -u runner-gc.service --since '-24 hours' -o cat 2>/dev/null | grep -c 'SKIP:' || true)"
if [ "${_ran:-0}" -gt 0 ]; then
  _ok "timer runs in 24h: ${_ran} collected, ${_skip} skipped (a job was running)"
else
  _warn "timer runs in 24h: 0 collected, ${_skip:-0} skipped — jobs may be running back-to-back"
fi

for _p in /usr/local/bin/disk-gc /usr/local/bin/runner-gc.sh; do
  if [ -x "$_p" ]; then
    _ok "payload: $_p"
  else
    _bad "payload: $_p missing (run: just runner-gc-install)"
  fi
done
[ -e /usr/local/bin/runner-gc ] && _warn "legacy extensionless payload still present: /usr/local/bin/runner-gc"

for _d in /home/*/actions-runner* /root/actions-runner* /opt/actions-runner*; do
  [ -f "${_d}/config.sh" ] || continue
  _h="$(grep -h '^ACTIONS_RUNNER_HOOK_JOB_COMPLETED=' "${_d}/.env" 2>/dev/null | cut -d= -f2-)"
  case "$_h" in
    # `continue`, because the verdict below only counts job logs newer than
    # `.env`. Without a hook key those jobs prove nothing, and printing a
    # green "accepted in all N job(s)" under a red "not set" reads as proof
    # the mechanism works.
    '')            _bad  "hook: not set in ${_d}/.env"; continue ;;
    *' '*)         _bad  "hook: has arguments, so it is not a path — the runner rejects it: $_h" ;;
    *.sh|*.ps1|*.js) _ok "hook: $_h" ;;
    *)             _bad  "hook: missing a .sh/.ps1/.js extension — the runner rejects it: $_h" ;;
  esac
  # The rejection is only ever logged inside the job, so surface it here.
  # Only jobs newer than the hook's own configuration count: rejections from
  # before a repair are history, and leaving them red would train the reader to
  # ignore this line.
  # Anchored on the hook path, and literal (-F): a Worker log also carries the
  # job payload, so grepping the bare phrase matches any PR whose body quotes
  # it. That fired here — a PR about this very message turned status red while
  # the hook was fine. The runner always names the path it refused, and a
  # payload quoting the phrase does not carry this runner's hook value.
  _rej="$(find "${_d}/_diag" -name 'Worker_*.log' -newer "${_d}/.env" \
    -exec grep -lF "${_h} is not a valid path to a script" {} + 2>/dev/null | wc -l)"
  _since="$(find "${_d}/_diag" -name 'Worker_*.log' -newer "${_d}/.env" 2>/dev/null | wc -l)"
  if [ "${_rej:-0}" -gt 0 ]; then
    _bad "hook REJECTED in ${_rej} of the ${_since} job(s) since it was configured"
  elif [ "${_since:-0}" -gt 0 ]; then
    _ok "hook: accepted in all ${_since} job(s) since it was configured"
  else
    _warn "hook: no jobs have run since it was configured — unproven"
  fi
done

# Reboot-recovery contract (mirrors wsl_autostart.ps1): systemd must be up
# and a runner unit loaded — `is-active 'actions.runner.*'` exits 0 on ZERO
# matches, so count units instead of trusting a glob.
_sys="$(systemctl is-system-running 2>/dev/null || true)"
case "$_sys" in
  running | degraded) : ;;
  *) _bad "systemd: ${_sys:-absent} — run: just wsl-conf, then wsl --shutdown" ;;
esac
_units="$(systemctl list-units --type=service --all --no-legend --plain 'actions.runner.*' 2>/dev/null | grep -c . || true)"
if [ "${_units:-0}" -eq 0 ]; then
  _bad "runner service: no actions.runner.* unit loaded"
else
  # pgrep exits 1 on zero matches; without `|| true` the `set -e` shell
  # running this probe on a native Linux host would abort mid-report.
  _lis="$(pgrep -cx Runner.Listener || true)"
  if [ "${_lis:-0}" -gt 1 ]; then
    _bad "runner: ${_lis} Runner.Listener processes — a duplicate was launched outside systemd"
  elif [ "${_lis:-0}" -eq 1 ]; then
    _ok "runner: single Runner.Listener"
  else
    _warn "runner: no Runner.Listener — service down?"
  fi
fi

# WSL terminates a distro ~1 min after its last CLIENT exits — systemd
# services inside do not count. The autostart task's keepalive client is what
# lets the runner outlive closed terminals. Bracketed pattern: unescaped it
# would match this probe's own command line.
_ka="$(pgrep -fc 'dotfiles-wsl-keepaliv[e]' || true)"
if [ "${_ka:-0}" -ge 1 ]; then
  _ok "keepalive: attached — distro survives closed terminals"
else
  _warn "keepalive: not attached — distro stops ~1min after the last terminal closes (run: just runner-gc-install)"
fi

printf '        disk: %s\n' "$(df -h / | awk 'NR==2 {print $3" used, "$4" avail ("$5")"}')"
PROBE
}

# --- Windows leg ------------------------------------------------------------
_WIN_RAW=""
_windows_status() {
  echo "── Windows leg ──────────────────────────────────────────────"

  case "$_distro_running" in
    yes) _ok "distro '${DISTRO}': running" ;;
    no)  _warn "distro '${DISTRO}': stopped — autostart fires at next logon (start now: wsl -d ${DISTRO})" ;;
  esac

  # -NonInteractive so this never blocks; all of it is read-only.
  _WIN_RAW="$(powershell.exe -NoProfile -NonInteractive -Command "
    \$t = Get-ScheduledTask -TaskName '$TASK' -ErrorAction SilentlyContinue
    if (-not \$t) { 'FAIL|scheduled task ''$TASK'' not registered (run: just runner-gc-install)' }
    else {
      \$i = \$t | Get-ScheduledTaskInfo
      'OK|scheduled task: ' + \$t.State
      \$lt = \$t.Principal.LogonType
      if (\$lt -eq 'S4U' -or \$lt -eq 'Password' -or \$lt -eq 'ServiceAccount') {
        'OK|principal: ' + \$lt + ' (fires while logged off)'
      } else {
        'WARN|principal: ' + \$lt + ' — only fires while that account is signed in'
      }
      if (\$i.LastRunTime.Year -lt 2000) { 'WARN|last run: never since registration' }
      elseif (\$i.LastTaskResult -eq 0)  { 'OK|last run: ' + \$i.LastRunTime + ' (result 0)' }
      # 0x41301 (SCHED_S_TASK_RUNNING = 267009): the hourly sweep is simply
      # mid-run right now — same exemption the autostart task gets below.
      elseif (\$i.LastTaskResult -eq 267009) { 'OK|last run: running now (result 267009 = still executing)' }
      else { 'FAIL|last run: ' + \$i.LastRunTime + ' (result ' + \$i.LastTaskResult + ')' }
      'INFO|next run: ' + \$i.NextRunTime
    }
    \$a = Get-ScheduledTask -TaskName '$AUTOTASK' -ErrorAction SilentlyContinue
    if (-not \$a) { 'FAIL|autostart task ''$AUTOTASK'' not registered (run: just runner-gc-install)' }
    else {
      # Judged by trigger shape, not principal: a logon task is Interactive by
      # design (the S4U warning above would be a permanent false alarm here),
      # and LastTaskResult stays 0 even when the already-running valve
      # short-circuits, so the trigger class is the only structural check
      # that means anything before the first real reboot.
      \$trig = @(\$a.Triggers | ForEach-Object { \$_.CimClass.CimClassName })
      if (\$trig -contains 'MSFT_TaskLogonTrigger') { 'OK|autostart task: logon trigger (' + \$a.State + ')' }
      else { 'FAIL|autostart task: no logon trigger — re-run: just runner-gc-install' }
      # The task blocks forever as the keepalive, so while healthy its
      # LastTaskResult is 0x41301 (SCHED_S_TASK_RUNNING = 267009), not 0.
      # 0x800710E0 (2147946720, 'the operator or administrator has refused
      # the request'): Task Scheduler refusing a SECOND start under
      # MultipleInstances=IgnoreNew while the keepalive instance is alive -
      # the defence working, not a failure (lived 2026-08-22 / 2026-09-08).
      # OK only while State is Running; a refused start on a task that is
      # NOT running stays FAIL.
      \$ai = \$a | Get-ScheduledTaskInfo
      if (\$ai.LastRunTime.Year -ge 2000 -and \$ai.LastTaskResult -ne 0 -and \$ai.LastTaskResult -ne 267009) {
        if (\$ai.LastTaskResult -eq 2147946720 -and \$a.State -eq 'Running') {
          'OK|autostart last run: duplicate start refused (0x800710E0) while the keepalive instance is running'
        } else {
          'FAIL|autostart last run: ' + \$ai.LastRunTime + ' (result ' + \$ai.LastTaskResult + ')'
        }
      }
    }
    # A task that starts a console program directly opens a console window in
    # the owner's session every run (the watchdog: every 5 min, lived
    # 2026-11-18). dotfiles' tasks start through run-hidden; one registered
    # before that stays until it is re-installed from an elevated terminal.
    foreach (\$n in @('$TASK', '$AUTOTASK', 'dotfiles-runner-watchdog')) {
      \$x = Get-ScheduledTask -TaskName \$n -ErrorAction SilentlyContinue
      if (\$x -and (\$x.Actions[0].Execute -notlike '*\\run-hidden.exe')) {
        'WARN|' + \$n + ': starts ' + \$x.Actions[0].Execute + ' directly - a console window opens each run (re-install it from an elevated terminal: docs/runbook/windows-host.md)'
      }
    }
    \$roots = @(\"\$env:USERPROFILE\actions-runner-win\", \"\$env:USERPROFILE\actions-runner\", 'C:\actions-runner') |
      Where-Object { Test-Path (Join-Path \$_ 'config.cmd') }
    if (-not \$roots) { 'INFO|no native Windows runner installed' }
    foreach (\$r in \$roots) {
      # Service state first: a Stopped or Disabled service is the silent
      # killer found live (2026-08-20) — GitHub shows the runner offline and
      # nothing on the host says so.
      # Judged on EFFECT, not mechanism: this host deliberately toggles
      # between service mode and interactive run.cmd mode, so a bare
      # service-Stopped alarm would stand permanently. FAIL only when the
      # service is not Running AND no Runner.Listener process exists.
      \$rc = Join-Path \$r '.runner'
      if (Test-Path \$rc) {
        \$cfgj = Get-Content \$rc | ConvertFrom-Json
        \$ownr = ((\$cfgj.gitHubUrl -replace '^https?://github\.com/','').TrimEnd('/')) -replace '/','-'
        \$sname = 'actions.runner.' + \$ownr + '.' + \$cfgj.agentName
        \$svc = Get-Service -Name \$sname -ErrorAction SilentlyContinue
        \$lsn = @(Get-Process -Name 'Runner.Listener' -ErrorAction SilentlyContinue)
        if (\$svc -and \$svc.Status -eq 'Running') {
          'OK|service: Running (StartType=' + \$svc.StartType + ')'
        } elseif (\$lsn.Count -gt 0) {
          # A listener outside the service is DELIBERATE when the dotfiles
          # interactive-mode logon task exists (GUI e2e boxes; see
          # runner_mode_win.ps1) - report OK, or the standing false alarm
          # trains the reader to ignore the line.
          if (Get-ScheduledTask -TaskName 'dotfiles-runner-interactive' -ErrorAction SilentlyContinue) {
            'OK|interactive mode: logon task + listener in session ' + \$lsn[0].SessionId + ' (service ' + \$(if (\$svc) { [string]\$svc.StartType } else { 'absent' }) + ')'
          } else {
            'WARN|service: ' + \$(if (\$svc) { [string]\$svc.Status } else { 'not installed' }) + ' but Runner.Listener runs outside it (run.cmd mode?) — stops at logoff'
          }
        } elseif (-not \$svc) {
          'FAIL|service ''' + \$sname + ''' not installed and no listener (run: just runner-svc-install)'
        } elseif (\$svc.StartType -eq 'Disabled') {
          'FAIL|service: ' + \$svc.Status + ' + StartType=Disabled — silently offline (run: just runner-svc-install)'
        } else {
          'FAIL|service: ' + \$svc.Status + ' (StartType=' + \$svc.StartType + ') and no listener — run: just runner-svc-install'
        }
      } else { 'WARN|no .runner config in ' + \$r + ' — runner never configured' }
      \$env_ = Join-Path \$r '.env'
      \$h = ''
      if (Test-Path \$env_) {
        \$line = Get-Content \$env_ | Where-Object { \$_ -match '^ACTIONS_RUNNER_HOOK_JOB_COMPLETED=' }
        if (\$line) { \$h = (\$line -split '=',2)[1] }
      }
      if (-not \$h) { 'FAIL|hook: not set in ' + \$env_; continue }
      elseif (\$h -match '\s') { 'FAIL|hook: has arguments, so it is not a path — the runner rejects it: ' + \$h }
      elseif (\$h -match '\.(ps1|sh|js)\$') { 'OK|hook: ' + \$h }
      else { 'FAIL|hook: missing a .sh/.ps1/.js extension — the runner rejects it: ' + \$h }
      # Only jobs newer than the hook's own configuration count; rejections from
      # before a repair are history and would train the reader to ignore this.
      \$cfg = if (Test-Path \$env_) { (Get-Item \$env_).LastWriteTime } else { [datetime]::MaxValue }
      \$since = @(Get-ChildItem (Join-Path \$r '_diag') -Filter 'Worker_*.log' -ErrorAction SilentlyContinue |
        Where-Object { \$_.LastWriteTime -gt \$cfg })
      # -SimpleMatch and anchored on \$h: a Worker log carries the job payload,
      # so the bare phrase also matches a PR body that quotes it.
      \$rej = @(\$since | Where-Object { Select-String -Path \$_.FullName -SimpleMatch -Pattern (\$h + ' is not a valid path to a script') -Quiet -ErrorAction SilentlyContinue })
      if (\$rej.Count -gt 0) { 'FAIL|hook REJECTED in ' + \$rej.Count + ' of the ' + \$since.Count + ' job(s) since it was configured' }
      elseif (\$since.Count -gt 0) { 'OK|hook: accepted in all ' + \$since.Count + ' job(s) since it was configured' }
      else { 'WARN|hook: no jobs have run since it was configured — unproven' }
    }
    \$d = Get-PSDrive C
    'INFO|disk: C: {0:N1} GB free of {1:N1} GB' -f (\$d.Free/1GB), ((\$d.Free+\$d.Used)/1GB)
  " 2>/dev/null | tr -d '\r\0')" || { _WIN_RAW=""; _bad "could not query PowerShell"; }
  # Rendered from the capture, not a pipeline: a `... | while read` subshell
  # would discard anything this leg wanted to remember for later sections.
  [ -n "$_WIN_RAW" ] && while IFS='|' read -r _lvl _msg; do
    case "$_lvl" in
      OK) _ok "$_msg" ;;
      WARN) _warn "$_msg" ;;
      FAIL) _bad "$_msg" ;;
      *) _info "$_msg" ;;
    esac
  done <<EOF
$_WIN_RAW
EOF
  echo
}

# --- GitHub (the server's view) ----------------------------------------------
# The local probes can be all green while GitHub shows a runner offline (dead
# broker session, server-side registration purge — both seen live 2026-08-20).
# Compose one `name|url|local_up|restart_hint` line per local runner and let
# gc_github_status.sh ask the server. local_up comes from the captured leg
# output (_WIN_RAW/_WSL_RAW) — the reason the legs capture at all.
_github_status() {
  _here="$(cd "$(dirname "$0")" && pwd)"
  _lines=""

  _ident() {  # $1 = .runner JSON text; prints "name|url" (empty when unparsable)
    _n="$(printf '%s\n' "$1" | sed -n 's/.*"agentName": *"\([^"]*\)".*/\1/p' | head -1)"
    _u="$(printf '%s\n' "$1" | sed -n 's/.*"gitHubUrl": *"\([^"]*\)".*/\1/p' | head -1)"
    if [ -n "$_n" ] && [ -n "$_u" ]; then printf '%s|%s\n' "$_n" "$_u"; fi
    return 0
  }

  _unit_for() {  # $1=name $2=url → the unit name the runner registers
    # Scope slashes become dashes, name spaces become underscores — the same
    # normalisation the runner itself applies (observed on both legs live).
    _p="${2#https://github.com/}"; _p="${_p#http://github.com/}"; _p="${_p%/}"
    printf 'actions.runner.%s.%s.service' \
      "$(printf '%s' "$_p" | tr '/' '-')" "$(printf '%s' "$1" | tr ' ' '_')"
  }

  if [ "$_win" -eq 1 ]; then
    _uphome="$(cygpath -u "${USERPROFILE:-}" 2>/dev/null || printf '%s' "$HOME")"
    _win_up=0
    # 'runs outside it' = the run.cmd-mode WARN: the listener is up either way.
    case "$_WIN_RAW" in *'service: Running'* | *'runs outside it'*) _win_up=1 ;; esac
    for _d in "${_uphome}/actions-runner-win" "${_uphome}/actions-runner" /c/actions-runner; do
      [ -f "${_d}/.runner" ] || continue
      _id="$(_ident "$(tr -d '\0\r' < "${_d}/.runner")")"
      [ -n "$_id" ] || continue
      # The plain restart is REFUSED while Runner.Worker lives (the in-flight
      # job guard) — exactly the zombie state — so the hint must name the
      # -Force escape hatch (just runner-svc-restart-force).
      _lines="${_lines}${_id}|${_win_up}|just runner-svc-restart (refused with 'a job is executing'? abandoning the hung job needs the -Force path: just runner-svc-restart-force)
"
    done
    _wsl_up=0
    case "$_WSL_RAW" in *'single Runner.Listener'*) _wsl_up=1 ;; esac
    _wsl_json="$(MSYS_NO_PATHCONV=1 MSYS2_ARG_CONV_EXCL='*' \
      wsl.exe -d "$DISTRO" -u root -e sh -c 'cat /home/*/actions-runner*/.runner /root/actions-runner*/.runner /opt/actions-runner*/.runner 2>/dev/null' 2>/dev/null | tr -d '\0\r')" || _wsl_json=""
    # Concatenated files parse pairwise: the Nth agentName belongs to the Nth
    # gitHubUrl (each .runner carries exactly one of each).
    _wn="$(printf '%s\n' "$_wsl_json" | sed -n 's/.*"agentName": *"\([^"]*\)".*/\1/p')"
    _wu="$(printf '%s\n' "$_wsl_json" | sed -n 's/.*"gitHubUrl": *"\([^"]*\)".*/\1/p')"
    _i=1
    while :; do
      _n="$(printf '%s\n' "$_wn" | sed -n "${_i}p")"
      [ -n "$_n" ] || break
      _u="$(printf '%s\n' "$_wu" | sed -n "${_i}p")"
      if [ -n "$_u" ]; then
        _lines="${_lines}${_n}|${_u}|${_wsl_up}|wsl -d ${DISTRO} -u root -e systemctl restart $(_unit_for "$_n" "$_u")
"
      fi
      _i=$((_i + 1))
    done
  else
    _loc_up=0
    case "$_WSL_RAW" in *'single Runner.Listener'*) _loc_up=1 ;; esac
    for _d in /home/*/actions-runner* /root/actions-runner* /opt/actions-runner*; do
      [ -f "${_d}/.runner" ] || continue
      _id="$(_ident "$(tr -d '\0\r' < "${_d}/.runner")")"
      [ -n "$_id" ] || continue
      _n="${_id%%|*}"; _u="${_id#*|}"
      _lines="${_lines}${_id}|${_loc_up}|sudo systemctl restart $(_unit_for "$_n" "$_u")
"
    done
  fi

  printf '%s' "$_lines" | bash "${_here}/gc_github_status.sh" || true
  echo
}

echo "🧹 disk-GC status"
echo
if [ "$_win" -eq 1 ]; then
  _windows_status
  _wsl_status
else
  _wsl_status
fi
_github_status
echo "Collect now: just runner-gc    Install/repair: just runner-gc-install"
