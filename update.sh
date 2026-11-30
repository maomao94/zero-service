#!/usr/bin/env bash
# 批量更新 zero-service 的 Go 依赖到最新可用版本。
#
# 通过 depu 列出可更新的直接依赖，逐个 go get 后再执行 go mod tidy。
# 建议在独立 worktree 中执行，避免污染主工作区。
#
# 用法:
#   ./update.sh              更新依赖并整理 go.mod
#   ./update.sh --dry-run    只列出可更新依赖，不修改文件
#   ./update.sh --no-tidy    更新依赖后跳过 go mod tidy
#   ./update.sh --vet        更新完成后额外执行 go vet ./...
#   ./update.sh --help       显示帮助
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
cd "$ROOT_DIR"

DRY_RUN=0
RUN_TIDY=1
RUN_VET=0

usage() {
    sed -n '2,12p' "${BASH_SOURCE[0]}" | sed -E 's/^# ?//'
}

for arg in "$@"; do
    case "$arg" in
        -n|--dry-run) DRY_RUN=1 ;;
        --no-tidy) RUN_TIDY=0 ;;
        --vet) RUN_VET=1 ;;
        -h|--help) usage; exit 0 ;;
        *)
            echo "未知参数: $arg" >&2
            usage >&2
            exit 2
            ;;
    esac
done

for cmd in go depu; do
    if ! command -v "$cmd" >/dev/null 2>&1; then
        echo "缺少命令: $cmd" >&2
        exit 1
    fi
done

if [[ ! -f go.mod ]]; then
    echo "当前目录不是 Go module: $ROOT_DIR" >&2
    exit 1
fi

echo "==> 使用 depu 检查可更新依赖"
depu_output="$(depu | sed -E $'s/\x1B\\[[0-9;]*[mK]//g')" || {
    echo "depu 执行失败" >&2
    exit 1
}

# depu 输出为定宽表格: PACKAGE | CURRENT | LATEST | GOVERSION
# 跳过表头和分隔线，提取 包名<TAB>当前版本<TAB>最新版本。
updates="$(
    printf '%s\n' "$depu_output" | awk -F'|' '
        /^[[:space:]]*$/ { next }
        /PACKAGE[[:space:]]*\|/ { next }
        /^[-+]+$/ { next }
        {
            pkg = $1
            current = $2
            latest = $3
            gsub(/^[[:space:]]+|[[:space:]]+$/, "", pkg)
            gsub(/^[[:space:]]+|[[:space:]]+$/, "", current)
            gsub(/^[[:space:]]+|[[:space:]]+$/, "", latest)
            if (pkg != "" && latest != "") {
                printf "%s\t%s\t%s\n", pkg, current, latest
            }
        }
    '
)"

if [[ -z "$updates" ]]; then
    echo "没有可更新的依赖。"
    exit 0
fi

echo "发现以下可更新依赖:"
while IFS=$'\t' read -r pkg current latest; do
    printf '  %-55s %-24s -> %s\n' "$pkg" "$current" "$latest"
done <<<"$updates"
echo

if ((DRY_RUN)); then
    echo "dry-run 模式，未修改任何文件。"
    exit 0
fi

# go.mod 中 replace 的模块版本由仓库有意固定，不纳入自动更新。
replaced_paths="$(
    awk '/^[[:space:]]*replace[[:space:]]/ { print $2 }' go.mod | sort -u
)"

failed=0
while IFS=$'\t' read -r pkg current latest; do
    if [[ -n "$replaced_paths" ]] && grep -Fqx "$pkg" <<<"$replaced_paths"; then
        echo "跳过 replace 模块: $pkg"
        continue
    fi

    echo "==> go get $pkg@$latest"
    if ! go get "$pkg@$latest"; then
        echo "更新失败: $pkg（$current -> $latest），继续处理其余依赖" >&2
        failed=1
    fi
done <<<"$updates"

if ((RUN_TIDY)); then
    echo "==> go mod tidy"
    go mod tidy
fi

if ((RUN_VET)); then
    echo "==> go vet ./..."
    go vet ./...
fi

echo
echo "==> 变更概览"
git diff --stat -- go.mod go.sum || true

if ((failed)); then
    echo "部分依赖更新失败，请检查上方日志。" >&2
    exit 1
fi

echo "依赖更新完成。"
