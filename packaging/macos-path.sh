#!/bin/sh
set -eu

# The product only targets CurrentUserHomeDirectory. Never edit a system
# profile or run the user's shell startup files from the installer.
if [ "$(id -u)" -eq 0 ] || [ -z "$HOME" ] || [ ! -x "$HOME/.local/bin/srvx" ]; then
  echo "[!] Не удалось подтвердить установку srvx в домашнюю папку пользователя." >&2
  exit 1
fi

profile="$HOME/.zprofile"
# Installer.app may not inherit the login shell from a terminal.
login_shell=${SHELL:-}
if [ -x /usr/bin/dscl ]; then
  shell_record=$(/usr/bin/dscl /Search -read "/Users/$(id -un)" UserShell 2>/dev/null || true)
  [ -z "$shell_record" ] || login_shell=${shell_record#UserShell: }
fi
case "$login_shell" in
  */bash)
    # Bash reads only the first matching login profile.
    for file in .bash_profile .bash_login .profile; do
      profile="$HOME/$file"
      [ ! -f "$profile" ] || break
    done
    ;;
esac

line='case ":$PATH:" in *":$HOME/.local/bin:"*) ;; *) export PATH="$PATH:$HOME/.local/bin" ;; esac # srvx'
echo "[*] Проверяем PATH в $profile..." >&2
if [ -f "$profile" ] && grep -Fqx "$line" "$profile"; then
  echo "[OK] Настройка PATH уже есть в профиле." >&2
else
  printf '\n%s\n' "$line" >> "$profile"
  echo "[OK] PATH настроен. Откройте новое окно терминала." >&2
fi
