package pdf_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	. "github.com/bizshuk/ocr_agent/svc/pdf"
	"github.com/bizshuk/ocr_agent/svc/pdf/pdftest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestEncryptAndDecryptInPlace(t *testing.T) {
	dir := t.TempDir()
	path := pdftest.WritePlainPDF(t, dir, "a.pdf")
	mtime := time.Date(2026, 2, 3, 4, 5, 6, 0, time.UTC)
	require.NoError(t, os.Chtimes(path, mtime, mtime))

	require.NoError(t, EncryptInPlace(context.Background(), path, "secret", "", 256))

	enc, err := IsEncrypted(path)
	require.NoError(t, err)
	assert.True(t, enc)

	info, err := os.Stat(path)
	require.NoError(t, err)
	assert.True(t, info.ModTime().Equal(mtime), "mtime kept")

	require.NoError(t, DecryptInPlace(context.Background(), path, "secret"))
	enc, err = IsEncrypted(path)
	require.NoError(t, err)
	assert.False(t, enc)
}

func TestCompressLinearizeRotateInPlace(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	path := pdftest.WritePlainPDF(t, dir, "a.pdf")
	mtime := time.Date(2026, 3, 4, 5, 6, 7, 0, time.UTC)
	require.NoError(t, os.Chtimes(path, mtime, mtime))

	require.NoError(t, CompressInPlace(ctx, path))
	require.NoError(t, LinearizeInPlace(ctx, path))
	require.NoError(t, RotateInPlace(ctx, path, "+90"))

	info, err := os.Stat(path)
	require.NoError(t, err)
	assert.True(t, info.ModTime().Equal(mtime), "mtime kept")

	out, err := Check(ctx, path)
	require.NoError(t, err)
	assert.NotEmpty(t, out)
}

func TestMergeAndSplit(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	a := pdftest.WritePlainPDF(t, dir, "a.pdf")
	b := pdftest.WritePlainPDF(t, dir, "b.pdf")
	merged := filepath.Join(dir, "merged.pdf")

	require.NoError(t, Merge(ctx, merged, []string{a, b}))

	infoOut, err := Info(ctx, merged, false)
	require.NoError(t, err)
	assert.Contains(t, infoOut, "Pages: 2")

	jsonOut, err := Info(ctx, merged, true)
	require.NoError(t, err)
	assert.Contains(t, jsonOut, `"qpdf"`)

	require.NoError(t, Split(ctx, merged, filepath.Join(dir, "part-%d.pdf"), 1))
	_, err = os.Stat(filepath.Join(dir, "part-1.pdf"))
	assert.NoError(t, err)
	_, err = os.Stat(filepath.Join(dir, "part-2.pdf"))
	assert.NoError(t, err)
}
