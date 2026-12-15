package pdf

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
)

// EncryptInPlace 以指定密碼加密 path 並就地覆寫, 保留原本的修改時間與權限.
func EncryptInPlace(ctx context.Context, path, userPassword, ownerPassword string, bits int) error {
	if bits == 0 {
		bits = 256
	}
	if ownerPassword == "" {
		ownerPassword = userPassword
	}
	return transformInPlace(ctx, path, "", func(tmpPath string) []string {
		return []string{"--encrypt", userPassword, ownerPassword, strconv.Itoa(bits), "--", path, tmpPath}
	})
}

// CompressInPlace 重新壓縮 PDF 串流與物件並就地覆寫, 保留原本的修改時間與權限.
func CompressInPlace(ctx context.Context, path string) error {
	return transformInPlace(ctx, path, "", func(tmpPath string) []string {
		return []string{"--stream-data=compress", "--recompress-flate", "--object-streams=generate", "--", path, tmpPath}
	})
}

// LinearizeInPlace 將 PDF 線性化 (Web 最佳化) 並就地覆寫, 保留原本的修改時間與權限.
func LinearizeInPlace(ctx context.Context, path string) error {
	return transformInPlace(ctx, path, "", func(tmpPath string) []string {
		return []string{"--linearize", "--", path, tmpPath}
	})
}

// RotateInPlace 依 spec (例如 "+90", "180:1-3") 旋轉頁面並就地覆寫, 保留原本的修改時間與權限.
func RotateInPlace(ctx context.Context, path, spec string) error {
	return transformInPlace(ctx, path, "", func(tmpPath string) []string {
		return []string{"--rotate=" + spec, "--", path, tmpPath}
	})
}

// Merge 將多個 inputs PDF 合併為 output.
func Merge(ctx context.Context, output string, inputs []string) error {
	if len(inputs) == 0 {
		return errors.New("at least one input PDF is required")
	}
	args := make([]string, 0, len(inputs)+4)
	args = append(args, "--empty", "--pages")
	args = append(args, inputs...)
	args = append(args, "--", output)
	return runQPDFWrite(ctx, "merge", "", args...)
}

// Split 將 input 依每檔 pagesPerFile 頁拆分為多個檔案, 寫入 outputPattern.
func Split(ctx context.Context, input, outputPattern string, pagesPerFile int) error {
	if pagesPerFile <= 0 {
		pagesPerFile = 1
	}
	if outputPattern == "" {
		ext := filepath.Ext(input)
		stem := strings.TrimSuffix(input, ext)
		if ext == "" {
			ext = ".pdf"
		}
		outputPattern = stem + "-%d" + ext
	}
	return runQPDFWrite(ctx, "split", "", "--split-pages="+strconv.Itoa(pagesPerFile), "--", input, outputPattern)
}

// Check 檢查 PDF 結構完整性並回傳 qpdf 輸出訊息.
func Check(ctx context.Context, path string) (string, error) {
	if _, err := os.Stat(path); err != nil {
		return "", err
	}
	code, stdout, stderr, err := runQPDFOutput(ctx, "", "--check", "--", path)
	if err != nil {
		return "", err
	}
	out := joinOutput(stdout, stderr)
	if code == EXIT_OK || code == EXIT_WARNINGS {
		return out, nil
	}
	return out, fmt.Errorf("qpdf --check %s: exit %d: %s", path, code, out)
}

// Info 回傳 PDF 資訊 (頁數與加密狀態, 或完整 JSON).
func Info(ctx context.Context, path string, asJSON bool) (string, error) {
	if _, err := os.Stat(path); err != nil {
		return "", err
	}
	if asJSON {
		code, stdout, stderr, err := runQPDFOutput(ctx, "", "--json", "--", path)
		if err != nil {
			return "", err
		}
		if code != EXIT_OK && code != EXIT_WARNINGS {
			return "", fmt.Errorf("qpdf --json %s: exit %d: %s", path, code, stderr)
		}
		return stdout, nil
	}
	code, npages, stderr, err := runQPDFOutput(ctx, "", "--show-npages", "--", path)
	if err != nil {
		return "", err
	}
	if code != EXIT_OK && code != EXIT_WARNINGS {
		return "", fmt.Errorf("qpdf --show-npages %s: exit %d: %s", path, code, stderr)
	}
	_, encOut, _, err := runQPDFOutput(ctx, "", "--show-encryption", "--", path)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("Pages: %s\n%s", strings.TrimSpace(npages), strings.TrimSpace(encOut)), nil
}

func transformInPlace(ctx context.Context, path, stdin string, buildArgs func(tmpPath string) []string) error {
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".ocr_agent-*.pdf")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	tmp.Close()
	defer os.Remove(tmpPath)

	if err := runQPDFWrite(ctx, "transform", stdin, buildArgs(tmpPath)...); err != nil {
		return err
	}
	if err := os.Chmod(tmpPath, info.Mode().Perm()); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, path); err != nil {
		return err
	}
	return os.Chtimes(path, info.ModTime(), info.ModTime())
}

func runQPDFWrite(ctx context.Context, op, stdin string, args ...string) error {
	code, stderr, err := runQPDF(ctx, stdin, args...)
	if err != nil {
		return err
	}
	switch code {
	case EXIT_OK:
		return nil
	case EXIT_WARNINGS:
		slog.Warn("qpdf completed with warnings", "op", op, "exit_code", code, "stderr", stderr)
		return nil
	default:
		return fmt.Errorf("qpdf %s: exit %d: %s", op, code, stderr)
	}
}

func runQPDFOutput(ctx context.Context, stdin string, args ...string) (int, string, string, error) {
	cmd := exec.CommandContext(ctx, QPDF_BIN, args...)
	cmd.Stdin = strings.NewReader(stdin)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	var exitErr *exec.ExitError
	if err != nil && !errors.As(err, &exitErr) {
		return 0, "", "", fmt.Errorf("run %s (brew install qpdf): %w", QPDF_BIN, err)
	}
	return cmd.ProcessState.ExitCode(), strings.TrimSpace(stdout.String()), strings.TrimSpace(stderr.String()), nil
}

func joinOutput(stdout, stderr string) string {
	switch {
	case stdout != "" && stderr != "":
		return stdout + "\n" + stderr
	case stdout != "":
		return stdout
	default:
		return stderr
	}
}
