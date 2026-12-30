#!/usr/bin/env bash
# Body of `just clean` (see justfile). Kept OUT of the justfile as a plain
# script so the recipe stays linewise: shebang recipes bypass
# the Windows `set shell` and resolve `env bash` to WSL's System32 bash from
# PowerShell (tests/unit/test_deploy_clean_linewise.py guards this).
# Windows native removes only what `just deploy` placed (ADR 0018 subset).
set -eu
# shellcheck source=scripts/ps_profile_lib.sh
. "$(dirname "${BASH_SOURCE[0]}")/ps_profile_lib.sh"

failed=0

# The file called $1 in messages keeps its blocks; clean.sh goes on, and fails.
report_uncleaned() {
  echo "==> ERROR: $1 cannot be read or rewritten, so its managed blocks stay (left as is)" >&2
  failed=1
}

# Git Bash reports a missing path when Defender blocks mktemp beside an
# existing profile. Never infer that from a missing path alone.
profile_write_blocked() {
  local reason="$1" tool="$2" file="$3" since="$4" protection
  case "$reason" in
    *': Permission denied') ;;
    *': No such file or directory') [ "$tool" = mktemp ] || return 1 ;;
    *) return 1 ;;
  esac
  [ -n "$since" ] || return 1
  if command -v cygpath >/dev/null 2>&1; then file="$(cygpath -aw "$file")" || return 1; fi
  # shellcheck disable=SC2016  # The event fields are PowerShell expressions.
  protection="$(PROFILE_FILE="$file" PROFILE_TOOL="$tool.exe" PROFILE_SINCE="$since" \
    powershell.exe -NoProfile -NonInteractive -Command '
      $filter = @{
        LogName = "Microsoft-Windows-Windows Defender/Operational"
        Id = 1123
        StartTime = [DateTimeOffset]::FromUnixTimeSeconds([long]$env:PROFILE_SINCE).LocalDateTime
      }
      $folder = [IO.Path]::GetDirectoryName($env:PROFILE_FILE)
      # Defender can publish 1123 a few seconds after the write fails.
      $elapsed = [Diagnostics.Stopwatch]::StartNew()
      do {
        foreach ($event in Get-WinEvent -FilterHashtable $filter -ErrorAction SilentlyContinue) {
          $data = ([xml]$event.ToXml()).Event.EventData.Data
          $path = ($data | Where-Object Name -eq "Path")."#text"
          $program = ($data | Where-Object Name -eq "Process Name")."#text"
          $blocked = [Environment]::ExpandEnvironmentVariables($path).TrimEnd([char]92)
          if ([IO.Path]::GetFileName($program) -eq $env:PROFILE_TOOL -and
              ($blocked -eq $folder -or $blocked -eq $env:PROFILE_FILE)) { 1; exit 0 }
        }
        Start-Sleep -Milliseconds 250
      } while ($elapsed.Elapsed.TotalSeconds -lt 8)
      exit 1' 2>/dev/null)" || return 1
  [ "${protection%$'\r'}" = 1 ]
}

# The block names follow the file, its label and the optional --profile flag.
# A file that does not show where each of them ends stays as it is (ADR-0086 D2).
# One call for each file: the blocks share their end marker, so once one block is
# gone, another one can seem to end where it does not.
remove_managed_blocks() {
  local file="$1" label="$2" cut rc=0 link new binary='' reason='' tool='mktemp' profile=0 since=''
  shift 2
  if [ "$1" = --profile ]; then profile=1; shift; fi
  [ -f "$file" ] || return 0
  # Follow a link first: the file that awk judges must be the one that is
  # rewritten, and the link itself stays. $(...) drops the newlines at the end of
  # a name, which would lead to another file: the x keeps them, and the folder of
  # the link, with its slash, comes from an expansion instead of dirname. With -n,
  # since macOS adds its own newline only to a name that does not end in one.
  while [ -L "$file" ]; do
    link="$(readlink -n "$file" && echo x)" || { report_uncleaned "$label"; return 0; }
    link="${link%x}"
    case "$link" in
      /*) file="$link" ;;
      *) file="${file%"${file##*/}"}$link" ;;
    esac
  done
  # awk decides and prints the lines to delete as a sed script, or, with exit
  # code 3, the begin marker whose block has no clear end. A block ends at the
  # next end marker, before another block begins, and each marker is alone on its
  # line: other text there can be the user's. LC_ALL=C: macOS awk stops at bytes
  # that are no UTF-8.
  cut="$(IFS='|'; LC_ALL=C awk -v profile="$profile" -v names="$*" '
    BEGIN {
      n = split(names, name, "|")
      any = "# >>> dotfiles managed block:"
      e = "# <<< end dotfiles managed block <<<"
    }
    { line = $0; sub(/^[ \t]+/, "", line); sub(/[ \t\r]+$/, "", line) }
    profile && !first && index(line, "#") == 1 && index(line, any) > 1 { next }
    index(line, any) {
      if (first) exit
      for (i = 1; i <= n; i++) {
        b = any " " name[i] " >>>"
        if (index(line, b)) { first = NR; if (line != b) exit; break }
      }
    }
    first && index(line, e) {
      if (line != e) exit
      cut = cut first "," NR "d\n"; first = 0
    }
    END { if (first) { print b; exit 3 } printf "%s", cut }
  ' "$file")" || rc=$?
  if [ "$rc" -eq 3 ]; then
    echo "==> WARNING: $label does not show where '$cut' ends; close or remove that block, each marker on its own line, then run just clean again (left as is)" >&2
    return 0
  fi
  if [ "$rc" -ne 0 ]; then
    report_uncleaned "$label"
    return 0
  fi
  if [ -z "$cut" ]; then
    return 0
  fi
  # Git Bash's sed drops the CR of a CRLF line unless --binary forbids it; the
  # sed of macOS has no such option.
  if sed --binary '' /dev/null >/dev/null 2>&1; then
    binary=--binary
  fi
  # A finished copy takes the place of the file, so a failure on the way leaves
  # it whole.
  if [ "$profile" = 1 ]; then since="$(date +%s)" || since=''; fi
  if ! new="$(LC_ALL='' LC_MESSAGES=C mktemp "$file.XXXXXX" 2>&1)"; then
    reason="$new"
  else
    tool='mv'
    if cp -p "$file" "$new" && sed ${binary:+"$binary"} "$cut" "$file" >"$new" &&
      reason="$(LC_ALL='' LC_MESSAGES=C mv -f "$new" "$file" 2>&1)"; then
      echo "==> $label: managed blocks removed"
      return 0
    fi
    rm -f "$new"
  fi
  [ -z "$reason" ] || printf '%s\n' "$reason" >&2
  if [ "$profile" = 1 ] && [ -f "$file" ] && profile_write_blocked "$reason" "$tool" "$file" "$since"; then
    echo "==> WARNING: $label cannot be updated. Windows Defender's controlled folder access may have blocked it (event 1123). Its managed blocks stay." >&2
    return 0
  fi
  report_uncleaned "$label"
}

case "$(uname -s)" in
  MINGW*|MSYS*|CYGWIN*)
    echo "==> Remove dotfiles (windows subset)..."
    rm -vrf ~/.config/starship.toml
    rm -vrf ~/.config/git/ignore
    # PowerShell 7 Microsoft.PowerShell_profile.ps1: the one pwsh loads, plus
    # the legacy $HOME/Documents path that deploy used before it resolved the
    # real $PROFILE (hosts with OneDrive-redirected Documents still carry the
    # managed blocks there). Sweeping the same file twice is a no-op.
    active_profile="$(resolve_ps_profile)"
    for ps_profile in "$active_profile" "$(ps_profile_legacy)"; do
      # The blocks of ADR 0022, 0024 and 0031, and the Jev launchers.
      remove_managed_blocks "$ps_profile" "PowerShell \$PROFILE ($ps_profile)" --profile 'starship init' 'mise activate' 'mise node corepack' 'Jev launchers'
    done
    # A remaining Starship shim needs its version from the global mise config.
    if [ -f "$HOME/.config/mise/config.toml" ] && [ -f "$active_profile" ] &&
      { grep -Eq '^[[:space:]]*# >>> dotfiles managed block: starship init >>>[[:space:]]*$' "$active_profile" || [ "$?" -gt 1 ]; }; then
      echo "==> Keeping the mise config because the PowerShell profile still starts Starship." >&2
    else
      rm -vrf ~/.config/mise/config.toml
    fi
    # The git aliases include (ADR 0033).
    # shellcheck disable=SC2088 # the name in messages, not a path
    remove_managed_blocks "$HOME/.gitconfig" "~/.gitconfig" 'git aliases include'
    exit "$failed"
    ;;
esac
echo "==> Remove dotfiles in your home directory..."
rm -vrf ~/.zshrc
# deploy appended a block to ~/.zprofile; the user's own lines stay.
# shellcheck disable=SC2088 # the name in messages, not a path
remove_managed_blocks "$HOME/.zprofile" "~/.zprofile" 'login PATH'
rm -vrf ~/.config/sheldon/plugins.toml
rm -vrf ~/.config/starship.toml
rm -vrf ~/.tmux.conf
rm -vrf ~/.config/ghostty/config
rm -vrf ~/.config/mise/config.toml
exit "$failed"
