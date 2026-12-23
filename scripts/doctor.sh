#!/usr/bin/env bash
# Environment doctor: diagnostics and guardrails. Entrypoint: `just doctor`.
# Lives as a standalone script (not a justfile shebang body) so the recipe
# can stay a plain-bash one-liner that starts from any shell and any just
# version — a diagnostics tool must not depend on the machinery it diagnoses.
set -euo pipefail
# shellcheck source=scripts/ps_profile_lib.sh
. "$(dirname "${BASH_SOURCE[0]}")/ps_profile_lib.sh"

echo '🩺 Running environment doctor...'
# info counts INFO lines: a caveat or a fact about this host. It is shown, but
# it is neither a pass nor a problem, and it never changes the exit code.
ok=0; warn=0; err=0; info=0
log_ok(){ printf 'OK   %s%s\n' "$1" "${2:+ - $2}"; ok=$((ok+1)); }
log_warn(){ printf 'WARN %s%s\n' "$1" "${2:+ - $2}"; warn=$((warn+1)); }
log_err(){ printf 'ERR  %s%s\n' "$1" "${2:+ - $2}"; err=$((err+1)); }
log_info(){ printf 'INFO %s%s\n' "$1" "${2:+ - $2}"; info=$((info+1)); }
has(){ command -v "$1" >/dev/null 2>&1; }

# Core
if has bash; then log_ok 'bash' "$(bash --version | head -n1)"; else log_err 'bash' 'missing'; fi
if has git; then log_ok 'git' "$(git --version 2>/dev/null || true)"; else log_err 'git' 'missing'; fi

# Required container CLIs; diagnose the selected engine without starting it.
if has podman; then
  if ! _podman_cli=$(podman --version 2>/dev/null); then
    log_err 'podman' 'cannot read CLI version; check native installation and PATH'
  elif [[ ! $_podman_cli =~ ^podman(\.exe)?[[:space:]]+version[[:space:]]+([0-9]+)\. ]]; then
    log_err 'podman' 'unrecognized CLI version; Podman 5+ is required'
  elif [ "${BASH_REMATCH[2]}" -lt 5 ]; then
    log_err 'podman' "$_podman_cli; native Podman 5+ is required"
  elif _podman_engine=$(podman info --format '{{.Version.Version}}' 2>/dev/null); then
    if [[ ! $_podman_engine =~ ^([0-9]+)\. ]]; then
      log_err 'podman' 'selected engine version is unreadable'
    elif [ "${BASH_REMATCH[1]}" -lt 5 ]; then
      log_err 'podman' "selected engine $_podman_engine; Podman 5+ is required"
    else
      log_ok 'podman' "$_podman_cli; selected engine $_podman_engine reachable"
    fi
  else
    # Native Windows can keep the CLI with no machine and run the managed
    # containers in WSL; then no engine is a fact (ADR-0077). A machine that
    # exists but is unreachable, or a list that cannot be read, stays a WARN.
    # `machine list` only reads. (An if, not a case: the first
    # `case "$(uname -s)"` below is the Windows-only section.)
    _podman_os="$(uname -s)"
    if [[ $_podman_os == MINGW* || $_podman_os == MSYS* || $_podman_os == CYGWIN* ]] &&
      _podman_machines=$(podman machine list --format '{{.Name}}' 2>/dev/null) &&
      [ -z "$_podman_machines" ]; then
      log_info 'podman' 'CLI 5+ present; no Podman machine on native Windows (a machine is set up separately)'
    else
      log_warn 'podman' 'CLI 5+ present, selected engine unavailable; operator activation is separate'
    fi
  fi
else log_err 'podman' 'missing; run just podman-install'; fi
if has podman-compose; then
  if _podman_provider=$(podman-compose --version 2>&1); then
    log_ok 'podman-compose' "$_podman_provider"
  else
    log_err 'podman-compose' 'provider cannot run; check its mise-managed environment'
  fi
else log_err 'podman-compose' 'missing; install the declared mise tool'; fi
unset _podman_cli _podman_engine _podman_provider _podman_os _podman_machines

# Optional tools
if has just; then log_ok 'just' "$(just --version 2>/dev/null || true)"; else log_warn 'just' 'missing'; fi
if has uv; then log_ok 'uv' "$(uv --version 2>/dev/null || true)"; else log_warn 'uv' 'missing'; fi
if has mise; then log_ok 'mise' "$(mise --version 2>/dev/null || true)"; else log_warn 'mise' 'missing'; fi
# Homebrew is used on macOS. The justfile treats it as optional on Linux (WSL
# and mise-managed hosts have none; the Brewfile steps skip) and never uses it
# on native Windows, so a missing brew is only a WARN on macOS. (An if, not a
# case: the first `case "$(uname -s)"` below is the Windows-only section.)
brew_os="$(uname -s)"
if [ "$brew_os" = Linux ]; then
  if has brew; then log_ok 'brew' "$(brew --version | head -n1 2>/dev/null || true)"; else log_info 'brew' 'not installed (optional on Linux; Brewfile steps are skipped)'; fi
elif [[ $brew_os != MINGW* && $brew_os != MSYS* && $brew_os != CYGWIN* ]]; then
  if has brew; then log_ok 'brew' "$(brew --version | head -n1 2>/dev/null || true)"; else log_warn 'brew' 'missing'; fi
fi
# Check for disallowed Homebrew Docker packages on macOS. The standalone
# docker formula is a client, not a runtime; the same-named cask is not allowed.
# Keep the list and exception aligned with the Brewfile policy in repo-lint.
_brew_docker='docker docker-buildx docker-compose docker-credential-helper docker-desktop orbstack'
if [ "$(uname -s)" = Darwin ] && has brew; then
  if _brew_formulae="$(brew list --formula -1 2>/dev/null)" && _brew_casks="$(brew list --cask -1 2>/dev/null)"; then
    _brew_has=''
    _brew_fix=''
    for _kind in formula cask; do
      if [ "$_kind" = formula ]; then _brew_list="$_brew_formulae"; else _brew_list="$_brew_casks"; fi
      _brew_kind_has=''
      while IFS= read -r _pkg; do
        if [ "$_kind" = formula ] && [ "$_pkg" = docker ]; then continue; fi
        for _bad in $_brew_docker; do
          if [ "$_pkg" = "$_bad" ]; then _brew_kind_has="$_brew_kind_has $_pkg"; fi
        done
      done <<<"$_brew_list"
      if [ -n "$_brew_kind_has" ]; then
        _brew_has="$_brew_has$_brew_kind_has"
        _brew_fix="${_brew_fix:+$_brew_fix; }brew uninstall --$_kind$_brew_kind_has"
      fi
    done
    if [ -n "$_brew_has" ]; then
      log_warn 'brew-docker' "Homebrew has ${_brew_has# } (ADR 0067: use Podman); a new dump would fail repo-lint: $_brew_fix"
    else
      log_ok 'brew-docker' 'no disallowed Docker packages in Homebrew'
    fi
  else
    log_warn 'brew-docker' 'cannot list Homebrew packages; Docker packages are unchecked'
  fi
fi
# gcloud lives on Windows when the host is WSL (owner, 2026-11-13: one copy
# per machine), so WSL reports the Windows Cloud SDK as a fact, not a WARN
# (ADR 0066 D2). Only the installer's per-user and all-users places are
# looked at, on the /mnt/<drive>/ mounts. Elsewhere a missing gcloud WARNs.
if has gcloud; then
  log_ok 'gcloud' "$(gcloud --version 2>/dev/null | head -n1 || true)"
else
  _gcloud_windows=''
  if [ "$(uname -s)" = Linux ] && [[ $(uname -r) == *[Mm]icrosoft* ]]; then
    for _gcloud_cmd in /mnt/[a-zA-Z]/Users/*/"AppData/Local/Google/Cloud SDK/google-cloud-sdk/bin/gcloud.cmd" \
      /mnt/[a-zA-Z]/"Program Files"*/"Google/Cloud SDK/google-cloud-sdk/bin/gcloud.cmd"; do
      if [ -f "$_gcloud_cmd" ]; then
        _gcloud_windows="$_gcloud_cmd"
        break
      fi
    done
  fi
  if [ -n "$_gcloud_windows" ]; then
    log_info 'gcloud' "not in WSL; Windows has $_gcloud_windows (gcloud is used from Windows)"
  else
    log_warn 'gcloud' 'missing'
  fi
  unset _gcloud_windows _gcloud_cmd
fi
# pnpm comes per repo from corepack (ADR 0017), except on native Windows,
# which uses no pnpm (ADR 0070) and gets no row. (An if on its own uname, not
# a case: the first `case "$(uname -s)"` below is the Windows-only section.)
pnpm_os="$(uname -s)"
if [[ $pnpm_os == MINGW* || $pnpm_os == MSYS* || $pnpm_os == CYGWIN* ]]; then
  :
elif has pnpm; then
  log_ok 'pnpm' "$(pnpm --version 2>/dev/null || true)"
else
  log_warn 'pnpm' 'missing'
fi
if has npm; then log_ok 'npm' "$(npm --version 2>/dev/null || true)"; else log_warn 'npm' 'missing'; fi
if has rustc; then log_ok 'rustc' "$(rustc --version 2>/dev/null || true)"; else log_warn 'rustc' 'missing'; fi

# PATH duplicates (capture exit without aborting the script)
set +e
dup_out=$(just validate-path-duplicates 2>&1)
rc=$?
# the nested `just` prints its own "error: recipe ... failed" on the
# by-design exit 2; drop it so doctor shows a clean WARN, not a fake error
dup_out=$(printf '%s\n' "$dup_out" | grep -v '^error: recipe .* failed with exit code')
set -e
case $rc in
  0) log_ok 'PATH' 'no duplicate command names';;
  2) log_warn 'PATH' 'duplicate command names found'; echo "$dup_out";;
  *) log_warn 'PATH' 'validation error'; echo "$dup_out";;
esac

# Windows PATH contamination: only WSL mounts Windows drives under /mnt, so
# the check (and its line) exists only there.
if [ "$(uname -s)" = Linux ]; then
  case "$(uname -r)" in
    *[Mm]icrosoft*)
      set +e
      win_out=$(just validate-path-windows 2>&1)
      rc=$?
      win_out=$(printf '%s\n' "$win_out" | grep -v '^error: recipe .* failed with exit code')
      set -e
      case $rc in
        0) log_ok 'PATH-windows' 'no /mnt Windows leakage';;
        2) log_warn 'PATH-windows' 'Windows dirs leaking into PATH'; echo "$win_out";;
        *) log_warn 'PATH-windows' 'validation error'; echo "$win_out";;
      esac
      ;;
  esac
fi

# zsh is the supported interactive shell on Linux / WSL (.zshrc, USAGE.md,
# j-cc / j-pi). A bare WSL Ubuntu has none, and install.sh's zsh step does
# not use sudo, so it only points at the fix; doctor catches a missed step.
if [ "$(uname -s)" = Linux ]; then
  if ! has zsh; then
    # shellcheck disable=SC2016  # the $(command -v zsh) is for the user to run
    log_warn 'zsh' 'not installed -- run: sudo apt-get install -y zsh && chsh -s "$(command -v zsh)"'
  elif [ "${SHELL##*/}" != zsh ]; then
    log_warn 'zsh' "login shell is ${SHELL:-unknown} -- run: chsh -s $(command -v zsh)"
  else
    log_ok 'zsh' "login shell ${SHELL}"
  fi
fi

# WSLg clipboard tools are OS packages, not part of mise. Do not read or
# overwrite the clipboard during diagnostics; command presence and the
# Wayland socket are prerequisites, not proof of a Pi/Herdr UI copy action.
if [ "$(uname -s)" = Linux ]; then
  case "$(uname -r)" in
    *[Mm]icrosoft*)
      if ! has wl-copy || ! has wl-paste; then
        log_warn 'wsl-clipboard' 'wl-copy/wl-paste missing -- run: sudo apt-get update && sudo apt-get install -y wl-clipboard'
      elif [ -z "${WAYLAND_DISPLAY:-}" ] || [ -z "${XDG_RUNTIME_DIR:-}" ]; then
        log_warn 'wsl-clipboard' 'tools installed, but WAYLAND_DISPLAY/XDG_RUNTIME_DIR missing -- open a WSLg-enabled session'
      else
        case "$WAYLAND_DISPLAY" in
          /*) clipboard_socket="$WAYLAND_DISPLAY" ;;
          *) clipboard_socket="$XDG_RUNTIME_DIR/$WAYLAND_DISPLAY" ;;
        esac
        if [ -S "$clipboard_socket" ]; then
          log_ok 'wsl-clipboard' 'wl-copy/wl-paste installed; Wayland socket present (UI copy not tested)'
        else
          log_warn 'wsl-clipboard' 'tools installed, but Wayland socket missing -- check WSLg and session environment'
        fi
      fi
      ;;
  esac
fi

# Rogue npm-global AI CLIs shadowing the mise-managed versions (cross-platform).
# A stray `npm install -g` — codex's built-in `codex update` above all —
# installs into the active node's global and wins PATH over the mise npm
# backend, per node version. scripts/rogue_npm_globals.sh scans every node
# install; a non-zero exit means it could not resolve the installs dir (warn,
# do not claim clean).
set +e
rogue_out=$(bash scripts/rogue_npm_globals.sh detect 2>/dev/null)
rc=$?
set -e
if [ "$rc" -ne 0 ]; then
  log_warn 'npm-rogue' 'could not scan node installs (mise where node failed)'
elif [ -z "$rogue_out" ]; then
  log_ok 'npm-rogue' 'no rogue npm-global AI CLIs shadowing mise'
else
  n=$(printf '%s\n' "$rogue_out" | grep -c .)
  log_warn 'npm-rogue' "${n} rogue npm-global AI CLI install(s) shadow mise -- run: just prune-rogue-npm-globals"
  printf '%s\n' "$rogue_out" | sed 's/^/    /'
fi

# Python tools retired by ADR 0044 (mypy, pyright, duplicate ruff copies outside
# mise, mise ruff/ty versions the config no longer pins, the mypy VS Code
# extension). Cross-platform; scripts/retired_python_tools.sh does the scan.
set +e
retired_out=$(bash scripts/retired_python_tools.sh detect 2>/dev/null)
rc=$?
set -e
if [ "$rc" -ne 0 ]; then
  log_warn 'python-retired' 'could not scan for retired Python tools'
elif [ -z "$retired_out" ]; then
  log_ok 'python-retired' 'no retired Python tools (mypy / pyright / duplicate ruff) on this machine'
else
  n=$(printf '%s\n' "$retired_out" | grep -c .)
  log_warn 'python-retired' "${n} retired Python tool artefact(s) (ADR 0044) -- run: just prune-retired-python-tools"
  printf '%s\n' "$retired_out" | sed 's/^/    /'
fi

# The dump host alias (ADR 0030) decides which manifest add-scoop/add-brew/
# add-gcloud restore from. Unset on a machine with several recorded hosts,
# every restore recipe fails (2026-12-07); the resolver itself stays the
# single source of truth. WARN, not ERR: only the dump recipes are affected.
if dump_host="$(bash scripts/dump_host.sh resolve-restore '' 2>/dev/null)" && [ -n "$dump_host" ]; then
  log_ok 'dump-host' "restores from dump/$dump_host"
else
  log_warn 'dump-host' 'cannot resolve the dump host alias; add-scoop/add-brew/add-gcloud would fail -- run: just set-host <alias> (or export DOTFILES_HOST)'
fi

# Native Windows (MSYS/MINGW) environment assurance. Encodes the known
# fresh-Windows-host gotchas so the doctor teaches the fix instead of each
# recipe failing cryptically. WARN, not ERR: Git Bash workflows keep working
# without these, and self-check expects doctor to exit 0.
case "$(uname -s)" in
  MINGW*|MSYS*|CYGWIN*)
    # 1) just needs cygpath to run shebang recipes, and PowerShell sessions
    #    only see the persisted (registry) PATH — which a stock
    #    Git-for-Windows install leaves without Git\usr\bin. The in-process
    #    PATH is useless as a signal (Git Bash always self-prepends
    #    /usr/bin), so read the registry via powershell.exe.
    # powershell.exe by absolute path when it is not on PATH — a session
    # spawned from a broken persisted PATH (seen live: EMPTY Machine PATH)
    # has no System32, and the doctor must keep diagnosing exactly then.
    _powershell() {
      if command -v powershell.exe >/dev/null 2>&1; then
        powershell.exe "$@"
      else
        "$(cygpath -u "${SYSTEMROOT:-C:\\Windows}")/System32/WindowsPowerShell/v1.0/powershell.exe" "$@"
      fi
    }
    win_usr_bin="$(cygpath -w /usr/bin)"
    persisted_path="$(_powershell -NoProfile -Command \
      "[Environment]::GetEnvironmentVariable('Path','User') + ';' + [Environment]::GetEnvironmentVariable('Path','Machine')" \
      | tr -d '\r')"

    # 0) Machine PATH sanity. An empty (or System32-less) Machine PATH is a
    #    machine-level incident: every fresh shell is born without System32
    #    (no powershell.exe, where.exe, reg.exe...). Seen live 2026-08-16 —
    #    masked for a long time because interactive shells inherited an
    #    enriched PATH from their parent. Repair needs an ELEVATED shell and
    #    human review of machine-specific entries, so detect + advise only.
    machine_path="$(_powershell -NoProfile -Command \
      "[Environment]::GetEnvironmentVariable('Path','Machine')" | tr -d '\r')"
    if [[ "${machine_path,,}" == *'system32'* ]]; then
      log_ok 'win-machine-path' 'Machine PATH present (reaches System32)'
    else
      log_warn 'win-machine-path' "Machine PATH is empty or missing System32 (len=${#machine_path}) -- fresh shells have no System32 tools"
      echo '    Fix (dry-run first; -Apply self-elevates via UAC = ELEVATED write,'
      echo '    Registry.SetValue + ExpandString so %SystemRoot% stays expandable):'
      echo '    powershell -ExecutionPolicy Bypass -File scripts/restore_machine_path.ps1'
      echo '    powershell -ExecutionPolicy Bypass -File scripts/restore_machine_path.ps1 -Apply'
    fi
    # containment check in pure bash: MSYS grep -i can abort (core dump) on
    # registry PATH strings with non-UTF8 (cp932) bytes
    if [[ "${persisted_path,,}" == *"${win_usr_bin,,}"* ]]; then
      log_ok 'win-cygpath' "persisted PATH reaches ${win_usr_bin}"
    else
      log_warn 'win-cygpath' 'just shebang recipes fail from PowerShell (cygpath not on persisted PATH)'
      echo '    Fix: just harden-env   (or run in PowerShell, then open a new session:)'
      echo "    [Environment]::SetEnvironmentVariable('Path', ([Environment]::GetEnvironmentVariable('Path','User').TrimEnd(';') + ';${win_usr_bin}'), 'User')"
    fi

    # 1b) git itself: git.exe lives in Git\cmd, NOT usr\bin, so the check
    #     above passing says nothing about git. A persisted PATH without
    #     Git\cmd leaves every fresh non-Git-Bash session with no git at
    #     all (fetch/clone: command not found) — seen live on this host,
    #     masked for months because interactive shells inherited an
    #     enriched PATH from their parent.
    win_git_cmd="$(cygpath -w /cmd)"
    if [[ "${persisted_path,,}" == *"${win_git_cmd,,}"* ]]; then
      log_ok 'win-git-cmd' "persisted PATH reaches ${win_git_cmd}"
    else
      log_warn 'win-git-cmd' 'fresh (non-Git-Bash) sessions have no git (Git\cmd not on persisted PATH)'
      echo '    Fix: just harden-env   (or run in PowerShell, then open a new session:)'
      echo "    [Environment]::SetEnvironmentVariable('Path', ([Environment]::GetEnvironmentVariable('Path','User').TrimEnd(';') + ';${win_git_cmd}'), 'User')"
    fi

    # 1b2) bare-bash resolution: System32 carries the WSL launcher, and a
    #      bare `bash` (GitHub runner `shell: bash`, any native process)
    #      resolves through PATH order — so the Machine PATH must reach
    #      Git\bin BEFORE System32. Seen live 2026-08-21: the 2026-08-16
    #      Machine PATH rebuild dropped the historical ordering and CI bash
    #      steps on this box died inside a WSL distro (E#544, 'uv not on
    #      PATH' from C:\WINDOWS\system32\bash.EXE). Ordering-aware repair:
    #      restore_machine_path.ps1 now owns the prepend.
    #      Git may be scoop-installed (seen live 2026-09-08, trade): its bin
    #      is `...\git\current\bin`, so a `*\git\bin` suffix match warned
    #      forever. Derive the real Git\bin from the Git ROOT (dirname of
    #      `cygpath -w /cmd`, as win-git-cmd does) — NOT `cygpath -w /bin`,
    #      which msys aliases to usr\bin (the very directory the prepend ban
    #      excludes) — and compare entries by resolved path so the scoop
    #      `current` junction matches its versioned target.
    win_git_root="$(dirname "$(cygpath -w /cmd)")"
    git_bin_real="$(realpath -m "$(cygpath -u "${win_git_root}\\bin")" 2>/dev/null || true)"
    _git_bin_pos=-1
    _sys32_pos=-1
    _i=0
    while IFS= read -r _e; do
      _el="${_e,,}"
      _el="${_el%\\}"
      if [[ $_git_bin_pos -lt 0 && -n "$git_bin_real" ]]; then
        _er="$(realpath -m "$(cygpath -u "$_e" 2>/dev/null)" 2>/dev/null || true)"
        if [[ "$_er" == "$git_bin_real" ]]; then
          _git_bin_pos=$_i
        fi
      fi
      if [[ $_sys32_pos -lt 0 && ( "$_el" == *'\system32' ) ]]; then
        _sys32_pos=$_i
      fi
      _i=$((_i+1))
    done <<EOF_MP
$(printf '%s' "$machine_path" | tr ';' '\n')
EOF_MP
    if [[ $_git_bin_pos -ge 0 && ( $_sys32_pos -lt 0 || $_git_bin_pos -lt $_sys32_pos ) ]]; then
      log_ok 'win-bash-shadow' 'Machine PATH reaches Git\bin before System32 (bare bash = Git Bash)'
    else
      log_warn 'win-bash-shadow' 'bare bash resolves to System32 (WSL launcher) -- CI shell:bash steps on this box land inside a WSL distro'
      printf '%s\n' '    Fix (dry-run first; -Apply prepends Git\bin ahead of System32):'
      echo '    powershell -ExecutionPolicy Bypass -File scripts/restore_machine_path.ps1'
      echo '    powershell -ExecutionPolicy Bypass -File scripts/restore_machine_path.ps1 -Apply'
    fi

    # 1c) WSL ext4 read-only fallback: a corrupted vhdx makes WSL boot the
    #     distro on a tmpfs overlay ("mounted read-only as a fallback") —
    #     shells open, writes silently vanish, the runner turns zombie.
    #     Inspect ALREADY-RUNNING distros only (never boot WSL as a side
    #     effect); `wsl -l` output is UTF-16LE, hence the NUL strip.
    if command -v wsl.exe >/dev/null 2>&1; then
      # NOTE: no `case` (nor a double-semicolon in any form) inside this uname
      # branch — the repo-lint rule doctor-facts slices the branch up to the
      # first case terminator, so one here truncates what its checks see.
      # wsl.exe exits 127 when it cannot open a session (WSAETIMEDOUT under
      # memory pressure). Under `set -e` a bare assignment from it would end
      # the whole doctor, so a call that gives no answer is reported as not
      # checked (INFO, ADR-0066) and the doctor goes on.
      if ! _wlist="$(MSYS_NO_PATHCONV=1 wsl.exe -l --running -q 2>/dev/null | tr -d '\0\r')"; then
        log_info 'wsl-ext4' 'not checked: wsl.exe could not list the running distros'
        _wlist=''
      fi
      while IFS= read -r _wd; do
        [ -n "$_wd" ] || continue
        [[ "$_wd" == docker-desktop* ]] && continue
        _wroot="$(MSYS_NO_PATHCONV=1 MSYS2_ARG_CONV_EXCL='*' \
          wsl.exe -d "$_wd" -e findmnt -no FSTYPE,OPTIONS / 2>/dev/null | tr -d '\0\r')" || _wroot=''
        # Empty also covers a probe that succeeds with no output: `set -- ""`
        # below would leave no $2 for `set -u`.
        if [[ -z "$_wroot" ]]; then
          log_info "wsl-ext4-${_wd}" "'/' not checked: wsl.exe gave no answer"
          continue
        fi
        # judge fstype + FIRST option only: healthy roots carry
        # `errors=remount-ro` later in the option string
        # shellcheck disable=SC2086
        set -- $_wroot ""
        _wfs="$1" _wopt="${2%%,*}"
        if [[ "$_wfs" == ext4 && "$_wopt" == rw ]]; then
          log_ok "wsl-ext4-${_wd}" "'/' is ext4 rw"
        elif [[ "$_wfs" == overlay || "$_wfs" == tmpfs || ( "$_wfs" == ext4 && "$_wopt" == ro ) ]]; then
          log_warn "wsl-ext4-${_wd}" "'/' is '${_wroot}' — read-only fallback (ext4 corruption?)"
          echo '    Diagnose + repair runbook: just wsl-fsck'
        fi
      done <<EOF_WSL
$_wlist
EOF_WSL
    fi

    # 2) deploy-managed state: PowerShell profile blocks + global mise
    #    config. Stale mise config is the nastiest drift (an ungated
    #    sheldon aborts every `mise exec` recipe), so surface it early.
    ps_profile="$(resolve_ps_profile)"
    stale=''
    for marker in 'starship init' 'mise activate' 'mise node corepack'; do
      grep -qF "dotfiles managed block: ${marker}" "$ps_profile" 2>/dev/null \
        || stale="${stale}${stale:+, }profile:${marker##* }"
    done
    # starship is mise-managed: before `mise activate` its block skips
    # (unless mise shims are on the persisted PATH, as on runner hosts).
    if ps_profile_starship_before_mise "$ps_profile"; then
      stale="${stale}${stale:+, }profile:starship-before-mise"
    fi
    # An old mise block activates mise inside GitHub Actions jobs too, ahead
    # of the job's GITHUB_PATH (ADR 0086); deploy rewrites it.
    if ps_profile_mise_stale "$ps_profile"; then
      stale="${stale}${stale:+, }profile:mise-activate-outdated"
    fi
    if ps_profile_mise_unclosed "$ps_profile"; then
      log_warn 'win-profile-mise-unclosed' "the mise activate block in ${ps_profile} has no end marker -- close or remove it, then run: just deploy"
    fi
    cmp -s config/mise/config.toml "$HOME/.config/mise/config.toml" 2>/dev/null \
      || stale="${stale}${stale:+, }mise-config"
    if [ -z "$stale" ]; then
      log_ok 'win-deploy' 'PowerShell profile blocks + mise config in sync'
    else
      log_warn 'win-deploy' "stale/missing: ${stale} -- run: just deploy"
    fi
    # Deploys before the $PROFILE path was resolved wrote the blocks to the
    # legacy Documents path; with Documents redirected (OneDrive) pwsh never
    # loads that file, so the leftovers only mislead whoever reads it.
    ps_legacy="$(ps_profile_legacy)"
    if [ "$ps_legacy" != "$ps_profile" ] \
      && grep -qF 'dotfiles managed block:' "$ps_legacy" 2>/dev/null; then
      log_warn 'win-profile-legacy' "managed blocks in ${ps_legacy} (pwsh loads ${ps_profile}) -- run: just clean && just deploy"
    fi

    # 3) uv hardening: native Windows uv reads %APPDATA%\uv\uv.toml (not
    #    ~/.config/uv/uv.toml). Without it the 7-day quarantine is off and
    #    any `uv run` rewrites committed uv.locks (blocks commits via the
    #    pre-commit `just lint`).
    if [ -n "${APPDATA:-}" ] && [ -f "$(cygpath -u "$APPDATA")/uv/uv.toml" ]; then
      log_ok 'win-uv-hardening' 'APPDATA uv/uv.toml present (quarantine active)'
    else
      log_warn 'win-uv-hardening' 'APPDATA uv/uv.toml missing (uv quarantine off; uv.lock churn) -- run: just harden-env'
    fi

    # 4) Unix CLIs the hooks and `just check` shell out to (scoop-provided
    #    on Windows; absence fails as cryptic 'command not found's).
    if has jq && has shellcheck; then
      log_ok 'win-clis' 'jq + shellcheck present'
    else
      log_warn 'win-clis' 'missing jq and/or shellcheck -- run: scoop install jq shellcheck'
    fi

    # 5) WinGet copies of mise-managed AI CLIs. `winget install` drops a shim
    #    in WinGet/Links, which outranks mise on PATH — the same shadowing the
    #    npm-rogue check covers, reached by a different route.
    #
    #    This one hides: while an npm-global copy exists it wins the PATH race
    #    and the WinGet copy is invisible. Here `claude` ran from an npm-global
    #    copy until `just prune-rogue-npm-globals` removed it, at which point a
    #    WinGet 2.1.198 surfaced — six patches behind the 2.1.215 mise held.
    #    Nothing had reported the duplicate because nothing looked for it.
    winget_links="${HOME}/AppData/Local/Microsoft/WinGet/Links"
    winget_shadow=''
    if [ -d "$winget_links" ]; then
      for _wb in codex claude copilot pi rtk headroom; do
        # Only a duplicate matters: a WinGet copy of something mise does not
        # manage is just an install, not a shadow.
        if [ -e "${winget_links}/${_wb}" ] && mise which "$_wb" >/dev/null 2>&1; then
          winget_shadow="${winget_shadow}${_wb} "
        fi
      done
    fi
    if [ -n "$winget_shadow" ]; then
      log_warn 'winget-shadow' \
        "WinGet copies shadow mise on PATH: ${winget_shadow}-- run: winget uninstall --id <package>"
    else
      log_ok 'winget-shadow' 'no WinGet copies shadowing mise-managed CLIs'
    fi
    ;;
esac

# CA health and incidents: native Go binary, with source/policy freshness checks.
# Never compile/download as a side effect of diagnosing a broken environment.
_ca_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
_ca_bin="${_ca_root}/output/ca-doctor/ca-doctor"
case "$(uname -s)" in MINGW*|MSYS*|CYGWIN*) _ca_bin="${_ca_bin}.exe" ;; esac
if [ -x "$_ca_bin" ]; then
  _ca_rc=0
  _ca_args=()
  if [ "${CA_DOCTOR_OFFLINE:-0}" = 1 ]; then _ca_args+=(--offline); fi
  # --summary prints one line per client instead of one per test chain; the
  # full evidence stays in `just ca-doctor`.
  _ca_out="$("$_ca_bin" --source "${_ca_root}/tools/ca-doctor" --summary "${_ca_args[@]}" 2>&1)" || _ca_rc=$?
  _ca_ok=0; _ca_warn=0; _ca_err=0; _ca_info=0; _ca_bad=0
  while IFS= read -r line; do
    case "$line" in
      'OK   '*) _ca_ok=$((_ca_ok+1)) ;;
      'WARN '*) _ca_warn=$((_ca_warn+1)) ;;
      'ERR  '*) _ca_err=$((_ca_err+1)) ;;
      'INFO '*) _ca_info=$((_ca_info+1)) ;;
      *) _ca_bad=1 ;;
    esac
  done <<<"$_ca_out"
  # Check exit status AND findings before accepting even one OK line. A crash,
  # empty result or inconsistent protocol must not launder a partial success.
  _ca_valid=0
  if [ "$_ca_bad" -eq 0 ]; then
    if [ "$_ca_rc" -eq 0 ] && [ "$_ca_ok" -gt 0 ] && [ "$_ca_warn" -eq 0 ] && [ "$_ca_err" -eq 0 ]; then _ca_valid=1; fi
    if [ "$_ca_rc" -eq 1 ] && [ "$_ca_warn" -gt 0 ] && [ "$_ca_err" -eq 0 ]; then _ca_valid=1; fi
    if [ "$_ca_rc" -eq 2 ] && [ "$_ca_err" -gt 0 ]; then _ca_valid=1; fi
  fi
  # A binary built before --summary existed rejects it before its freshness
  # check, with exactly one `ERR  ca-arguments` line and exit 2. That is a
  # stale build, not a security finding, so ask for a rebuild instead.
  if [ "$_ca_rc" -eq 2 ] && [ "$_ca_err" -eq 1 ] && [ "$_ca_ok" -eq 0 ] && [ "$_ca_warn" -eq 0 ] && [ "$_ca_info" -eq 0 ] \
    && [ "${_ca_out#ERR  ca-arguments }" != "$_ca_out" ]; then
    log_warn 'ca-build' 'CA check binary does not support this checkout -- run: just ca-doctor-build; then just doctor (docs/runbook/ca-doctor.md)'
  elif [ "$_ca_valid" -eq 1 ]; then
    ok=$((ok+_ca_ok)); warn=$((warn+_ca_warn)); err=$((err+_ca_err)); info=$((info+_ca_info))
    printf '%s\n' "$_ca_out"
  else
    log_warn 'ca-check' "checker did not finish consistently (exit $_ca_rc); CA health/incident remediation unverified"
  fi
else
  log_warn 'ca-build' 'CA check unavailable -- run: just ca-doctor-build; then just doctor (docs/runbook/ca-doctor.md)'
fi
# --- end CA health and incidents ---

# Crypto keys and post-quantum readiness: native Go binary that reads this
# machine and never writes (ADR-0097). Its WARN lines are things to act on (an
# own RSA key, a key exchange ~/.ssh/config can fix, an overdue baseline), so
# they count as doctor WARN lines; it prints ERR only when it cannot run.
# Never compile as a side effect: an old or missing build asks for a rebuild.
_crypto_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
_crypto_bin="${_crypto_root}/output/crypto-doctor/crypto-doctor"
case "$(uname -s)" in MINGW*|MSYS*|CYGWIN*) _crypto_bin="${_crypto_bin}.exe" ;; esac
if [ -x "$_crypto_bin" ]; then
  _crypto_rc=0
  # --summary folds repeated INFO lines; `just crypto-doctor` prints them all.
  _crypto_out="$("$_crypto_bin" --source "${_crypto_root}/tools/crypto-doctor" --summary 2>&1)" || _crypto_rc=$?
  _crypto_ok=0; _crypto_warn=0; _crypto_err=0; _crypto_info=0; _crypto_bad=0
  while IFS= read -r line; do
    case "$line" in
      'OK   '*) _crypto_ok=$((_crypto_ok+1)) ;;
      'WARN '*) _crypto_warn=$((_crypto_warn+1)) ;;
      'ERR  '*) _crypto_err=$((_crypto_err+1)) ;;
      'INFO '*) _crypto_info=$((_crypto_info+1)) ;;
      *) _crypto_bad=1 ;;
    esac
  done <<<"$_crypto_out"
  # Check the exit status AND the findings before accepting one OK line.
  _crypto_valid=0
  if [ "$_crypto_bad" -eq 0 ]; then
    if [ "$_crypto_rc" -eq 0 ] && [ "$_crypto_ok" -gt 0 ] && [ "$_crypto_warn" -eq 0 ] && [ "$_crypto_err" -eq 0 ]; then _crypto_valid=1; fi
    if [ "$_crypto_rc" -eq 1 ] && [ "$_crypto_warn" -gt 0 ] && [ "$_crypto_err" -eq 0 ]; then _crypto_valid=1; fi
    if [ "$_crypto_rc" -eq 2 ] && [ "$_crypto_err" -gt 0 ]; then _crypto_valid=1; fi
  fi
  # A binary from before --summary and --source rejects them with exactly one
  # `ERR  crypto-arguments` line and exit 2: a stale build, not a finding.
  if [ "$_crypto_rc" -eq 2 ] && [ "$_crypto_err" -eq 1 ] && [ "$_crypto_ok" -eq 0 ] && [ "$_crypto_warn" -eq 0 ] && [ "$_crypto_info" -eq 0 ] \
    && [ "${_crypto_out#ERR  crypto-arguments }" != "$_crypto_out" ]; then
    log_warn 'crypto-build' 'crypto check binary does not support this checkout -- run: just crypto-doctor-build; then just doctor (crypto-doctor --help)'
  elif [ "$_crypto_valid" -eq 1 ]; then
    ok=$((ok+_crypto_ok)); warn=$((warn+_crypto_warn)); err=$((err+_crypto_err)); info=$((info+_crypto_info))
    printf '%s\n' "$_crypto_out"
  else
    log_warn 'crypto-check' "checker did not finish consistently (exit $_crypto_rc); keys and post-quantum readiness unverified"
  fi
else
  log_warn 'crypto-build' 'crypto check unavailable -- run: just crypto-doctor-build; then just doctor (crypto-doctor --help)'
fi
# --- end crypto keys ---

# Linux kernel CVE evidence: advisory because the repository does not ship the kernel.
# A checker ERR becomes one WARN, not a failed self-check (ADR-0065; docs/runbook/kernel-doctor.md).
_kernel_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
_kernel_bin="${_kernel_root}/output/kernel-doctor/kernel-doctor"
case "$(uname -s)" in MINGW*|MSYS*|CYGWIN*) _kernel_bin="${_kernel_bin}.exe" ;; esac
if [ -x "$_kernel_bin" ]; then
  _kernel_rc=0
  _kernel_out="$("$_kernel_bin" --source "${_kernel_root}/tools/kernel-doctor" 2>&1)" || _kernel_rc=$?
  _kernel_ok=0; _kernel_warn=0; _kernel_err=0; _kernel_info=0; _kernel_bad=0
  while IFS= read -r line; do
    case "$line" in
      'OK   '*) _kernel_ok=$((_kernel_ok+1)) ;;
      'WARN '*) _kernel_warn=$((_kernel_warn+1)) ;;
      'ERR  '*) _kernel_err=$((_kernel_err+1)) ;;
      'INFO '*) _kernel_info=$((_kernel_info+1)) ;;
      *) _kernel_bad=1 ;;
    esac
  done <<<"$_kernel_out"
  # An empty result, a crash, an odd line, a stray ERR or an inconsistent exit
  # code all mean the same thing: nothing was verified.
  _kernel_valid=0
  if [ "$_kernel_bad" -eq 0 ] && [ "$_kernel_err" -eq 0 ]; then
    if [ "$_kernel_rc" -eq 0 ] && [ "$_kernel_ok" -gt 0 ] && [ "$_kernel_warn" -eq 0 ]; then _kernel_valid=1; fi
    if [ "$_kernel_rc" -eq 1 ] && [ "$_kernel_warn" -gt 0 ]; then _kernel_valid=1; fi
  fi
  if [ "$_kernel_valid" -eq 1 ]; then
    ok=$((ok+_kernel_ok)); warn=$((warn+_kernel_warn)); info=$((info+_kernel_info))
    printf '%s\n' "$_kernel_out"
  else
    log_warn 'kernel-check' "checker did not finish consistently (exit $_kernel_rc); kernel CVE evidence unverified"
  fi
else
  log_warn 'kernel-build' 'kernel check unavailable -- run: just kernel-doctor-build; then just doctor (docs/runbook/kernel-doctor.md)'
fi

# AI tooling: count findings from the rtk and headroom checks.
if has uv; then
  ai_rc=0
  ai_out="$(uv run --frozen "$(dirname "${BASH_SOURCE[0]}")/ai_tools_check.py" 2>&1)" || ai_rc=$?
  ai_lines=0
  while IFS= read -r line; do
    case "$line" in
      'OK   '*) ok=$((ok+1)); ai_lines=$((ai_lines+1)); printf '%s\n' "$line" ;;
      'WARN '*) warn=$((warn+1)); ai_lines=$((ai_lines+1)); printf '%s\n' "$line" ;;
      'ERR  '*) err=$((err+1)); ai_lines=$((ai_lines+1)); printf '%s\n' "$line" ;;
      'INFO '*) info=$((info+1)); ai_lines=$((ai_lines+1)); printf '%s\n' "$line" ;;
    esac
  done <<<"$ai_out"
  # The check always exits 0 with lines: anything else means it did not run
  if [ "$ai_rc" -ne 0 ] || [ "$ai_lines" -eq 0 ]; then
    log_warn 'ai-tools' "check did not run (exit $ai_rc): $(printf '%s\n' "$ai_out" | tail -n 1)"
  fi
else
  log_warn 'ai-tools' 'uv missing: cannot check rtk / headroom'
fi

# Agent-hook: registration, release freshness, logs, and Codex shell startup.
# Kept out of status: checking freshness rebuilds the wired releases.
if has uv; then
  agent_hook_rc=0
  agent_hook_out="$(uv run --frozen "$(dirname "${BASH_SOURCE[0]}")/agent_hook_doctor.py" 2>&1)" || agent_hook_rc=$?
  agent_hook_lines=0
  while IFS= read -r line; do
    case "$line" in
      'OK   '*) ok=$((ok+1)); agent_hook_lines=$((agent_hook_lines+1)); printf '%s\n' "$line" ;;
      'WARN '*) warn=$((warn+1)); agent_hook_lines=$((agent_hook_lines+1)); printf '%s\n' "$line" ;;
      'ERR  '*) err=$((err+1)); agent_hook_lines=$((agent_hook_lines+1)); printf '%s\n' "$line" ;;
      'INFO '*) info=$((info+1)); agent_hook_lines=$((agent_hook_lines+1)); printf '%s\n' "$line" ;;
    esac
  done <<<"$agent_hook_out"
  if [ "$agent_hook_rc" -ne 0 ] || [ "$agent_hook_lines" -eq 0 ]; then
    log_warn 'agent-hook' "check did not run (exit $agent_hook_rc): $(printf '%s\n' "$agent_hook_out" | tail -n 1)"
  fi
else
  log_warn 'agent-hook' 'uv missing: cannot check agent-hook'
fi

# Canonical Ollama ownership and WSL transport. Read-only: no installer,
# service startup, stopped-distro boot, uninstall, or network changes here.
if has uv; then
  ollama_rc=0
  # stdout only: the checker speaks there. stderr carries `uv run`'s own
  # warnings (a VIRTUAL_ENV mismatch, for one), and no stderr line was ever
  # counted or shown here, so dropping it loses nothing.
  ollama_out="$(uv run --frozen "$(dirname "${BASH_SOURCE[0]}")/ollama_host.py" --check 2>/dev/null)" || ollama_rc=$?
  if [ "$ollama_rc" -eq 3 ]; then
    # Exit 3: the Windows/WSL Ollama policy does not apply to this host
    # (ollama_host.py's host_policy() decides). Only a silent exit 3 means
    # that; stdout with it contradicts itself, and none of it is counted.
    if [ -n "$ollama_out" ]; then
      log_warn 'ollama-inspection' 'checker printed output with its not-applicable exit 3; configuration unverified'
    fi
  else
    ollama_lines=0
    while IFS= read -r line; do
      case "$line" in
        'OK   '*) ok=$((ok+1)); ollama_lines=$((ollama_lines+1)); printf '%s\n' "$line" ;;
        'WARN '*) warn=$((warn+1)); ollama_lines=$((ollama_lines+1)); printf '%s\n' "$line" ;;
        'ERR  '*) err=$((err+1)); ollama_lines=$((ollama_lines+1)); printf '%s\n' "$line" ;;
        'INFO '*) info=$((info+1)); ollama_lines=$((ollama_lines+1)); printf '%s\n' "$line" ;;
      esac
    done <<<"$ollama_out"
    if [ "$ollama_lines" -eq 0 ] || [ "$ollama_rc" -gt 1 ]; then
      log_warn 'ollama-inspection' "checker unavailable (exit $ollama_rc); configuration unverified"
    fi
  fi
else
  log_warn 'ollama-inspection' 'uv missing: Ollama ownership unverified'
fi

echo "Doctor summary: ok=$ok warn=$warn err=$err info=$info"
if [ "$err" -gt 0 ]; then exit 1; fi
:
