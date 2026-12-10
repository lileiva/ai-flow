// Package jsonx encodes the documents ai-setup writes in one canonical form.
package jsonx

import (
	"encoding/json"
	"math"
	"strconv"
)

// Marshal encodes v indented by two spaces with a trailing newline. Callers
// pass only plain data structs, so an encoding failure is a programming error
// and panics instead of being returned.
func Marshal(v any) []byte {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		panic("jsonx: " + err.Error())
	}
	return append(b, '\n')
}

// Fixed2 rounds v half away from zero to two decimals and returns it as a JSON
// number that always prints both decimals, so layer and total scores have the
// same bytes on every platform. The explicit float64 conversion keeps Go from
// fusing the multiplication into an FMA on arm64.
func Fixed2(v float64) json.Number {
	rounded := math.Round(float64(v*100)) / 100
	return json.Number(strconv.FormatFloat(rounded, 'f', 2, 64))
}
