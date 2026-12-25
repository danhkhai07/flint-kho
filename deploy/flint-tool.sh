#!/usr/bin/env bash
# Looks after one installed Flint. Made by install.sh.
set -euo pipefail
NAME=@NAME@ OWNER=@OWNER@ PREFIX="@PREFIX@" APP="@APP@" DATA="@DATA@" ENV="@ENV@"
UNIT=flint-$NAME PIDFILE=$DATA/flint.pid
die() { printf 'Lỗi: %s\n' "$*" >&2; exit 1; }
[ -n "$PREFIX" ] || [ "$(id -u)" = 0 ] || die "cần quyền root: sudo flint-$NAME $*"

flint() (
  set -a; . "$ENV"; set +a; cd "$DATA"
  if [ -n "$PREFIX" ]; then exec "$APP/current/flint" "$@"; else exec runuser -u "$OWNER" -- "$APP/current/flint" "$@"; fi
)
running() { if [ -n "$PREFIX" ]; then [ -s "$PIDFILE" ] && kill -0 "$(cat "$PIDFILE")" 2>/dev/null; else systemctl is-active --quiet "$UNIT"; fi; }
start() {
  if [ -n "$PREFIX" ]; then
    running || ( set -a; . "$ENV"; set +a; cd "$DATA"; nohup "$APP/current/flint" serve >>"$DATA/flint.log" 2>&1 </dev/null & echo $! >"$PIDFILE" )
  else systemctl reset-failed "$UNIT" 2>/dev/null || true; systemctl start "$UNIT"; fi
  flint health 60 >/dev/null
}
stop() {
  if [ -n "$PREFIX" ]; then
    if running; then
      kill "$(cat "$PIDFILE")"
      for _ in $(seq 100); do running || break; sleep 0.2; done
      if running; then die 'chương trình không chịu dừng'; fi
    fi
    rm -f "${PIDFILE:?}"
  else systemctl stop "$UNIT"; fi
}
# A command that needs the program stopped. It runs again afterwards, whatever came of the command.
apart() {
  local was='' result=0; if running; then was=1; stop; fi
  flint "$@" || result=$?
  if [ -n "$was" ]; then start || die "chương trình chưa chạy lại được, xem: flint-$NAME logs"; fi
  return $result
}
# The service's own user cannot read a file in somebody's home folder: give it a copy.
lend() {
  [ -f "$1" ] || die "không thấy $1"
  LENT=$(mktemp -d "$DATA/.muon.XXXXXX"); trap 'rm -rf "${LENT:?}"' EXIT
  FILE=$LENT/$(basename "$1"); cp "$1" "$FILE"
  [ -n "$PREFIX" ] || chown -R "$OWNER:$OWNER" "$LENT"
}

case ${1:-help} in
  code | backup | backups | check | health | version | password) flint "$@" ;;
  verify) [ $# = 2 ] || die 'cần một file sao lưu'; lend "$2"; flint verify "$FILE" ;;
  restore)
    if [ $# = 3 ] && [ "$2" = --config ]; then lend "$3"; apart restore --config "$FILE"
    elif [ $# = 2 ] && [ "$2" != --config ]; then lend "$2"; apart restore "$FILE"
    else die "flint-$NAME restore [--config] <file>"; fi ;;
  start) start; echo 'Đang chạy.' ;;
  stop) stop; echo 'Đã dừng.' ;;
  restart) stop; start; echo 'Đang chạy.' ;;
  status)
    if [ -z "$PREFIX" ]; then systemctl --no-pager status "$UNIT" "$UNIT-backup.timer"
    elif running; then echo 'Đang chạy.'; else echo 'Đang dừng.'; exit 3; fi ;;
  logs) shift; if [ -n "$PREFIX" ]; then tail -n 50 "$DATA/flint.log"; else journalctl -u "$UNIT" -u "$UNIT-backup" -n 100 --no-pager "$@"; fi ;;
  uninstall)
    shift; [ -z "$PREFIX" ] || set -- --prefix "$PREFIX" "$@"
    # bash reads a script while it runs, and the installed one is about to be deleted
    COPY=$(mktemp -d); trap 'rm -rf "${COPY:?}"' EXIT
    cp "$APP/current/install.sh" "$APP/current/VERSION" "$COPY/"
    bash "$COPY/install.sh" uninstall --name "$NAME" "$@"; exit ;;
  *) cat <<T
flint-$NAME code                    mã thiết lập để tạo tài khoản chủ lần đầu
flint-$NAME password [tên]          đặt lại mật khẩu của một người; bỏ trống để xem danh sách
flint-$NAME backup                  sao lưu ngay
flint-$NAME backups                 các bản sao lưu đang có
flint-$NAME verify <file>           kiểm tra một bản sao lưu
flint-$NAME restore [--config] <file>   khôi phục, tự dừng và chạy lại; --config lấy cả cấu hình và logo
flint-$NAME start | stop | restart | status | logs
flint-$NAME health | check | version
flint-$NAME uninstall [--purge]     gỡ, giữ dữ liệu; --purge xóa cả dữ liệu
T
  ;;
esac
