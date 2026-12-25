#!/usr/bin/env bash
# Installs, upgrades and removes one Flint module on a Debian or Ubuntu server. It lies in the package of the module.
set -Eeuo pipefail
umask 022

usage() {
  cat <<'T'
Cài một module Flint lên máy chủ Ubuntu/Debian. Chạy trong thư mục của gói vừa giải nén.

  sudo ./install.sh [tùy chọn]              cài mới; nếu đã cài thì nâng cấp
  sudo ./install.sh uninstall [--purge]     gỡ, giữ lại dữ liệu; --purge xóa cả dữ liệu

  --name <tên>       tên bản cài, mặc định là tên module. Cài hai cửa hàng cùng module thì đặt hai tên
  --shop "<tên>"     tên cửa hàng
  --color "#0b63ce"  màu chính
  --port <cổng>      mặc định là cổng trống đầu tiên từ 5240
  --domain <miền>    tạo sẵn cấu hình Caddy và Nginx cho tên miền này, không tự sửa máy chủ web
  --lan              cho các máy khác trong mạng nội bộ vào thẳng, không qua HTTPS
  --sample           nạp dữ liệu mẫu (chỉ khi gói có kèm và cửa hàng còn trống)
  --prefix <thư mục> cài vào một thư mục, không cần root và systemd, để chạy thử
  --yes              không hỏi lại khi dùng --purge

Gỡ khi không còn gói: sudo flint-<tên> uninstall
T
}

say() { printf '%s\n' "$*"; }
die() { printf 'Lỗi: %s\n' "$*" >&2; exit 1; }

HERE=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd -P)
ACTION=install NAME='' SHOP='' COLOR='' PORT='' DOMAIN='' LAN='' SAMPLE='' PREFIX='' PURGE='' YES=''
case ${1:-} in install | upgrade) shift ;; uninstall) ACTION=uninstall; shift ;; esac
while [ $# -gt 0 ]; do
  case $1 in
    --name | --shop | --color | --port | --domain | --prefix)
      [ $# -ge 2 ] && [ -n "$2" ] || die "$1 cần một giá trị"
      case $1 in --name) NAME=$2 ;; --shop) SHOP=$2 ;; --color) COLOR=$2 ;; --port) PORT=$2 ;; --domain) DOMAIN=$2 ;; --prefix) PREFIX=$2 ;; esac
      shift 2 ;;
    --lan) LAN=1; shift ;;
    --sample) SAMPLE=1; shift ;;
    --purge) PURGE=1; shift ;;
    --yes) YES=1; shift ;;
    -h | --help) usage; exit 0 ;;
    *) usage >&2; die "không hiểu $1" ;;
  esac
done

# ---- where things lie
[ -r "$HERE/VERSION" ] || die 'thiếu file VERSION, hãy chạy install.sh trong thư mục của gói'
read -r MODULE VERSION ARCH <"$HERE/VERSION"
NAME=${NAME:-$MODULE}
[[ $NAME =~ ^[a-z][a-z0-9-]{0,23}$ ]] || die '--name gồm chữ thường không dấu, số và dấu -, tối đa 24 ký tự'
[[ -z $PORT || $PORT =~ ^[1-9][0-9]{1,4}$ && $PORT -le 65535 ]] || die '--port là một số tới 65535'
[[ -z $DOMAIN || $DOMAIN =~ ^[A-Za-z0-9]([A-Za-z0-9.-]*[A-Za-z0-9])?$ ]] || die "tên miền không đúng: $DOMAIN"
[[ -z $LAN || -z $DOMAIN ]] || die 'chọn một trong hai: --domain (qua HTTPS) hoặc --lan (mạng nội bộ)'
if [ -n "$PREFIX" ]; then
  mkdir -p "$PREFIX"; PREFIX=$(cd "$PREFIX" && pwd -P)
fi
OWNER=flint-$NAME UNIT=flint-$NAME
APP=$PREFIX/opt/flint/$NAME ETC=$PREFIX/etc/flint DATA=$PREFIX/var/lib/flint/$NAME
ENV=$ETC/$NAME.env UNITS=$PREFIX/etc/systemd/system TOOL=$PREFIX/usr/local/bin/flint-$NAME
PIDFILE=$DATA/flint.pid HOLD=$DATA/.nang-cap

if [ -z "$PREFIX" ]; then
  [ "$(id -u)" = 0 ] || die 'cần quyền root, hãy chạy bằng sudo'
  [ -d /run/systemd/system ] || die 'máy này không chạy systemd. Dùng Docker (thư mục docker trong gói) hoặc --prefix để chạy thử'
  for t in runuser useradd flock sha256sum; do command -v $t >/dev/null || die "thiếu lệnh $t"; done
fi

# ---- the program, run as the user of the service
run() { # run <release folder> <command...>
  local from=$1; shift
  if [ -n "$PREFIX" ]; then exec "$from/flint" "$@"; else exec runuser -u "$OWNER" -- "$from/flint" "$@"; fi
}
flint() { ( set -a; . "$ENV"; set +a; cd "$DATA"; run "$@" ) }
own() { [ -n "$PREFIX" ] || chown -R "$OWNER:$OWNER" "$@"; }

running() {
  if [ -n "$PREFIX" ]; then [ -s "$PIDFILE" ] && kill -0 "$(cat "$PIDFILE")" 2>/dev/null; else systemctl is-active --quiet "$UNIT"; fi
}
start() {
  if [ -n "$PREFIX" ]; then
    ( set -a; . "$ENV"; set +a; cd "$DATA"; exec 9>&-; nohup "$APP/current/flint" serve >>"$DATA/flint.log" 2>&1 </dev/null & echo $! >"$PIDFILE" )
  else systemctl reset-failed "$UNIT" 2>/dev/null || true; systemctl start "$UNIT"; fi
}
stop() {
  if [ -n "$PREFIX" ]; then
    if running; then
      kill "$(cat "$PIDFILE")"
      for _ in $(seq 100); do running || break; sleep 0.2; done
      if running; then say 'chương trình không chịu dừng' >&2; return 1; fi
    fi
    rm -f "${PIDFILE:?}"
  else systemctl stop "$UNIT"; fi
}
healthy() { flint "$APP/current" health "${1:-60}" >/dev/null; }
last_words() {
  if [ -n "$PREFIX" ]; then tail -n 15 "$DATA/flint.log" >&2 || true; else journalctl -u "$UNIT" -n 15 --no-pager -o cat >&2 || true; fi
}
point() { ln -sfn "$1" "$APP/.current"; mv -Tf "$APP/.current" "$APP/current"; } # one step, never without a release

mkdir -p "$ETC"
exec 9>"$ETC/.$NAME.lock"
flock -n 9 || die "một lần cài khác của $NAME đang chạy"

# ---- uninstall
if [ $ACTION = uninstall ]; then
  [ -e "$APP" ] || [ -e "$DATA" ] || die "không thấy bản cài nào tên $NAME"
  if [ -n "$PURGE" ] && [ -z "$YES" ]; then
    read -r -p "Xóa hẳn dữ liệu và mọi bản sao lưu trong $DATA? Gõ $NAME để xác nhận: " sure || true
    [ "${sure:-}" = "$NAME" ] || die 'chưa xóa gì'
  fi
  if [ -n "$PREFIX" ]; then stop; else
    systemctl disable --now "$UNIT-backup.timer" "$UNIT.service" 2>/dev/null || true
    systemctl stop "$UNIT-backup.service" 2>/dev/null || true
  fi
  rm -f "${UNITS:?}/${UNIT:?}.service" "${UNITS:?}/${UNIT:?}-backup.service" "${UNITS:?}/${UNIT:?}-backup.timer" "${TOOL:?}"
  [ -n "$PREFIX" ] || systemctl daemon-reload
  rm -rf "${APP:?}"
  if [ -n "$PURGE" ]; then
    rm -rf "${DATA:?}"
    rm -f "${ENV:?}" "${ETC:?}/${NAME:?}.Caddyfile" "${ETC:?}/${NAME:?}.nginx.conf" "${ETC:?}/.${NAME:?}.lock"
    if [ -z "$PREFIX" ] && id "$OWNER" >/dev/null 2>&1; then userdel "$OWNER"; fi
    say "Đã gỡ $NAME và xóa hết dữ liệu."
  else
    say "Đã gỡ $NAME. Dữ liệu và bản sao lưu còn nguyên trong $DATA, cấu hình trong $ENV."
    say "Cài lại cùng tên thì dùng tiếp dữ liệu này."
  fi
  exit 0
fi

# ---- the package itself
machine=$(uname -m); case $machine in x86_64) machine=amd64 ;; aarch64) machine=arm64 ;; esac
[ "$machine" = "$ARCH" ] || die "gói này cho máy $ARCH, máy này là $machine"
(cd "$HERE" && sha256sum --quiet -c SHA256SUMS >/dev/null 2>&1) || die 'gói bị hỏng hoặc thiếu file, hãy tải lại'
[ -z "$SAMPLE" ] || [ -d "$HERE/mau" ] || die 'gói này không kèm dữ liệu mẫu'
if [ -f "$DATA/module" ] && [ "$(cat "$DATA/module")" != "$MODULE" ]; then
  die "bản cài $NAME là module $(cat "$DATA/module"), gói này là $MODULE. Dùng --name để cài thêm bên cạnh"
fi

taken() { # by a program that runs now, or by another Flint that happens to be stopped
  local f
  for f in "$ETC"/*.env; do [ "$f" = "$ENV" ] || ! grep -qsx "PORT=$1" "$f" || return 0; done
  (exec 3<>"/dev/tcp/127.0.0.1/$1") 2>/dev/null
}

write_env() {
  local host=127.0.0.1 proxy=1 daily=0
  if [ -n "$LAN" ]; then host=0.0.0.0 proxy=0; fi
  if [ -n "$PREFIX" ]; then daily=1; fi
  (umask 077; cat >"$ENV.new" <<T
# Cấu hình của $NAME. Sửa xong chạy: flint-$NAME restart
HOST=$host
PORT=$PORT
FLINT_CONFIG="$DATA/client/config.json"
FLINT_DB="$DATA/flint.sqlite"
FLINT_BACKUPS="$DATA/backups"
FLINT_BACKUP_KEEP=14
FLINT_COOKIE=flint_${NAME//-/_}
# 1 khi đứng sau Caddy, Nginx hoặc Cloudflare Tunnel trên cùng máy
FLINT_TRUST_PROXY=$proxy
# 0 vì systemd đã hẹn giờ sao lưu mỗi ngày
FLINT_BACKUP_DAILY=$daily
# Chương trình nhận đường dẫn của mỗi bản sao lưu mới để chép sang máy khác
#FLINT_BACKUP_HOOK=/usr/local/bin/chep-ban-sao
T
  )
  mv "$ENV.new" "$ENV"
}

hardened() {
  cat <<T
User=$OWNER
Group=$OWNER
EnvironmentFile=$ENV
WorkingDirectory=$DATA
Environment=HOME=$DATA
UMask=0077
NoNewPrivileges=yes
CapabilityBoundingSet=
AmbientCapabilities=
ProtectSystem=strict
ReadWritePaths=$DATA
ProtectHome=yes
PrivateTmp=yes
PrivateDevices=yes
ProtectClock=yes
ProtectHostname=yes
ProtectKernelLogs=yes
ProtectKernelModules=yes
ProtectKernelTunables=yes
ProtectControlGroups=yes
ProtectProc=invisible
RestrictAddressFamilies=AF_INET AF_INET6 AF_UNIX
RestrictNamespaces=yes
RestrictRealtime=yes
RestrictSUIDSGID=yes
LockPersonality=yes
MemoryDenyWriteExecute=yes
SystemCallArchitectures=native
SystemCallFilter=@system-service
SystemCallErrorNumber=EPERM
T
}

write_units() {
  [ -z "$PREFIX" ] || return 0
  cat >"$UNITS/$UNIT.service" <<T
[Unit]
Description=Flint $MODULE ($NAME)
After=network-online.target
Wants=network-online.target
StartLimitIntervalSec=300
StartLimitBurst=10

[Service]
Type=notify
ExecStart=$APP/current/flint serve
Restart=always
RestartSec=3
TimeoutStartSec=120
TimeoutStopSec=30
WatchdogSec=60
$(hardened)

[Install]
WantedBy=multi-user.target
T
  cat >"$UNITS/$UNIT-backup.service" <<T
[Unit]
Description=Sao lưu Flint $MODULE ($NAME)

[Service]
Type=oneshot
ExecStart=$APP/current/flint backup
Nice=10
IOSchedulingClass=idle
TimeoutStartSec=3h
$(hardened)
T
  cat >"$UNITS/$UNIT-backup.timer" <<T
[Unit]
Description=Sao lưu Flint $MODULE ($NAME) mỗi ngày

[Timer]
OnCalendar=*-*-* 02:00:00
RandomizedDelaySec=30min
Persistent=true

[Install]
WantedBy=timers.target
T
  systemctl daemon-reload
}

write_tool() {
  mkdir -p "$(dirname "$TOOL")"
  sed -e "s|@NAME@|$NAME|g" -e "s|@OWNER@|$OWNER|g" -e "s|@PREFIX@|$PREFIX|g" -e "s|@APP@|$APP|g" -e "s|@DATA@|$DATA|g" -e "s|@ENV@|$ENV|g" "$1/flint-tool.sh" >"$TOOL.new"
  chmod 755 "$TOOL.new"; mv "$TOOL.new" "$TOOL"
}

copy_release() { # sets RELEASE
  RELEASE=$APP/releases/$VERSION
  local n=2
  while [ -e "$RELEASE" ] && ! cmp -s "$HERE/SHA256SUMS" "$RELEASE/SHA256SUMS"; do RELEASE=$APP/releases/$VERSION-$n; n=$((n + 1)); done
  if [ -e "$RELEASE" ]; then return 0; fi
  mkdir -p "$APP/releases"; rm -rf "${APP:?}/releases/.new"; mkdir "$APP/releases/.new"
  cp -R "$HERE/." "$APP/releases/.new/"
  [ -n "$PREFIX" ] || chown -R root:root "$APP/releases/.new"
  chmod -R u=rwX,go=rX "$APP/releases/.new"
  mv "$APP/releases/.new" "$RELEASE"
}

proxy_files() {
  local port; port=$(sed -n 's/^PORT=//p' "$ENV")
  cat >"$ETC/$NAME.Caddyfile" <<T
$DOMAIN {
	reverse_proxy 127.0.0.1:$port
}
T
  cat >"$ETC/$NAME.nginx.conf" <<T
server {
    listen 80;
    server_name $DOMAIN;
    client_max_body_size 20m;
    location / {
        proxy_pass http://127.0.0.1:$port;
        proxy_set_header Host \$host;
        proxy_set_header X-Forwarded-For \$remote_addr;
        proxy_set_header X-Forwarded-Proto \$scheme;
        proxy_buffering off;
        proxy_read_timeout 1h;
    }
}
T
}

FRESH=1 OLD=''
if [ -L "$APP/current" ]; then FRESH=''; OLD=$(readlink -f "$APP/current"); fi

if [ -n "$FRESH" ]; then
  # ---- a new installation, or the program again for data that was kept
  if [ -f "$DATA/flint.sqlite" ] && [ -n "$SAMPLE" ]; then die "$DATA đã có dữ liệu, không nạp mẫu vào"; fi
  if [ ! -f "$ENV" ]; then
    if [ -n "$PORT" ]; then if taken "$PORT"; then die "cổng $PORT đang có chương trình khác dùng"; fi
    else PORT=5240; while taken "$PORT"; do PORT=$((PORT + 1)); done; fi
  fi
  if [ -z "$PREFIX" ] && ! id "$OWNER" >/dev/null 2>&1; then
    useradd --system --user-group --home-dir "$DATA" --no-create-home --shell /usr/sbin/nologin "$OWNER"
  fi
  mkdir -p "$APP" "$DATA/backups" "$UNITS"
  chmod 750 "$DATA"
  [ -f "$ENV" ] || write_env
  copy_release
  own "$DATA"
  if [ ! -f "$DATA/client/config.json" ]; then
    new=(new "$DATA/client" --keep --name "${SHOP:-$(sed -n 's/^NAME=//p' "$HERE/TITLE")}")
    [ -z "$COLOR" ] || new+=(--color "$COLOR")
    ( cd "$DATA"; export FLINT_CONFIG="$RELEASE/config.json"; run "$RELEASE" "${new[@]}" ) >/dev/null
  fi
  if [ -n "$SAMPLE" ] && [ -d "$HERE/mau/public" ]; then cp -R "$HERE/mau/public/." "$DATA/client/public/"; fi
  printf '%s\n' "$MODULE" >"$DATA/module"
  own "$DATA"
  flint "$RELEASE" check >/dev/null
  [ -z "$SAMPLE" ] || flint "$RELEASE" sample "$RELEASE/mau/demo.json"
  point "$RELEASE"; write_units; write_tool "$RELEASE"
  if ! { start && healthy; }; then
    last_words; stop || true
    die "chương trình chưa chạy được, xem nhật ký ở trên. Sửa xong chạy lại install.sh, hoặc gỡ bằng: $TOOL uninstall"
  fi
  if [ -z "$PREFIX" ]; then
    systemctl enable --quiet "$UNIT.service" "$UNIT-backup.timer"
    systemctl start "$UNIT-backup.timer"
  fi
else
  # ---- upgrade: stop, copy, switch, check, and all the way back when anything goes wrong
  [ -f "$ENV" ] || die "thiếu $ENV"
  [ -z "$SAMPLE$PORT$LAN$SHOP$COLOR" ] || die "đã cài rồi. Nâng cấp không nhận --sample, --port, --lan, --shop, --color; đổi cổng trong $ENV, đổi tên và màu ở trang Cấu hình"
  copy_release
  if [ "$RELEASE" = "$OLD" ] && running && healthy 5; then
    [ -z "$DOMAIN" ] || proxy_files
    say "$NAME đang chạy đúng phiên bản $VERSION, không có gì để nâng cấp."; exit 0
  fi
  flint "$RELEASE" check >/dev/null || die 'bản mới không đọc được cấu hình hiện tại, chưa thay đổi gì'
  size=0; for f in "$DATA"/flint.sqlite "$DATA"/flint.sqlite-wal; do [ ! -f "$f" ] || size=$((size + $(stat -c %s "$f"))); done
  free=$(($(df -Pk "$DATA" | awk 'NR==2 {print $4}') * 1024))
  [ "$free" -gt $((size * 3 + 100000000)) ] || die "ổ đĩa còn quá ít chỗ để sao lưu trước khi nâng cấp ($((free / 1000000)) MB)"

  STAGE=before
  back() {
    trap - ERR INT TERM; set +e
    say 'Nâng cấp không thành, đang đưa về bản cũ…' >&2
    if [ $STAGE = switched ]; then
      last_words; stop
      if [ -f "$HOLD/flint.sqlite" ]; then
        rm -f "${DATA:?}/flint.sqlite" "${DATA:?}/flint.sqlite-wal" "${DATA:?}/flint.sqlite-shm"
        cp -p "$HOLD"/flint.sqlite* "$DATA/"
      fi
      point "$OLD"
      if [ -z "$PREFIX" ]; then cp -p "$HOLD"/units/* "$UNITS/"; systemctl daemon-reload; fi
      write_tool "$OLD"
    fi
    if { running || start; } && healthy; then
      rm -rf "${HOLD:?}"
      [ "$RELEASE" = "$OLD" ] || rm -rf "${RELEASE:?}"
      die "đã trở lại bản cũ và đang chạy bình thường, dữ liệu như trước lúc nâng cấp"
    fi
    last_words
    die "bản cũ cũng chưa chạy lại được. Dữ liệu trước lúc nâng cấp còn trong $HOLD và $DATA/backups"
  }
  trap back ERR INT TERM
  stop
  rm -rf "${HOLD:?}"; mkdir -p "$HOLD/units"
  if [ -f "$DATA/flint.sqlite" ]; then
    # without the hook: trouble with the other machine must not hold up an upgrade
    copy=$( set -a; . "$ENV"; FLINT_BACKUP_HOOK=''; set +a; cd "$DATA"; run "$OLD" backup 2>&1 ) || { say "$copy" >&2; back; }
    say "Đã sao lưu trước khi nâng cấp: $copy"
    for f in "$DATA"/flint.sqlite "$DATA"/flint.sqlite-wal "$DATA"/flint.sqlite-shm; do [ ! -f "$f" ] || cp -p "$f" "$HOLD/"; done
  fi
  [ -n "$PREFIX" ] || cp -p "$UNITS/$UNIT".service "$UNITS/$UNIT"-backup.* "$HOLD/units/"
  STAGE=switched
  point "$RELEASE"; write_units; write_tool "$RELEASE"
  start || back
  healthy || back
  trap - ERR INT TERM
  rm -rf "${HOLD:?}"
  for d in "${APP:?}"/releases/*; do # the one before stays, for a look back
    [ "$d" = "$RELEASE" ] || [ "$d" = "$OLD" ] || rm -rf "${d:?}"
  done
fi

[ -z "$DOMAIN" ] || proxy_files
port=$(sed -n 's/^PORT=//p' "$ENV")
say
say "$NAME ($MODULE $VERSION) đang chạy ở http://127.0.0.1:$port"
[ -z "$LAN" ] || say "Máy khác trong mạng vào bằng http://<địa chỉ IP của máy này>:$port. Không mở cổng này ra Internet."
if [ -n "$DOMAIN" ]; then
  say "Cấu hình cho https://$DOMAIN: $ETC/$NAME.Caddyfile hoặc $ETC/$NAME.nginx.conf (chép một file vào máy chủ web, xem HUONG-DAN.md)"
fi
if code=$(flint "$APP/current" code 2>/dev/null); then
  say "Mã thiết lập để tạo tài khoản chủ (dùng một lần): $code"
fi
if [ -n "$PREFIX" ]; then say "Quản lý: $TOOL help"; else say "Quản lý: sudo flint-$NAME help"; fi
