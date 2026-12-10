#!/usr/bin/env bash
# clean:model — 刪除`單一元件自身`的 model 權重 (model weights)。
#
# 用法：
#   ./scripts/clean-model.sh                      # 刪 ocr catalog 列出的權重
#   DRY_RUN=1 ./scripts/clean-model.sh            # 只列出要刪什麼，不動手
#
# 權重不放在元件目錄裡，而是散在共用快取：
#   HuggingFace   ~/.cache/huggingface/hub/models--<org>--<name>
#   ModelScope    ~/.cache/modelscope/hub/models/<org>/<name>
#   CT2           ~/.cache/ct2/models/<name>
#   容器內快取     docker named volume inf_<component>_models
# funasr 與 mlx 共用 HF 快取、funasr 與 funaudio 共用 ModelScope 快取，
# 所以`不能`整個 rm 掉快取根目錄——只能刪該元件 config/models.json 列到的 model id。
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
DRY_RUN="${DRY_RUN:-}"

HF_HUB="${HF_HOME:-$HOME/.cache/huggingface}/hub"
MS_HUB="$HOME/.cache/modelscope/hub/models"
CT2_MODELS_DIR="${CT2_MODELS_DIR:-$HOME/.cache/ct2/models}"
OCR_MODELS_DIR="${OCR_MODELS_DIR:-$HOME/.cache/ocr/models}"

usage() {
    echo "用法：$0" >&2
    exit 2
}

# config/models.json → 每行一個 model id（含 aligner，含 enabled:false 的項目：
# 停用不代表沒下載過，清理要把整個 catalog 都掃到）
read_model_ids() {
    python3 - "$1" <<'PY'
import json, sys

with open(sys.argv[1], encoding="utf-8") as f:
    data = json.load(f)

ids = []
aligner = data.get("aligner", {}).get("model")
if aligner:
    ids.append(aligner)
for entry in data.get("models", {}).values():
    # funasr/mlx 走 config.model；funaudio 走 model_dir；ct2 走 repo
    config = entry.get("config", {})
    value = entry.get("model_dir") or entry.get("repo") or config.get("model")
    if value:
        ids.append(value)
    # funasr 的 entry 還會掛 VAD/標點/語者模型，它們同樣佔快取
    ids += [config[k] for k in ("vad_model", "punc_model", "spk_model") if config.get(k)]
print("\n".join(dict.fromkeys(ids)))
PY
}

remove_path() {
    local path="$1"
    [[ -e "$path" ]] || return 0
    if [[ -n "$DRY_RUN" ]]; then
        echo "    would remove  $path"
    else
        rm -rf "$path"
        echo "    removed  $path"
    fi
}

remove_volume() {
    local volume="$1"
    # daemon 連不上時要說出來：靜默跳過會讓人以為容器端的權重也清掉了
    if ! docker volume ls >/dev/null 2>&1; then
        echo "    skipped  volume ${volume} (docker daemon 連不上，容器端權重未清)"
        return 0
    fi
    docker volume inspect "$volume" >/dev/null 2>&1 || return 0
    if [[ -n "$DRY_RUN" ]]; then
        echo "    would remove  volume $volume"
    else
        docker volume rm -f "$volume" >/dev/null
        echo "    removed  volume $volume"
    fi
}

# model id 可能落在 HF 或 ModelScope 快取；兩邊都試，存在就刪，
# 不靠 models.json 的 hub 欄位判斷（ct2 的 repo 就沒有那個欄位）。
remove_model_id() {
    local id="$1"
    if [[ "$id" != */* ]]; then
        # funasr 的內建別名 (paraformer-zh / fsmn-vad / ct-punc)：
        # 由 funasr runtime 自行解析成 iic/speech_* 目錄，無法從設定推回路徑。
        echo "    skipped  ${id} (runtime 別名，無法對應快取目錄)"
        return 0
    fi
    remove_path "$HF_HUB/models--${id//\//--}"
    remove_path "$MS_HUB/$id"
}

main() {
    [[ $# -eq 0 ]] || usage
    local component="ocr"
    local models_file="$ROOT/pkg/config/models.json"
    [[ -f "$models_file" ]] || { echo "找不到 $models_file" >&2; exit 1; }

    echo "==> clean:model $component"
    while IFS= read -r id; do
        [[ -n "$id" ]] || continue
        case "$component" in
            ct2) remove_path "$CT2_MODELS_DIR/$id" ;;
            ocr) remove_path "$OCR_MODELS_DIR/$id" ;;
            *)   remove_model_id "$id" ;;
        esac
    done < <(read_model_ids "$models_file")

    # ct2 / ocr 的 catalog key 才是目錄名（repo/files 只是來源），額外掃一輪
    if [[ "$component" == "ct2" || "$component" == "ocr" ]]; then
        local base_dir="$CT2_MODELS_DIR"
        [[ "$component" == "ocr" ]] && base_dir="$OCR_MODELS_DIR"
        while IFS= read -r name; do
            [[ -n "$name" ]] || continue
            remove_path "$base_dir/$name"
        done < <(python3 -c 'import json,sys; print("\n".join(json.load(open(sys.argv[1], encoding="utf-8")).get("models", {})))' "$models_file")
    fi

    case "$component" in
        funasr)   remove_volume inf_funasr_models ;;
        funaudio) remove_volume inf_funaudio_models ;;
    esac

    echo "==> done: $component"
}

main "$@"
