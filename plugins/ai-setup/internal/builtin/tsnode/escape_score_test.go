package tsnode

import "testing"

func TestEscapeHatchCount_StrictlyDecreasingProperty(t *testing.T) {
	previous := *escapeResult(defaultHalfScoreAt, 0).Score
	for count := int64(1); count <= 10000; count++ {
		score := *escapeResult(defaultHalfScoreAt, count).Score
		if score >= previous {
			t.Fatalf("score(%d) = %v, want below score(%d) = %v", count, score, count-1, previous)
		}
		previous = score
	}
}
