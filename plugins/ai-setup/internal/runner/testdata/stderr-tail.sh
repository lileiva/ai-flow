#!/bin/sh
echo "HEAD-OF-STDERR" >&2
i=0
while [ "$i" -lt 64 ]; do
	echo "line $i of padding text to push the stderr output past two KiB" >&2
	i=$((i + 1))
done
echo "failed in $AI_SETUP_REPO" >&2
echo "TAIL-OF-STDERR" >&2
exit 1
