package pdf

import (
	"fmt"

	svcpdf "github.com/bizshuk/ocr_agent/svc/pdf"
	"github.com/spf13/cobra"
)

var (
	encryptPassword      string
	encryptOwnerPassword string
	encryptBits          int

	rotateSpec string

	mergeOutput string

	splitOutput string
	splitPages  int

	infoJSON bool
)

// EncryptCmd 就地加密 PDF 並保留修改時間.
var EncryptCmd = &cobra.Command{
	Use:   "encrypt <file>...",
	Short: "Encrypt PDF files in place",
	Args:  cobra.MinimumNArgs(1),
	RunE: func(c *cobra.Command, args []string) error {
		for _, path := range args {
			if err := svcpdf.EncryptInPlace(c.Context(), path, encryptPassword, encryptOwnerPassword, encryptBits); err != nil {
				return err
			}
			fmt.Println("encrypted:", path)
		}
		return nil
	},
}

// CompressCmd 就地重新壓縮 PDF 並保留修改時間.
var CompressCmd = &cobra.Command{
	Use:   "compress <file>...",
	Short: "Recompress PDF streams and objects in place",
	Args:  cobra.MinimumNArgs(1),
	RunE: func(c *cobra.Command, args []string) error {
		for _, path := range args {
			if err := svcpdf.CompressInPlace(c.Context(), path); err != nil {
				return err
			}
			fmt.Println("compressed:", path)
		}
		return nil
	},
}

// LinearizeCmd 就地線性化 PDF (Web 最佳化) 並保留修改時間.
var LinearizeCmd = &cobra.Command{
	Use:   "linearize <file>...",
	Short: "Linearize (web-optimize) PDF files in place",
	Args:  cobra.MinimumNArgs(1),
	RunE: func(c *cobra.Command, args []string) error {
		for _, path := range args {
			if err := svcpdf.LinearizeInPlace(c.Context(), path); err != nil {
				return err
			}
			fmt.Println("linearized:", path)
		}
		return nil
	},
}

// RotateCmd 就地旋轉 PDF 頁面並保留修改時間.
var RotateCmd = &cobra.Command{
	Use:   "rotate <file>...",
	Short: "Rotate PDF pages in place (e.g. --spec +90 or --spec 180:1-3)",
	Args:  cobra.MinimumNArgs(1),
	RunE: func(c *cobra.Command, args []string) error {
		for _, path := range args {
			if err := svcpdf.RotateInPlace(c.Context(), path, rotateSpec); err != nil {
				return err
			}
			fmt.Println("rotated:", path)
		}
		return nil
	},
}

// MergeCmd 將多個 PDF 合併為單一輸出檔.
var MergeCmd = &cobra.Command{
	Use:   "merge <input>...",
	Short: "Merge multiple PDF files into one output file",
	Args:  cobra.MinimumNArgs(1),
	RunE: func(c *cobra.Command, args []string) error {
		if err := svcpdf.Merge(c.Context(), mergeOutput, args); err != nil {
			return err
		}
		fmt.Println("merged:", mergeOutput)
		return nil
	},
}

// SplitCmd 將 PDF 依頁數拆分為多個檔案.
var SplitCmd = &cobra.Command{
	Use:   "split <input>",
	Short: "Split a PDF file into multiple files",
	Args:  cobra.ExactArgs(1),
	RunE: func(c *cobra.Command, args []string) error {
		return svcpdf.Split(c.Context(), args[0], splitOutput, splitPages)
	},
}

// CheckCmd 檢查 PDF 結構完整性.
var CheckCmd = &cobra.Command{
	Use:   "check <file>...",
	Short: "Check PDF structure integrity",
	Args:  cobra.MinimumNArgs(1),
	RunE: func(c *cobra.Command, args []string) error {
		for _, path := range args {
			out, err := svcpdf.Check(c.Context(), path)
			if out != "" {
				fmt.Println(out)
			}
			if err != nil {
				return err
			}
		}
		return nil
	},
}

// InfoCmd 顯示 PDF 頁數與加密資訊 (或 JSON).
var InfoCmd = &cobra.Command{
	Use:   "info <file>",
	Short: "Show PDF page count, encryption status, or JSON metadata",
	Args:  cobra.ExactArgs(1),
	RunE: func(c *cobra.Command, args []string) error {
		out, err := svcpdf.Info(c.Context(), args[0], infoJSON)
		if err != nil {
			return err
		}
		fmt.Println(out)
		return nil
	},
}

func init() {
	EncryptCmd.Flags().StringVarP(&encryptPassword, "password", "p", "", "user open password (required)")
	EncryptCmd.Flags().StringVar(&encryptOwnerPassword, "owner-password", "", "owner password (defaults to user password)")
	EncryptCmd.Flags().IntVar(&encryptBits, "bits", 256, "encryption key length (40, 128, or 256)")
	_ = EncryptCmd.MarkFlagRequired("password")

	RotateCmd.Flags().StringVarP(&rotateSpec, "spec", "s", "+90", "qpdf rotate spec (e.g. +90, -90, 180:1-3)")

	MergeCmd.Flags().StringVarP(&mergeOutput, "output", "o", "", "output PDF file path (required)")
	_ = MergeCmd.MarkFlagRequired("output")

	SplitCmd.Flags().StringVarP(&splitOutput, "output", "o", "", "output pattern (default: <stem>-%d.pdf)")
	SplitCmd.Flags().IntVarP(&splitPages, "pages", "n", 1, "pages per output file")

	InfoCmd.Flags().BoolVar(&infoJSON, "json", false, "output full qpdf JSON")
}
