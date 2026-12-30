#!/usr/bin/env bash
# Keep the just recipe linewise: from PowerShell, a shebang can resolve bash to WSL.
# Native Windows deploys only the cross-platform subset (ADR-0018).
set -eu
# shellcheck source=scripts/ps_profile_lib.sh
. "$(dirname "${BASH_SOURCE[0]}")/ps_profile_lib.sh"

ensure_zprofile_login_path() {
  # Noninteractive zsh login shells skip .zshrc. Preserve existing .zprofile entries.
  marker="# >>> dotfiles managed block: login PATH >>>"
  if grep -qF "$marker" "$HOME/.zprofile" 2>/dev/null; then
    return 0
  fi
  {
    printf '\n%s\n' "$marker"
    # shellcheck disable=SC2016 # written literally; expands at login
    printf '%s\n' 'case ":$PATH:" in *":$HOME/.local/bin:"*) ;; *) [ -d "$HOME/.local/bin" ] && PATH="$HOME/.local/bin:$PATH" ;; esac'
    printf '%s\n' "# <<< end dotfiles managed block <<<"
  } >>"$HOME/.zprofile"
}

# Share these steps with Windows, which exits before the Unix deploy tail.
# The first word says whether a step needs the EGM release.
AGENT_STEPS='release pi-extensions-install Installing Pi extensions
release codex-agy-plugins-install Installing the Codex and Antigravity plugins
release claude-plugins-install Installing Claude Code plugins
always headroom-mcp-register Registering headroom'"'"'s MCP server
always agent-mcp-install Registering the declared MCP servers'

run_agent_steps() {
  local release DOTFILES_EGM_TAG DOTFILES_EGM_COMMIT
  if release=$(just --justfile "$HOME/dotfiles/justfile" agent-bump --resolve-egm) && [[ -n "$release" ]]; then
    read -r DOTFILES_EGM_TAG DOTFILES_EGM_COMMIT <<< "$release"
    export DOTFILES_EGM_TAG DOTFILES_EGM_COMMIT
    echo "==> Using EGM $DOTFILES_EGM_TAG ($DOTFILES_EGM_COMMIT)"
  else
    release=''
    echo "==> WARN: cannot verify the latest EGM release; leaving agent plugins unchanged. Run just deploy again after resolving the error"
  fi
  while read -r needs recipe what; do
    if [[ "$needs" == release && -z "$release" ]]; then continue; fi
    echo "==> $what..."
    # Each recipe builds its binary first. mise puts the agents' tools on PATH.
    mise -C / exec -- just --justfile "$HOME/dotfiles/justfile" "$recipe" </dev/null ||
      echo "==> WARN: $recipe failed; run 'just $recipe' after resolving the error"
  done <<EOF
$AGENT_STEPS
EOF
}

build_doctor() {
  # The doctor is a built binary and never compiles while it diagnoses, so
  # every deploy leaves a current build behind. A failure here is a warning:
  # the deploy itself does not depend on it.
  echo "==> Building the doctor..."
  just --justfile "$HOME/dotfiles/justfile" doctor-build ||
    echo "==> WARN: doctor-build failed; run 'just doctor-build' after resolving the error"
}

ps_marker_end="# <<< end dotfiles managed block <<<"

# PowerShell 7 $PROFILE managed blocks, in the profile $1: the
# Microsoft.PowerShell_profile.ps1 pwsh actually loads — not always under
# $HOME/Documents (OneDrive redirects it; scripts/ps_profile_lib.sh).
deploy_ps_profile() {
  local ps_profile="$1" ps_mise_marker_begin ps_marker_begin ps_corepack_marker_begin ps_jev_marker_begin ps_jev_state
  # This is a private candidate. Install it only after every edit succeeds.
  # Activate mise before starship. Replace stale blocks for the CI guard (ADR-0086),
  # but never rewrite an unclosed block: it may contain user settings.
  ps_mise_marker_begin="# >>> dotfiles managed block: mise activate >>>"
  if ps_profile_mise_unclosed "$ps_profile"; then
    echo "==> WARNING: PowerShell \$PROFILE has '${ps_mise_marker_begin}' with no end marker after it; close or remove that block, then run just deploy again (left as is)"
  elif ! grep -qFx -e "$ps_mise_marker_begin" -e "$ps_mise_marker_begin"$'\r' "$ps_profile"; then
    { printf '\n'; ps_profile_mise_block; } >> "$ps_profile" || return
    echo "==> PowerShell \$PROFILE updated with mise-activate block"
  elif ps_profile_mise_stale "$ps_profile"; then
    ps_profile_mise_upgrade "$ps_profile"
    echo "==> PowerShell \$PROFILE mise-activate block rewritten in place (ADR 0086)"
  else
    echo "==> PowerShell \$PROFILE mise-activate block already current (skip)"
  fi
  # starship init block (ADR 0022), after mise activate. Profiles deployed
  # with the old order carry it first, where it silently skips unless mise's
  # shims are on the persisted PATH (runner hosts only); blocks already
  # present are never rewritten, so drop it here to re-append it below.
  if ps_profile_starship_before_mise "$ps_profile"; then
    ps_profile_drop_block "$ps_profile" 'starship init'
    echo "==> PowerShell \$PROFILE starship-init block moved after mise activate"
  fi
  ps_marker_begin="# >>> dotfiles managed block: starship init >>>"
  if grep -qFx -e "$ps_marker_begin" -e "$ps_marker_begin"$'\r' "$ps_profile"; then
    echo "==> PowerShell \$PROFILE starship-init block already present (skip)"
  else
    {
      printf '\n%s\n' "$ps_marker_begin"
      # shellcheck disable=SC2016  # literal backticks: written verbatim into $PROFILE
      printf '# Managed by `just deploy` (see ADR 0022). Edits inside this block are overwritten on next deploy.\n'
      printf 'if (Get-Command starship -ErrorAction SilentlyContinue) {\n'
      printf '    Invoke-Expression (&starship init powershell)\n'
      printf '}\n'
      printf '%s\n' "$ps_marker_end"
    } >> "$ps_profile" || return
    echo "==> PowerShell \$PROFILE updated with starship-init block"
  fi
  # PowerShell 7 $PROFILE — mise node corepack carve-out (Windows; ADR
  # 0031). mise's global `[settings.node] corepack = true` runs corepack
  # during `mise install node`, throwing `EPERM ...\Program Files\nodejs\
  # pnpx.CMD` on Windows; since `mise exec` installs missing tools first,
  # that blocks every mise-wrapped recipe. Node is bun-only on Windows
  # (ADR 0027), so export MISE_NODE_COREPACK=0. Its own managed block
  # (fresh marker) appends even on hosts that already carry the starship
  # (0022) / mise-activate (0024) blocks.
  ps_corepack_marker_begin="# >>> dotfiles managed block: mise node corepack >>>"
  if grep -qFx -e "$ps_corepack_marker_begin" -e "$ps_corepack_marker_begin"$'\r' "$ps_profile"; then
    echo "==> PowerShell \$PROFILE mise-corepack block already present (skip)"
  else
    {
      printf '\n%s\n' "$ps_corepack_marker_begin"
      # shellcheck disable=SC2016  # literal backticks + PowerShell $env: syntax, both written verbatim
      printf '# Managed by `just deploy`. Edits inside this block are overwritten on next deploy.\n'
      # shellcheck disable=SC2016  # $env: is PowerShell syntax for the target $PROFILE, not a shell expansion
      printf '$env:MISE_NODE_COREPACK = "0"\n'
      printf '%s\n' "$ps_marker_end"
    } >> "$ps_profile" || return
    echo "==> PowerShell \$PROFILE updated with mise-corepack block"
  fi
  # Opt-in Jev commands (j-cc, j-pi) for the next PowerShell session. Keep the
  # key out of this profile; the operator supplies TYPESAFE_API_KEY as an env
  # var (or ~/.config/jev/env). A block that differs is rewritten, so a rename
  # reaches profiles that already carry it.
  ps_jev_marker_begin="# >>> dotfiles managed block: Jev launchers >>>"
  ps_jev_state="$(ps_profile_jev_state "$ps_profile")"
  if [ "$ps_jev_state" = unclosed ]; then
    echo "==> WARNING: PowerShell \$PROFILE has '${ps_jev_marker_begin}' with no end marker after it; close or remove that block, then run just deploy again (left as is)"
  elif [ "$ps_jev_state" = current ]; then
    echo "==> PowerShell \$PROFILE Jev launchers already current (skip)"
  else
    if [ "$ps_jev_state" = stale ]; then
      ps_profile_drop_block "$ps_profile" 'Jev launchers'
    fi
    { printf '\n'; ps_profile_jev_block; } >> "$ps_profile" || return
    echo "==> PowerShell \$PROFILE updated with Jev launchers"
  fi
}

# Build away from Documents so an unchanged profile needs no write there.
# The last rename stays on the same volume and never replaces a user's link.
install_ps_profile() (
  set -e
  target="$1"
  adjacent=''
  original=''
  candidate="$(mktemp)"
  trap 'rm -f "$candidate"; if [ -n "$original" ]; then rm -f "$original"; fi; if [ -n "$adjacent" ]; then rm -f "$adjacent"; fi' EXIT
  if [ -f "$target" ]; then
    original="$(mktemp)"
    cp -p "$target" "$original"
    cp -p "$original" "$candidate"
  elif [ -e "$target" ] || [ -L "$target" ]; then
    echo "==> WARNING: cannot read $target (left as is)"
    return 0
  fi
  if ! check="$(managed_block_lines "$candidate")"; then
    echo "==> WARNING: $target${check#"$candidate"} (left as is)"
    return 0
  fi
  deploy_ps_profile "$candidate"
  if [ -f "$target" ] && cmp -s "$candidate" "$target"; then return 0; fi
  if [ -L "$target" ]; then
    echo "==> WARNING: $target is a link. Update the linked profile by hand (left as is)"
    return 0
  fi
  mkdir -p "$(dirname "$target")"
  adjacent="$(mktemp "$target.XXXXXX")"
  cp -p "$candidate" "$adjacent"
  if [ -L "$target" ] || { [ -z "$original" ] && [ -e "$target" ]; } ||
    { [ -n "$original" ] && ! cmp -s "$original" "$target"; }; then
    echo "==> WARNING: $target changed during deploy (left as is)"
    return 0
  fi
  mv -f "$adjacent" "$target"
)

case "$(uname -s)" in
  MINGW*|MSYS*|CYGWIN*)
    echo "==> Deploy dotfiles (windows subset)..."
    mkdir -p ~/.config
    cp -f ~/dotfiles/starship.toml ~/.config/starship.toml
    mkdir -p ~/.config/git
    cp -f ~/dotfiles/dump/gitignore-global ~/.config/git/ignore
    mkdir -p ~/.config/mise
    cp -f ~/dotfiles/config/mise/config.toml ~/.config/mise/config.toml
    ps_profile="$(resolve_ps_profile)"
    # The profile lives under Documents, where Defender's controlled folder
    # access can refuse a write. Warn and go on: just doctor (win-deploy) still
    # reports what is missing. set -e does not stop a function called in `if`
    # or after `||`, so the subshell turns it back on and its status is read.
    set +e
    install_ps_profile "$ps_profile"
    ps_profile_status=$?
    set -e
    if [ "$ps_profile_status" -ne 0 ]; then
      echo "==> WARNING: cannot write the PowerShell \$PROFILE ($ps_profile); Windows Defender's controlled folder access may have refused it (event 1123). The other steps go on."
      echo "==>   Check the protection history and use just doctor (win-deploy) to see which blocks need attention."
    fi
    # Install the global mise toolset (ADR 0033). deploy copies the config
    # above; native Windows mise reads ~/.config/mise/config.toml (verified
    # via `mise config ls`). `-C /` scopes to the global config only.
    # MISE_NODE_COREPACK=0 avoids the Program-Files-node corepack EPERM
    # (ADR 0031). Best-effort, but say so loudly on failure (a fresh host may
    # need network or `mise trust`).
    if command -v mise >/dev/null 2>&1; then
      echo "==> Installing global mise tools (best-effort)..."
      MISE_NODE_COREPACK=0 mise -C / install || echo "==> WARN: global mise tool install incomplete; re-run 'MISE_NODE_COREPACK=0 mise -C / install' (needs network; may need 'mise trust')"
    else
      echo "==> mise not on PATH; skipping global tool install (install mise via scoop, then re-run 'just deploy')"
    fi
    if command -v mise >/dev/null 2>&1; then
      (export MISE_NODE_COREPACK=0 && run_agent_steps)
    fi
    # git aliases [include] managed block (ADR 0033). Wires ONLY
    # aliases.gitconfig (pure [alias] entries) — deliberately NOT
    # shared.gitconfig: re-including shared after a manual PC-local override
    # (e.g. gpgsign=false on a keyless host) would clobber it. Identity /
    # signing / shared stay manual per ADR 0021. Reuses $ps_marker_end;
    # git treats '#' lines as comments so the markers are inert.
    gitconfig="$HOME/.gitconfig"
    git_marker_begin="# >>> dotfiles managed block: git aliases include >>>"
    touch "$gitconfig"
    if grep -qF "$git_marker_begin" "$gitconfig"; then
      echo "==> ~/.gitconfig git-aliases block already present (skip)"
    else
      {
        printf '\n%s\n' "$git_marker_begin"
        # shellcheck disable=SC2016  # literal backticks: written verbatim into ~/.gitconfig
        printf '# Managed by `just deploy` (ADR 0033). Only aliases — identity/signing/shared stay manual (ADR 0021).\n'
        printf '[include]\n'
        printf '\tpath = ~/dotfiles/config/git/aliases.gitconfig\n'
        printf '%s\n' "$ps_marker_end"
      } >> "$gitconfig"
      echo "==> ~/.gitconfig updated with git-aliases include block"
    fi
    build_doctor
    echo "==> Deploy complete (windows subset per ADR 0018/0022/0024/0031/0033; no pnpm per ADR 0070; Unix-only artifacts skipped)"
    exit 0
    ;;
esac
echo "==> Start to deploy dotfiles to home directory."
ln -sf ~/dotfiles/.zshrc ~/.zshrc
ensure_zprofile_login_path
mkdir -p ~/.config/sheldon
ln -sf ~/dotfiles/sheldon-plugins.toml ~/.config/sheldon/plugins.toml
ln -sf ~/dotfiles/starship.toml ~/.config/starship.toml
ln -sf ~/dotfiles/tools/tmux/tmux.conf ~/.tmux.conf
mkdir -p ~/.config/ghostty
ln -sf ~/dotfiles/tools/ghostty-config ~/.config/ghostty/config
mkdir -p ~/.config/git
cp ~/dotfiles/dump/gitignore-global ~/.config/git/ignore
mkdir -p ~/.config/mise
ln -sf ~/dotfiles/config/mise/config.toml ~/.config/mise/config.toml
if command -v mise >/dev/null 2>&1; then
    echo "==> Provisioning global mise tools (best-effort)..."
    # cwd=/ so only the global ~/.config/mise/config.toml resolves; a
    # HOME-level ~/mise.toml / ~/.tool-versions must NOT widen the set.
    # Best-effort: never abort the symlink deploy on a transient network
    # or registry failure (resolving "latest" needs an online lookup).
    mise -C / install || echo "==> WARN: global mise tool install incomplete; re-run 'mise -C / install' (needs network for 'latest')"
else
    echo "==> mise not on PATH; skipping global tool install (install mise, then run 'mise -C / install')"
fi
echo "==> Installing plugins..."
if command -v sheldon >/dev/null 2>&1; then
    sheldon lock
elif command -v mise >/dev/null 2>&1 && mise x -- sh -c 'command -v sheldon' >/dev/null 2>&1; then
    mise x -- sheldon lock
else
    echo "==> sheldon not found; skipping lock (provided by brew / devcontainer feature / mise)"
fi
if [ ! -d ~/.local/share/fzf-tab ]; then
    echo "==> Installing fzf-tab..."
    git clone --depth 1 https://github.com/Aloxaf/fzf-tab ~/.local/share/fzf-tab
fi
if command -v mise >/dev/null 2>&1; then
    run_agent_steps
else
    echo "==> mise not on PATH; run 'just pi-extensions-install', 'just codex-agy-plugins-install', 'just claude-plugins-install', 'just headroom-mcp-register' and 'just agent-mcp-install' after provisioning"
fi
build_doctor
echo "==> Deploy complete!"
