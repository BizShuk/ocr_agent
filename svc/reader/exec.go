package reader

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"time"
)

// STDERR_LIMIT keeps the end of a tool's stderr, where the actual error is:
// a Python traceback runs to kilobytes.
const STDERR_LIMIT = 500

// run executes an external reader and returns its stdout. install says how to
// get the tool when it is not on PATH.
func run(ctx context.Context, timeout time.Duration, install, bin string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, args...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	switch {
	case err == nil:
		return stdout.String(), nil
	case errors.Is(err, exec.ErrNotFound):
		return "", fmt.Errorf("%s is not on PATH (install: %s)", bin, install)
	case ctx.Err() != nil:
		return "", fmt.Errorf("%s: %w", bin, ctx.Err())
	}
	message := strings.TrimSpace(stderr.String())
	if len(message) > STDERR_LIMIT {
		message = "..." + strings.ToValidUTF8(message[len(message)-STDERR_LIMIT:], "")
	}
	return "", fmt.Errorf("%s: %w: %s", bin, err, message)
}
