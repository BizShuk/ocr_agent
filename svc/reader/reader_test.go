package reader

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/bizshuk/agentsdk/core"
	"github.com/bizshuk/ocr_agent/svc/pdf/pdftest"
)

func TestSupportsByReader(t *testing.T) {
	cases := map[string]struct{ yes, no []string }{
		VISION:         {[]string{"a.jpg", "a.JPG", "a.HEIC", "a.webp"}, []string{"a.pdf", "a.txt", "a", "a.heic.bak"}},
		PDFTOTEXT:      {[]string{"a.pdf", "a.PDF"}, []string{"a.jpg", "a.json"}},
		PP_STRUCTUREV3: {[]string{"a.pdf", "a.png", "a.HEIC"}, []string{"a.json"}},
	}
	for name, c := range cases {
		r, err := Lookup(name)
		if err != nil {
			t.Fatal(err)
		}
		for _, file := range c.yes {
			if !Supports(r, file) {
				t.Errorf("%s should read %s", name, file)
			}
		}
		for _, file := range c.no {
			if Supports(r, file) {
				t.Errorf("%s should not read %s", name, file)
			}
		}
	}
}

func TestPdfToTextReadsTextLayer(t *testing.T) {
	path := pdftest.WriteTextPDF(t, t.TempDir(), "a.pdf", "Date 04/08/2026")
	part, err := pdfToText{}.Read(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	if part.Kind != core.PART_KIND_PLAIN_TEXT || !strings.Contains(part.Text, "Date 04/08/2026") {
		t.Fatalf("got %+v", part)
	}
}

// A scan has no text layer: failing names the reader that can read it,
// instead of asking the model about an empty document.
func TestPdfToTextRefusesScan(t *testing.T) {
	path := pdftest.WritePlainPDF(t, t.TempDir(), "scan.pdf")
	if _, err := (pdfToText{}).Read(context.Background(), path); err == nil || !strings.Contains(err.Error(), PP_STRUCTUREV3) {
		t.Fatalf("got %v, want a no-text-layer error", err)
	}
}

// fakePaddle puts a paddleocr on PATH that runs body with $in and $out set
// to the input file and the save path.
func fakePaddle(t *testing.T, body string) {
	t.Helper()
	bin := t.TempDir()
	script := "#!/bin/sh\nin=$3; out=$5\n" + body + "\n"
	if err := os.WriteFile(filepath.Join(bin, PADDLEOCR_BIN), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+":/usr/bin:/bin")
}

func TestPPStructureV3JoinsPagesInOrder(t *testing.T) {
	fakePaddle(t, `mkdir -p "$out"; i=0; while [ $i -lt 12 ]; do echo "page-$i." > "$out/input_$i.md"; i=$((i+1)); done; echo '{}' > "$out/input_0_res.json"`)
	path := pdftest.WritePlainPDF(t, t.TempDir(), "my scan.v2.PDF")
	part, err := ppStructureV3{}.Read(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	second, tenth := strings.Index(part.Text, "page-2."), strings.Index(part.Text, "page-10.")
	if second < 0 || tenth < second {
		t.Fatalf("pages missing or out of order:\n%s", part.Text)
	}
}

func TestPPStructureV3Failures(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a.png")
	touch(t, path)
	cases := map[string]string{
		"Image read Error": `echo "Image read Error" >&2; exit 1`,
		"found no text":    `mkdir -p "$out"; : > "$out/input.md"`,
	}
	for want, body := range cases {
		fakePaddle(t, body)
		if _, err := (ppStructureV3{}).Read(context.Background(), path); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("got %v, want %q", err, want)
		}
	}
	t.Setenv("PATH", t.TempDir())
	if _, err := (ppStructureV3{}).Read(context.Background(), path); err == nil || !strings.Contains(err.Error(), "uv tool install") {
		t.Errorf("got %v, want an install hint", err)
	}
}
