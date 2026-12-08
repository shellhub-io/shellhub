#!/bin/sh

set -eu

{
    echo "Port 8888"
    echo "Listen 0.0.0.0"
    echo "Timeout 600"
    echo "LogLevel Info"
    if [ -n "${PROXY_USER:-}" ]; then
        echo "BasicAuth ${PROXY_USER} ${PROXY_PASSWORD}"
    fi
} > /tmp/tinyproxy.conf

exec tinyproxy -d -c /tmp/tinyproxy.conf
