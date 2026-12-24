// Package cmd holds the cobra commands. They parse flags, resolve the
// task config and print; every filing decision lives in svc/.
package cmd

import (
	"context"

	gosdkcmd "github.com/bizshuk/gosdk/v2/cmd"
	cmdinternal "github.com/bizshuk/ocr_agent/cmd/internal"
	"github.com/bizshuk/ocr_agent/cmd/pdf"
	"github.com/spf13/cobra"
)

// APP_NAME anchors the gosdk config directory: ~/.config/ocr_agent.
const APP_NAME = cmdinternal.APP_NAME

// RootCmd is the ocr_agent command tree.
var RootCmd = &cobra.Command{
	Use:   APP_NAME,
	Short: "Vision-model OCR agent that classifies and archives document images",
	Long: `ocr_agent reads document images, asks a vision model what they are,
and files them. Configuration is a tasks[] list: each task has a name, a
description, a type (classify or date — one subcommand each), a reader (vision,
pdftotext or pp-structurev3), a provider and model, a timeout, a source folder, and the targets the model may choose from.

The pdf subcommand group removes PDF open passwords in place per configured
entity (pdf.entities) and wraps other qpdf operations.

Configuration is read from ./settings.json, ./.env and ~/.config/ocr_agent/.
Provider credentials such as MINIMAX_API_KEY and PDF passwords such as
PDF_TW_ID come from .env or the environment.`,
	SilenceUsage:  true,
	SilenceErrors: true,
}

func init() {
	RootCmd.AddCommand(
		gosdkcmd.ConfigCmd,
		ClassifyCmd,
		DateCmd,
		RunCmd,
		pdf.PdfCmd,
	)
}

// ExecuteContext runs the command tree with ctx.
func ExecuteContext(ctx context.Context) error {
	return RootCmd.ExecuteContext(ctx)
}
