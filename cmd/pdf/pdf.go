// Package pdf holds the `ocr_agent pdf` command group: removing PDF open
// passwords per configured entity and other qpdf-backed PDF operations.
package pdf

import "github.com/spf13/cobra"

// PdfCmd groups the qpdf-backed PDF subcommands.
var PdfCmd = &cobra.Command{
	Use:   "pdf",
	Short: "Remove PDF open passwords in place and run other qpdf operations",
}

func init() {
	PdfCmd.AddCommand(
		RunCmd,
		DecryptCmd,
		EncryptCmd,
		CompressCmd,
		LinearizeCmd,
		RotateCmd,
		MergeCmd,
		SplitCmd,
		CheckCmd,
		InfoCmd,
	)
}
