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

# Removes from the file $1, called $2 in messages, the managed blocks named $3.
# A file that does not show where each of them ends stays as it is (ADR-0086 D2).
remove_managed_blocks() {
  local file="$1" label="$2" begin="# >>> dotfiles managed block: $3 >>>"
  local cut rc=0 link new=''
  [ -f "$file" ] || return 0
  # awk decides and prints the lines to delete as a sed script. A block ends at
  # the next end marker, before another block begins, and each marker is alone on
  # its line: other text there can be the user's. LC_ALL=C: macOS awk stops at
  # bytes that are no UTF-8.
  cut="$(LC_ALL=C awk -v b="$begin" -v e="# <<< end dotfiles managed block <<<" '
    { line = $0; sub(/^[ \t]+/, "", line); sub(/[ \t\r]+$/, "", line) }
    index(line, "# >>> dotfiles managed block:") {
      if (first) exit
      if (index(line, b)) { first = NR; if (line != b) exit }
    }
    first && index(line, e) {
      if (line != e) exit
      cut = cut first "," NR "d\n"; first = 0
    }
    END { if (first) exit 3; printf "%s", cut }
  ' "$file")" || rc=$?
  if [ "$rc" -eq 3 ]; then
    echo "==> WARNING: $label does not show where '$begin' ends; close or remove that block, each marker on its own line, then run just clean again (left as is)" >&2
    return 0
  fi
  if [ "$rc" -eq 0 ] && [ -z "$cut" ]; then
    return 0
  fi
  # A finished copy takes the place of the file, or of the file that a link
  # leads to, so a failure on the way leaves it whole.
  while [ -L "$file" ]; do
    link="$(readlink "$file")"
    case "$link" in
      /*) file="$link" ;;
      *) file="$(dirname "$file")/$link" ;;
    esac
  done
  if [ "$rc" -eq 0 ] && new="$(mktemp "$file.XXXXXX")" && cp -p "$file" "$new" &&
    sed "$cut" "$file" >"$new" && mv -f "$new" "$file"; then
    echo "==> $label managed block removed ($3)"
  else
    [ -z "$new" ] || rm -f "$new"
    echo "==> ERROR: $label still has its managed block ($3): it could not be read or written (left as is)" >&2
    failed=1
  fi
}

case "$(uname -s)" in
  MINGW*|MSYS*|CYGWIN*)
    echo "==> Remove dotfiles (windows subset)..."
    rm -vrf ~/.config/starship.toml
    rm -vrf ~/.config/git/ignore
    rm -vrf ~/.config/mise/config.toml
    # PowerShell 7 Microsoft.PowerShell_profile.ps1: the one pwsh loads, plus
    # the legacy $HOME/Documents path that deploy used before it resolved the
    # real $PROFILE (hosts with OneDrive-redirected Documents still carry the
    # managed blocks there). Sweeping the same file twice is a no-op.
    for ps_profile in "$(resolve_ps_profile)" "$(ps_profile_legacy)"; do
      # Remove PowerShell starship-init block (idempotent; ADR 0022).
      if [ -f "$ps_profile" ] && grep -qF "# >>> dotfiles managed block: starship init >>>" "$ps_profile"; then
        sed -i '/# >>> dotfiles managed block: starship init >>>/,/# <<< end dotfiles managed block <<</d' "$ps_profile"
        echo "==> PowerShell \$PROFILE starship-init block removed"
      fi
      # Remove PowerShell mise-activate block (idempotent; ADR 0024).
      if [ -f "$ps_profile" ] && grep -qF "# >>> dotfiles managed block: mise activate >>>" "$ps_profile"; then
        sed -i '/# >>> dotfiles managed block: mise activate >>>/,/# <<< end dotfiles managed block <<</d' "$ps_profile"
        echo "==> PowerShell \$PROFILE mise-activate block removed"
      fi
      # Remove PowerShell mise-node-corepack block (idempotent; ADR 0031).
      if [ -f "$ps_profile" ] && grep -qF "# >>> dotfiles managed block: mise node corepack >>>" "$ps_profile"; then
        sed -i '/# >>> dotfiles managed block: mise node corepack >>>/,/# <<< end dotfiles managed block <<</d' "$ps_profile"
        echo "==> PowerShell \$PROFILE mise-corepack block removed"
      fi
      # Remove PowerShell Jev launchers block (idempotent).
      if [ -f "$ps_profile" ] && grep -qF "# >>> dotfiles managed block: Jev launchers >>>" "$ps_profile"; then
        sed -i '/# >>> dotfiles managed block: Jev launchers >>>/,/# <<< end dotfiles managed block <<</d' "$ps_profile"
        echo "==> PowerShell \$PROFILE Jev-launchers block removed"
      fi
    done
    # Remove git-aliases include block from ~/.gitconfig (idempotent; ADR 0033).
    gitconfig="$HOME/.gitconfig"
    if [ -f "$gitconfig" ] && grep -qF "# >>> dotfiles managed block: git aliases include >>>" "$gitconfig"; then
      sed -i '/# >>> dotfiles managed block: git aliases include >>>/,/# <<< end dotfiles managed block <<</d' "$gitconfig"
      echo "==> ~/.gitconfig git-aliases block removed"
    fi
    exit 0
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
