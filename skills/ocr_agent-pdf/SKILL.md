---
name: ocr_agent-pdf
description: Use when removing the open password from PDFs (bank / insurance e-statements) with `ocr_agent pdf` — batch decrypt per configured entity (`ocr_agent pdf run`), one-off folder decrypt with a password, adding an entity or password to ~/.config/ocr_agent, or other qpdf-backed PDF operations (encrypt, compress, linearize, rotate, merge, split, check, info). Triggers on: "解密 PDF", "移除 PDF 密碼", "對帳單解密", "unlock bank statement", "remove pdf password", "ocr_agent pdf", "merge pdf", "split pdf", "rotate pdf", "壓縮 PDF".
metadata:
    source: https://github.com/bizshuk/ocr_agent
---

# ocr_agent pdf

## Overview

`ocr_agent pdf` removes the PDF open password `in place`: same filename, same
folder, original mtime kept. Engine is `qpdf` (external, must be on PATH); no
model is called. Re-running is idempotent: unencrypted files are skipped.

Prerequisites: `brew install qpdf`, then `npm run install && npm run run:setup`
inside ~/projects/tools/ocr_agent (go install + seeds
`~/.config/ocr_agent/{settings.json,.env}`).
`qpdf: not found` → every file fails; install qpdf first.

## Entity Batch Decrypt

`pdf.entities` in `~/.config/ocr_agent/settings.json` holds one entry per institution:

| Field | Meaning |
| --- | --- |
| `name` | Entity id, selected by `pdf run -e <name>` |
| `root_dir` | Folder (supports `~`), not recursive |
| `filename` | Glob, default `*.pdf`; split one folder into several entities when passwords differ |
| `password_env` | Env var name that holds the password (e.g. `PDF_TW_ID`) |

Passwords live in `~/.config/ocr_agent/.env` (or OS env), never in settings.json.

```bash
ocr_agent config --file .env --update PDF_TW_ID=<id>   # set a password
ocr_agent pdf run --dry-run            # list encrypted files per entity
ocr_agent pdf run                      # decrypt all entities
ocr_agent pdf run -e <name>            # one entity
```

- An entity whose password env is unset only lists files; it is not a failure.
- Any decrypt failure (wrong password, corrupt file) → exit code 1, original untouched.
- `ocr_agent config` with no flags prints merged keys and the file each came from.

## Manual Decrypt

```bash
ocr_agent pdf decrypt -d <dir> -p <password> [-f "*_Estatement_*.pdf"] [--dry-run]
```

## Other PDF Operations

In-place (keeps mtime and permissions): `encrypt`, `compress`, `linearize`, `rotate`.
Producing new files: `merge`, `split`.

```bash
ocr_agent pdf encrypt a.pdf -p <pw> [--owner-password <pw>] [--bits 256]
ocr_agent pdf compress a.pdf b.pdf
ocr_agent pdf linearize a.pdf
ocr_agent pdf rotate a.pdf --spec +90          # +90, -90, 180:1-3
ocr_agent pdf merge a.pdf b.pdf -o merged.pdf
ocr_agent pdf split merged.pdf -o "part-%d.pdf" -n 1
ocr_agent pdf check a.pdf
ocr_agent pdf info a.pdf [--json]
```

## Scheduling

The daily job is `UnlockPDF Bank Statement - Daily` in
`~/projects/default/ecosystem.config.js` (pm2, `ocr_agent pdf run`, `optional: true`).
Inspect runs with the `pm2` skill.

## Common Mistakes

- Passing a password on the command line in shared logs: prefer `.env` + `pdf run`.
- Expecting recursion: only the top level of `root_dir` / `--dir` is scanned.
- Running in-place ops without a backup when the original must be kept.
