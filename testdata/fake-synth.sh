#!/bin/sh
# A fake synthesiser for tests: reads text on stdin and writes a WAV of silence to $1,
# one second per 15 characters of text (at least 0.2 s). Needs ffmpeg, never Piper.
out="$1"
n=$(wc -c | tr -d ' ')
dur=$(awk -v n="$n" 'BEGIN { d = n / 15; if (d < 0.2) d = 0.2; printf "%.2f", d }')
exec ffmpeg -hide_banner -loglevel error -y -f lavfi -i anullsrc=r=22050:cl=mono -t "$dur" "$out"
