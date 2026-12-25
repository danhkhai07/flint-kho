#!/bin/sh
# The first start makes the client's own configuration, which then stays in the volume.
set -e
umask 077
if [ $# = 0 ] || [ "$1" = serve ]; then
  [ -f /data/client/config.json ] || FLINT_CONFIG=/app/config.json /app/flint new /data/client --keep --name "${SHOP:-Flint}" >/dev/null
fi
exec /app/flint "$@"
