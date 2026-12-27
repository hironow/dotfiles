# Helper functions
_cmd_exists() {
    command -v "$1" > /dev/null 2>&1
}

_file_exists() {
    [ -f $1 ]
}

_file_not_empty() {
    [ -s $1 ]
}

path_has() {
    case ":$PATH:" in
        *":$1:"*) return 0 ;;
        *) return 1 ;;
    esac
}

path_prepend() {
    if [ -n "$1" ] && ! path_has "$1"; then
        PATH="$1:$PATH"
    fi
}

# Homebrew (kept early so brew-provided tools land on PATH up front).
# NOTE: sheldon/starship init moved to EOF (after `mise activate`) because
# they are mise-provisioned now; guarding them here — before mise is on
# PATH — silently skipped prompt + plugins on WSL where there is no brew.
if [ -x "/opt/homebrew/bin/brew" ]; then
    eval "$(/opt/homebrew/bin/brew shellenv)"
elif [ -x "$HOME/.linuxbrew/bin/brew" ]; then
    eval "$("$HOME/.linuxbrew/bin/brew" shellenv)"
elif [ -x "/home/linuxbrew/.linuxbrew/bin/brew" ]; then
    eval "$(/home/linuxbrew/.linuxbrew/bin/brew shellenv)"
fi

# zsh-autosuggestions performance settings
ZSH_AUTOSUGGEST_MANUAL_REBIND=1
ZSH_AUTOSUGGEST_BUFFER_MAX_SIZE=20
ZSH_AUTOSUGGEST_STRATEGY=(history completion)

# Precedence tweaks
# pnpm is provided per-repo by corepack; we do NOT install pnpm globals.
# Keep PNPM_HOME so the content-addressed store stays at ~/Library/pnpm/store
# (shared by per-project `pnpm install`), but deliberately do NOT put the
# global bin dir on PATH — that makes `pnpm add -g` abort, steering global
# CLIs to mise's npm: backend instead.
# See docs/adr/0017-retire-pnpm-global-for-corepack.md.
export PNPM_HOME="$HOME/Library/pnpm"

# Always use the declared Compose provider. Engine selection belongs to the
# operator's Podman connection; shell startup never probes or rewrites sockets.
export PODMAN_COMPOSE_PROVIDER=podman-compose

# Editor
export EDITOR=vim

# Google Cloud SDK
# Source path setup only if PATH does not already contain the SDK bin to avoid duplicates
if _file_exists "$HOME/google-cloud-sdk/path.zsh.inc"; then
    if ! path_has "$HOME/google-cloud-sdk/bin"; then
        source "$HOME/google-cloud-sdk/path.zsh.inc"
    fi
fi
if _file_exists "$HOME/google-cloud-sdk/completion.zsh.inc"; then source "$HOME/google-cloud-sdk/completion.zsh.inc"; fi

# android studio (adb)
path_prepend "$HOME/Library/Android/sdk/platform-tools"

# wasmer
export WASMER_DIR="$HOME/.wasmer"
# This loads wasmer
if _file_not_empty "$WASMER_DIR/wasmer.sh"; then source "$WASMER_DIR/wasmer.sh"; fi

# k8s (cached completion for speed)
if _cmd_exists kubectl; then
    _kubectl_comp_cache="${XDG_CACHE_HOME:-$HOME/.cache}/zsh/kubectl_completion.zsh"
    if [[ ! -f "$_kubectl_comp_cache" || ! -s "$_kubectl_comp_cache" ]]; then
        mkdir -p "${_kubectl_comp_cache:h}"
        kubectl completion zsh > "$_kubectl_comp_cache"
    fi
    source "$_kubectl_comp_cache"
    unset _kubectl_comp_cache
fi
# krew
path_prepend "${KREW_ROOT:-$HOME/.krew}/bin"

# java
path_prepend "/opt/homebrew/opt/openjdk/bin"



# go
path_prepend "$HOME/go/bin"

# curl
path_prepend "/opt/homebrew/opt/curl/bin"

# cargo
if _file_exists "$HOME/.cargo/env"; then
    source "$HOME/.cargo/env"
fi

# bun
path_prepend "$HOME/.bun/bin"

# kimi-code
# The installer appends a bare `export PATH=...` to ~/.zshrc, which bypasses
# path_prepend()'s dedup guard and re-inflates PATH on every re-source. Declare
# it here instead and discard whatever the installer leaves behind.
path_prepend "$HOME/.kimi-code/bin"

# local
path_prepend "/usr/local/bin"
path_prepend "$HOME/.local/bin"

# Rex terminals supply their own CLI. Other shells can use the app bundle.
if ! _cmd_exists rex; then
    rex_bin="/Applications/Rex.app/Contents/Helpers/Rex Server.rex/Contents/MacOS"
    if [ -x "$rex_bin/rex" ]; then
        path_prepend "$rex_bin"
    fi
    unset rex_bin
fi

# mise activate is intentionally NOT here — it lives at EOF so its
# chpwd/precmd hook runs after every later PATH edit (vite-plus,
# antigravity, dbt, ...) and mise-managed tool dirs end up first in
# PATH. See ADR 0023.


# alias
# use tldr as help util
if _cmd_exists tldr; then
    alias help="tldr"
fi
# use tailscale
alias tailscale="/Applications/Tailscale.app/Contents/MacOS/Tailscale"

# shortcut
alias relogin='source ~/.zshrc'
if _cmd_exists kubectl; then
    alias k="kubectl"
fi
if _cmd_exists mise; then
    alias mx="mise exec --"
    alias mr="mise run"
fi
if _cmd_exists just; then
    alias j="just"
fi
# tofu / terramate aliases are defined at EOF (after `mise activate`),
# because tofu is mise-provisioned (opentofu) and only lands on PATH once
# activate runs. Guarding here — before activate — silently skipped `t` on
# WSL where there is no Homebrew. See the post-activate alias block at EOF.


# Claude Code
# Each cc* alias is the runner-specific launcher per dotfiles ADR 0012
# Path D: prepend RUNOPS_ACTOR_TYPE=ai-agent so any 5-tool CLI invoked
# from inside Claude Code sees the correct caller classification
# (gateway ADR 0035 architectural pin). The env is set in alias scope
# only (= context-specific override), so a parent shell value is never
# inherited and the runbook-only "local human-operator direct" path
# stays uncontaminated.
# The launcher is the PATH-resolved bare `claude`: claude-code is
# mise-provisioned now (mise.toml `npm:@anthropic-ai/claude-code`) and
# `mise activate` (EOF) prepends its tool dir first in PATH, so bare
# `claude` resolves to the mise build. The old ~/.local/bin/claude
# hardcode (official native installer) is a dead path post-migration.
# Aliases lazy-resolve at call time, so defining them here (before
# activate) is fine — only the env prefix matters at definition time.
alias cc='RUNOPS_ACTOR_TYPE=ai-agent claude'
alias cc-p='RUNOPS_ACTOR_TYPE=ai-agent CLAUDE_CONFIG_DIR=~/.claude claude'
alias cc-a='RUNOPS_ACTOR_TYPE=ai-agent CLAUDE_CONFIG_DIR=~/.claude-work-a claude'
alias cc-b='RUNOPS_ACTOR_TYPE=ai-agent CLAUDE_CONFIG_DIR=~/.claude-work-b claude'
alias cc-c='RUNOPS_ACTOR_TYPE=ai-agent CLAUDE_CONFIG_DIR=~/.claude-work-c claude'
alias cc-d='RUNOPS_ACTOR_TYPE=ai-agent CLAUDE_CONFIG_DIR=~/.claude-work-d claude'

# Opt-in Jev routing (j-cc = Claude Code, j-pi = Pi). Pass the task before starting;
# ordinary claude/pi stay unchanged. Without the binary (not built yet, or a
# checkout that predates it) the host still starts, without routing and without
# the Jev key in its environment: `just jev-build` restores the routing.
_jev_launch() {
  local host="$1"; shift
  local jev="$HOME/dotfiles/output/jev/jev"
  if [ -x "$jev" ]; then
    "$jev" launch "$host" "$@"
  else
    echo "Jev: $jev is missing (run just jev-build); starting $host unrouted" >&2
    env -u TYPESAFE_API_KEY -u TYPESAFE_AI_API_KEY "$host" "$@"
  fi
}
j-cc() { _jev_launch claude "$@"; }
j-pi() { _jev_launch pi "$@"; }

# eza-backed `ls`/`ll` aliases are defined at EOF (after `mise activate`),
# because eza is provisioned by mise and only lands on PATH once activate
# runs. Guarding the alias here — before activate — would always see eza
# absent and silently skip it. See the eza block at the bottom of this file.

# Git worktree navigation
wgo() {
    eval $(git wgo "$@")
}

# history settings
# Not exported, and +x also ends the export of a parent: ksh keeps its own history
# in the HISTFILE that it is given, and deletes a file there in another format.
typeset -g +x HISTFILE=~/.zsh_history
export HISTSIZE=10000
export SAVEHIST=10000
export HISTFILESIZE=10000
setopt APPEND_HISTORY
setopt SHARE_HISTORY
setopt HIST_IGNORE_DUPS
setopt HIST_IGNORE_ALL_DUPS
setopt HIST_IGNORE_SPACE
setopt HIST_SAVE_NO_DUPS
setopt HIST_REDUCE_BLANKS
setopt INC_APPEND_HISTORY
setopt HIST_EXPIRE_DUPS_FIRST


# Completion system (optimized - only regenerate cache once per day)
autoload -Uz compinit
_comp_files=(${ZDOTDIR:-$HOME}/.zcompdump(Nm-20))
if (( $#_comp_files )); then
    compinit -C
else
    compinit
fi
unset _comp_files
# Compile zcompdump in background for faster loading
{
    if [[ -s "${ZDOTDIR:-$HOME}/.zcompdump" && (! -s "${ZDOTDIR:-$HOME}/.zcompdump.zwc" || "${ZDOTDIR:-$HOME}/.zcompdump" -nt "${ZDOTDIR:-$HOME}/.zcompdump.zwc") ]]; then
        zcompile "${ZDOTDIR:-$HOME}/.zcompdump"
    fi
} &!

# fzf-tab (must be loaded after compinit)
[[ -f ~/.local/share/fzf-tab/fzf-tab.plugin.zsh ]] && source ~/.local/share/fzf-tab/fzf-tab.plugin.zsh
# fzf-tab config: preview with ls
zstyle ':fzf-tab:complete:cd:*' fzf-preview 'ls -1 --color=always $realpath'
zstyle ':fzf-tab:*' switch-group '<' '>'

# fzf keybindings/completion (Ctrl-R) are initialized at EOF (after
# `mise activate` + compinit) because fzf is mise-provisioned now; the old
# pre-activate position silently skipped it on WSL (no Homebrew). See EOF.

# Added by Antigravity (dedup so a re-source / installer re-run cannot double it)
path_prepend "$HOME/.antigravity/antigravity/bin"


# Vite+ bin (https://viteplus.dev)
if _file_exists "$HOME/.vite-plus/env"; then
    . "$HOME/.vite-plus/env"
fi

# Use uv for python packages where possible
alias pip='uv pip'

# Added by dbt Fusion extension (ensure dbt binary dir on PATH)
if [[ ":$PATH:" != *":$HOME/.local/bin:"* ]]; then
    export PATH="$HOME/.local/bin:$PATH"
fi
# Added by dbt Fusion extension
alias dbtf="$HOME/.local/bin/dbt"

# CF CLI completions
[[ -f "$HOME/.config/cf/completions/_cf.zsh" ]] && source "$HOME/.config/cf/completions/_cf.zsh"

# bun completions (the bun installer appends a copy at EOF with the home dir
# spelled out literally; keep this portable $HOME form here instead — PATH is
# already prepended in the bun section above)
[[ -s "$HOME/.bun/_bun" ]] && source "$HOME/.bun/_bun"

# ant (Anthropic CLI) completion — cached, regenerated only when missing
if _cmd_exists ant; then
    _ant_comp_cache="${XDG_CACHE_HOME:-$HOME/.cache}/zsh/ant_completion.zsh"
    if [[ ! -f "$_ant_comp_cache" || ! -s "$_ant_comp_cache" ]]; then
        mkdir -p "${_ant_comp_cache:h}"
        ant @completion zsh > "$_ant_comp_cache"
    fi
    source "$_ant_comp_cache"
    unset _ant_comp_cache
fi

# Antigravity CLI (installs into ~/.local/bin, already on PATH via line ~119;
# use the dedup helper so a re-run of the installer cannot double-register it)
path_prepend "$HOME/.local/bin"

# mise (run LAST so its chpwd/precmd hook prepends mise tool dirs after
# every late PATH edit above — vite-plus, antigravity, dbt Fusion,
# etc. — and mise-managed versions end up first in PATH per
# `mise doctor`. Shims are intentionally NOT on PATH (interactive shells
# use activate only; cron/IDE/non-shell consumers should use
# `mise exec --` or shims in ~/.zshenv). See ADR 0023.
if _cmd_exists mise; then
    # WSL started from Windows begins under /mnt/c/Users/<user>, and mise's
    # ancestor walk would read the Windows home's mise config (deployed there
    # by this repo) as a local one: it warns that credential_command is
    # ignored and resolves tools from the Windows copy. Ignore only the
    # Windows homes, so a project under /mnt/c keeps its mise.toml. The
    # variable matches by prefix and takes no glob; overwrite it so a nested
    # shell does not grow it. [settings] ignored_config_paths does not help:
    # the config is found before file settings load (mise 2026.11.4).
    _win_mise=("${_WIN_HOME_ROOT:-/mnt/c/Users}"/*/.config/mise(N/))
    (( ${#_win_mise} )) && export MISE_IGNORED_CONFIG_PATHS="${(j.:.)_win_mise}"
    unset _win_mise
    eval "$(mise activate zsh)"
fi

# Sheldon (plugin manager) + Starship (prompt) — initialized here, AFTER
# `mise activate`, because both are mise-provisioned (declared in
# config/mise/config.toml) and only land on PATH once activate runs. The
# old position (before activate) relied on Homebrew supplying them early,
# which silently skipped both on WSL where there is no brew. Guarded so a
# host missing either tool still gets a working (plain) shell.
if _cmd_exists sheldon; then
    eval "$(sheldon source)"
fi
if _cmd_exists starship; then
    eval "$(starship init zsh)"
fi

# tofu / terramate aliases — tofu is mise-provisioned (opentofu) so it is
# only on PATH after activate; defining `t` here keeps it from being
# silently skipped on WSL. Still guarded so a host without the tool is fine.
if _cmd_exists tofu; then
    alias t="tofu"
fi
if _cmd_exists terramate; then
    alias tm="terramate"
    alias tmr="terramate run --"
fi

# >>> grok installer >>>
path_prepend "$HOME/.grok/bin"
fpath=(~/.grok/completions/zsh $fpath)
autoload -Uz compinit && compinit -C
# <<< grok installer <<<

# fzf keybindings and completion (Ctrl-R) — cached. Defined here, after
# `mise activate` + the compinit above, because fzf is mise-provisioned now;
# the old pre-activate position silently skipped it on WSL (no Homebrew).
if _cmd_exists fzf; then
    _fzf_cache="${XDG_CACHE_HOME:-$HOME/.cache}/zsh/fzf_init.zsh"
    if [[ ! -f "$_fzf_cache" ]]; then
        mkdir -p "${_fzf_cache:h}"
        fzf --zsh > "$_fzf_cache"
    fi
    source "$_fzf_cache"
    unset _fzf_cache
fi

# eza for ls replacement (defined here, after `mise activate`, so eza is
# already on PATH). Guarded so a host without eza falls back to the system
# `ls` instead of erroring with "command not found: eza" on every call.
if _cmd_exists eza; then
    alias ls='eza --icons --git'
    alias ll='eza -al --icons --git'
fi

# Ctrl+Enter inserts a newline instead of running the line (multi-line editing).
# tools/ghostty-config makes ctrl+enter send the CSI-u encoding so Claude Code
# can tell it apart from plain Enter; zle echoes back any sequence no keymap
# claims as `[13;5u` garbage, so zsh has to claim it too. Both spellings are
# bound because terminals disagree: CSI-u (Ghostty, kitty) and xterm
# modifyOtherKeys. Defined last, after sheldon's plugins and `fzf --zsh`, so
# nothing rebinds over it; bare `bindkey` follows the `main` keymap, which zsh
# linked to emacs or viins from EDITOR/VISUAL before this file ran.
_ctrl_enter_newline() {
    LBUFFER+=$'\n'
}
zle -N _ctrl_enter_newline
bindkey '^[[13;5u' _ctrl_enter_newline
bindkey '^[[27;5;13~' _ctrl_enter_newline

# Word movement for modifier+arrow. zsh's default emacs keymap binds only the
# *bare* cursor keys (Src/Zle/zle_keymap.c: add_cursor_key), so the xterm
# spellings for modifier+arrow are unclaimed and zle echoes them back as
# `[1;3D` / `[1;5D` garbage. `^[[1;3D` / `^[[1;3C` are Option+left/right
# (iTerm2; Ghostty is pinned to `esc:b` / `esc:f` in tools/ghostty-config,
# which are zsh's built-in M-b / M-f and need no binding here). `^[[1;5D` /
# `^[[1;5C` are Ctrl+left/right, the pair Windows Terminal does not claim for
# pane focus. Same placement rule as the ctrl+enter block above: after
# sheldon and `fzf --zsh`, so nothing rebinds over it. Per-terminal
# settings: USAGE.md.
bindkey '^[[1;3D' backward-word
bindkey '^[[1;3C' forward-word
bindkey '^[[1;5D' backward-word
bindkey '^[[1;5C' forward-word

export GPG_TTY=$(tty)
