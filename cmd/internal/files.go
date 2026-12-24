package internal

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/bizshuk/ocr_agent/svc/reader"
)

// CollectFiles returns the files a run works on: the single --file when
// given, otherwise every file r reads in source (recursively for the
// classify domain, whose source is fed by nested phone-sync folders).
func CollectFiles(r reader.Reader, source, file string, recursive bool) ([]string, error) {
	if file == "" {
		if recursive {
			return reader.ListRecursive(r, source)
		}
		return reader.List(r, source)
	}
	absolute, err := filepath.Abs(file)
	if err != nil {
		return nil, fmt.Errorf("resolve --file: %w", err)
	}
	info, err := os.Stat(absolute)
	if err != nil {
		return nil, fmt.Errorf("--file: %w", err)
	}
	if !info.Mode().IsRegular() {
		return nil, errors.New("--file must be a regular file")
	}
	if !reader.Supports(r, absolute) {
		return nil, fmt.Errorf("--file must be one of %v", r.Extensions())
	}
	return []string{absolute}, nil
}
