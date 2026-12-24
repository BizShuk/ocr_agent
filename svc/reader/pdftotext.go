package reader

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/bizshuk/agentsdk/core"
)

const (
	PDFTOTEXT_BIN     = "pdftotext"
	PDFTOTEXT_INSTALL = "brew install poppler"
	PDFTOTEXT_TIMEOUT = time.Minute
)

// pdfToText reads the text layer of a digital PDF. It does no OCR, so a
// scanned PDF is an error rather than an empty document.
type pdfToText struct{}

func (pdfToText) Extensions() []string { return []string{".pdf"} }

func (pdfToText) Read(ctx context.Context, path string) (core.Part, error) {
	// -layout keeps table columns on one line.
	text, err := run(ctx, PDFTOTEXT_TIMEOUT, PDFTOTEXT_INSTALL, PDFTOTEXT_BIN, "-layout", "-enc", "UTF-8", path, "-")
	if err != nil {
		return core.Part{}, err
	}
	text = strings.TrimSpace(text)
	if text == "" {
		return core.Part{}, errors.New("PDF has no text layer (a scan); read it with " + PP_STRUCTUREV3)
	}
	return textPart(text), nil
}
