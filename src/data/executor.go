package data

import (
	"context"
	"os/exec"
	"strings"

	"github.com/DemonHunter29/CheckUser/src/domain/contract"
)

type bashExecutor struct {
}

func NewBashExecutor() contract.Executor {
	return &bashExecutor{}
}

func (b *bashExecutor) Execute(ctx context.Context, programa string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, programa, args...)

	result, err := cmd.Output()
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(result)), nil
}
