#!/bin/sh
# Runs the API and nginx. If either stops, the container stops, so whatever
# is hosting it starts a fresh one.
server &
api=$!
nginx -g 'daemon off;' &
web=$!
trap 'kill $api $web 2>/dev/null' TERM INT
while kill -0 $api 2>/dev/null && kill -0 $web 2>/dev/null; do sleep 2; done
kill $api $web 2>/dev/null
exit 1
