#!/bin/sh
# Hangs in a child process, so only killing the whole process group stops it.
sleep 5 &
wait
