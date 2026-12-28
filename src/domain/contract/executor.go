package contract

import "context"

// Executor roda um programa. Cada argumento chega inteiro ao programa, sem
// passar por shell nem ser cortado nos espaços.
type Executor interface {
	Execute(ctx context.Context, programa string, args ...string) (string, error)
}
