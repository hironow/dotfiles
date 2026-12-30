#!/usr/bin/env bash
# Print the state of the PowerShell $PROFILE blocks `just deploy` manages, as
# `key=value` lines for the doctor to judge. Reads only; writes nothing.
#
# The reading stays here because the text of each managed block belongs to the
# side that writes it (ps_profile_lib.sh, which deploy and clean source). A
# second copy of that text inside the doctor would drift the day a block
# changes. When the blocks become data under config/powershell/, the doctor
# compares the file with the profile and this script goes away.
set -u
# shellcheck source=scripts/ps_profile_lib.sh
. "$(dirname "${BASH_SOURCE[0]}")/ps_profile_lib.sh"

profile="$(resolve_ps_profile)"
legacy="$(ps_profile_legacy)"
printf 'profile=%s\n' "$profile"
printf 'legacy=%s\n' "$legacy"

if ! marks="$(managed_block_lines "$profile")"; then
  printf 'marker-error=%s\n' "${marks:-cannot read $profile}"
  exit 0
fi
legacy_marks=''
if [ "$legacy" != "$profile" ] && ! legacy_marks="$(managed_block_lines "$legacy")"; then
  printf 'marker-error=%s\n' "${legacy_marks:-cannot read $legacy}"
  exit 0
fi
for marker in 'starship init' 'mise activate' 'mise node corepack'; do
  if grep -qF "$marker=" <<<"$marks"; then
    printf 'block-%s=yes\n' "${marker##* }"
  else
    printf 'block-%s=no\n' "${marker##* }"
  fi
done

if ps_profile_starship_before_mise "$profile"; then
  printf 'starship-before-mise=yes\n'
else
  printf 'starship-before-mise=no\n'
fi

# absent, unclosed, current or stale.
printf 'mise-block=%s\n' "$(ps_profile_mise_state "$profile")"
printf 'jev-block=%s\n' "$(ps_profile_jev_state "$profile")"

if [ -n "$legacy_marks" ]; then
  printf 'legacy-blocks=yes\n'
else
  printf 'legacy-blocks=no\n'
fi
