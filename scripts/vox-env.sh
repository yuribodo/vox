# shellcheck shell=bash
# Loads Vox settings for the desktop shortcut from ~/.config/vox/env, read on
# every press: Cinnamon starts shortcuts with the environment it got at login,
# so variables exported later (for example in ~/.xprofile) need a new session.
#
# Only VOX_NAME=value lines are applied; the file is never executed as shell.
# Blank lines and # comments are skipped. Variables already set win, so a
# terminal can still override the file.
load_vox_env() {
  local file="${1:-${XDG_CONFIG_HOME:-$HOME/.config}/vox/env}" line name value
  [[ -f "$file" && ! -L "$file" ]] || return 0
  if [[ ! -O "$file" ]] || [[ -n "$(find "$file" -maxdepth 0 -perm /022)" ]]; then
    printf 'vox: ignoring %s: it must be yours and not writable by others\n' "$file" >&2
    return 0
  fi
  while IFS= read -r line || [[ -n "$line" ]]; do
    [[ "$line" =~ ^[[:space:]]*(#|$) ]] && continue
    if [[ "$line" =~ ^[[:space:]]*(export[[:space:]]+)?(VOX_[A-Z0-9_]+)=(.*)$ ]]; then
      name="${BASH_REMATCH[2]}" value="${BASH_REMATCH[3]}"
      [[ -n "${!name+set}" ]] || export "$name=$value"
    else
      printf 'vox: ignoring line in %s: %s\n' "$file" "$line" >&2
    fi
  done <"$file"
}
