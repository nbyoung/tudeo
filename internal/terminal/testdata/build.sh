#!/bin/sh
# Builds a small Git repository in the directory $1, with a sample identity and fixed dates, for the terminal tests.
set -e
mkdir "$1"
cd "$1"
git init -q -b main
export GIT_AUTHOR_NAME="Ada Sample" GIT_AUTHOR_EMAIL="ada@example.org" GIT_COMMITTER_NAME="Ada Sample" GIT_COMMITTER_EMAIL="ada@example.org"
echo one >a.txt
git add a.txt
GIT_AUTHOR_DATE="2026-01-02T03:04:05Z" GIT_COMMITTER_DATE="2026-01-02T03:04:05Z" git commit -q -m "First"
echo two >b.txt
git add b.txt
GIT_AUTHOR_DATE="2026-01-03T03:04:05Z" GIT_COMMITTER_DATE="2026-01-03T03:04:05Z" git commit -q -m "Second"
