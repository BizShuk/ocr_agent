#!/usr/bin/env bash
# ocr/scripts/serve-host.sh — 在 host 直接跑 OCR server（不進 docker）。
#
# 用法：
#   ./serve-host.sh                       # 首次自動建立 venv 安裝依賴，監聽 :8324
#   PORT=8766 ./serve-host.sh             # 換埠
#   OCR_DEFAULT_MODEL=ppocr-v3-cht ./serve-host.sh # 預設切換為繁體中文
#
# 與容器版共用 ~/.cache/ocr/models，模型權重只需下載一次，切換啟動方式不必重抓。
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
OCR_DIR="$(dirname "$SCRIPT_DIR")"
VENV_DIR="$OCR_DIR/tmp/venv-host"

PORT="${PORT:-8324}"
export OCR_MODELS_FILE="${OCR_MODELS_FILE:-$OCR_DIR/config/models.json}"
export OCR_MODELS_DIR="${OCR_MODELS_DIR:-$HOME/.cache/ocr/models}"
export OCR_DEFAULT_MODEL="${OCR_DEFAULT_MODEL:-ppocr-v4-zh}"
export OCR_DEVICE="${OCR_DEVICE:-cpu}"

PYTHON=""
for p in python3.11 python3.12 python3.13 python3; do
    if command -v "$p" >/dev/null; then
        PYTHON="$p"
        break
    fi
done
[[ -n "$PYTHON" ]] || { echo "ERROR: need python3" >&2; exit 1; }

if [[ ! -x "$VENV_DIR/bin/python" ]]; then
    echo "==> Creating venv at $VENV_DIR ($($PYTHON --version))"
    "$PYTHON" -m venv "$VENV_DIR"
    "$VENV_DIR/bin/pip" install --quiet --upgrade pip
fi

# 冪等：核心套件已安裝就跳過
if ! "$VENV_DIR/bin/python" -c "import rapidocr_onnxruntime, fastapi, uvicorn" 2>/dev/null; then
    echo "==> Installing ocr stack into venv (first run takes a moment)"
    "$VENV_DIR/bin/pip" install --no-cache-dir \
        rapidocr_onnxruntime \
        fastapi "uvicorn[standard]" \
        python-multipart pillow
fi

echo "==> Starting OCR server on :$PORT (device=$OCR_DEVICE, models=$OCR_MODELS_DIR)"
exec "$VENV_DIR/bin/python" "$OCR_DIR/server.py" serve --host "${OCR_HOST:-0.0.0.0}" --port "$PORT"
