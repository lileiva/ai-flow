#!/bin/sh
bad='{"path":"/x.yml","message":"m"}'
printf '{"schemaVersion":1,"status":"fail","score":0,"summary":"","evidence":[%s,%s,%s,%s,%s,%s,%s,%s]}\n' \
	"$bad" "$bad" "$bad" "$bad" "$bad" "$bad" "$bad" "$bad"
