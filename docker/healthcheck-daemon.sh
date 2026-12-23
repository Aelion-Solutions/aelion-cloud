#!/bin/sh
# Daemon health: live RPC session via localhost admin API.
set -e

exec daemonctl health
