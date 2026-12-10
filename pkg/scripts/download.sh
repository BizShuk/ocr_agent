#!/usr/bin/env bash
# ocr/scripts/download.sh — 下載模型權重到 host 共用目錄 (~/.cache/ocr/models)。
#
# 用法：
#   ./download.sh                 # 列出所有模型配置與下載就緒狀態
#   ./download.sh ppocr-v4-zh     # 下載簡體中文/英文預設模型
#   ./download.sh ppocr-v3-cht    # 下載繁體中文專用模型
#   ./download.sh all             # 下載所有已啟用之模型
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
OCR_DIR="$(dirname "$SCRIPT_DIR")"
VENV_DIR="$OCR_DIR/tmp/venv-host"

export OCR_MODELS_FILE="${OCR_MODELS_FILE:-$OCR_DIR/config/models.json}"
export OCR_MODELS_DIR="${OCR_MODELS_DIR:-$HOME/.cache/ocr/models}"

# 若有 host venv 則用 venv，否則用系統 python3
PYTHON="python3"
if [[ -x "$VENV_DIR/bin/python" ]]; then
    PYTHON="$VENV_DIR/bin/python"
fi

if [[ $# -eq 0 ]]; then
    exec "$PYTHON" "$OCR_DIR/server.py" list
fi

exec "$PYTHON" "$OCR_DIR/server.py" pull "$@"
