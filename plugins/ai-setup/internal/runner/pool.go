package runner

import (
	"context"
	"sync"

	"github.com/lileiva/ai-flow/plugins/ai-setup/internal/model"
)

// RunAll runs specs on up to workers checks at a time and returns their
// results in spec order, so the outcome does not depend on scheduling.
func RunAll(ctx context.Context, specs []Spec, workers int) []model.Result {
	results := make([]model.Result, len(specs))
	next := make(chan int)
	var wg sync.WaitGroup
	for range workers {
		wg.Go(func() {
			for i := range next {
				results[i] = RunOne(ctx, specs[i])
			}
		})
	}
	for i := range specs {
		next <- i
	}
	close(next)
	wg.Wait()
	return results
}
