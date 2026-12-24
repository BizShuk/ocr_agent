package reader

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/bizshuk/agentsdk/core"
	"github.com/bizshuk/ocr_agent/svc/imagefile"
)

const (
	PADDLEOCR_BIN     = "paddleocr"
	PADDLEOCR_INSTALL = "uv tool install --python 3.11 --with paddlepaddle 'paddleocr[doc-parser]'"
	// PADDLEOCR_TIMEOUT covers a first run that downloads the weights and a
	// PDF of many pages on CPU.
	PADDLEOCR_TIMEOUT = 30 * time.Minute
	// INPUT_STEM names the staged document, and so the Markdown output.
	INPUT_STEM = "input"
)

// paddleArgs keep layout, table and text recognition and turn the rest off.
// The mobile detector needs about 2.5 GB where the default server one peaks
// above 11 GB, for the same text.
var paddleArgs = []string{
	"--device", "cpu",
	"--text_detection_model_name", "PP-OCRv5_mobile_det",
	"--use_doc_unwarping", "False",
	"--use_seal_recognition", "False",
	"--use_formula_recognition", "False",
	"--use_chart_recognition", "False",
}

// ppStructureV3 runs PaddleOCR's PP-StructureV3 on this machine and returns
// Markdown with tables. Each file is its own process, so the model memory is
// released between runs.
type ppStructureV3 struct{}

func (ppStructureV3) Extensions() []string {
	return append([]string{".pdf"}, imagefile.SupportedExtensions()...)
}

func (ppStructureV3) Read(ctx context.Context, path string) (core.Part, error) {
	dir, err := os.MkdirTemp("", "ocr_agent-structure-*")
	if err != nil {
		return core.Part{}, fmt.Errorf("create work dir: %w", err)
	}
	defer os.RemoveAll(dir)

	input, err := stageInput(ctx, path, dir)
	if err != nil {
		return core.Part{}, err
	}
	out := filepath.Join(dir, "out")
	args := append([]string{"pp_structurev3", "-i", input, "--save_path", out}, paddleArgs...)
	if _, err := run(ctx, PADDLEOCR_TIMEOUT, PADDLEOCR_INSTALL, PADDLEOCR_BIN, args...); err != nil {
		return core.Part{}, err
	}
	text, err := joinPages(out)
	if err != nil {
		return core.Part{}, err
	}
	return textPart(text), nil
}

// stageInput gives the document a fixed name in dir, because PaddleOCR names
// its output after the input. HEIC, which it cannot open, becomes a JPEG.
func stageInput(ctx context.Context, path, dir string) (string, error) {
	ext := strings.ToLower(filepath.Ext(path))
	if ext != ".heic" {
		absolute, err := filepath.Abs(path)
		if err != nil {
			return "", err
		}
		link := filepath.Join(dir, INPUT_STEM+ext)
		if err := os.Symlink(absolute, link); err != nil {
			return "", fmt.Errorf("stage input: %w", err)
		}
		return link, nil
	}
	img, err := imagefile.Load(ctx, path)
	if err != nil {
		return "", err
	}
	out := filepath.Join(dir, INPUT_STEM+".jpg")
	if err := os.WriteFile(out, img.Data, 0o600); err != nil {
		return "", fmt.Errorf("write jpeg: %w", err)
	}
	return out, nil
}

// joinPages reads the Markdown PaddleOCR saved: input.md for an image,
// input_0.md, input_1.md, ... for the pages of a PDF.
func joinPages(dir string) (string, error) {
	var pages []string
	add := func(name string) (found bool, err error) {
		data, err := os.ReadFile(filepath.Join(dir, name))
		if errors.Is(err, os.ErrNotExist) {
			return false, nil
		}
		if err != nil {
			return false, fmt.Errorf("read %s output: %w", PP_STRUCTUREV3, err)
		}
		if text := strings.TrimSpace(string(data)); text != "" {
			pages = append(pages, text)
		}
		return true, nil
	}
	if _, err := add(INPUT_STEM + ".md"); err != nil {
		return "", err
	}
	for i := 0; ; i++ {
		found, err := add(INPUT_STEM + "_" + strconv.Itoa(i) + ".md")
		if err != nil {
			return "", err
		}
		if !found {
			break
		}
	}
	if len(pages) == 0 {
		return "", errors.New(PP_STRUCTUREV3 + " found no text")
	}
	return strings.Join(pages, "\n\n"), nil
}
