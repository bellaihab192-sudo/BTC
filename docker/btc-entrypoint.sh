#!/bin/sh
set -eu

# Railway mounts persistent volumes after the image is built. Prepare the
# selected data directory before dropping privileges so cold-start sandboxes
# and mounted Mainnet volumes are both writable by the btc process.
data_dir=/var/lib/btc/data
previous=
for arg in "$@"; do
  if [ "$previous" = "-data" ]; then
    data_dir=$arg
  fi
  previous=$arg
done

mkdir -p "$data_dir"
chown -R btc:btc "$data_dir"
exec su-exec btc /usr/local/bin/btc-node "$@"
