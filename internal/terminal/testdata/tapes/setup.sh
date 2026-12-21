export PS1='\[\e[38;2;208;128;64m\]$\[\e[0m\] '
{ echo one
} </dev/null >>'/work/it'\''s/tape/setup.log' 2>&1 || echo "1 $?" >'/work/it'\''s/tape/setup.failed'
[ -e '/work/it'\''s/tape/setup.failed' ] || { cd /tmp
export A=1
} </dev/null >>'/work/it'\''s/tape/setup.log' 2>&1 || echo "2 $?" >'/work/it'\''s/tape/setup.failed'
: >'/work/it'\''s/tape/setup.done'
printf '\033[H\033[2J\033[3J'
