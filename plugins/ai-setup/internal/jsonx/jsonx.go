// Package jsonx encodes the documents ai-setup writes in one canonical form.
package jsonx

import "encoding/json"

// Marshal encodes v indented by two spaces with a trailing newline. Callers
// pass only plain data structs, so an encoding failure is a programming error
// and panics instead of being returned.
func Marshal(v any) []byte {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		panic(err)
	}
	return append(b, '\n')
}
