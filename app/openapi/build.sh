#!/bin/bash

# openapi 服务多平台镜像构建脚本（不含部署）。
# 构建逻辑统一在 deploy/service-build.sh，本脚本只声明运行基础镜像类型：纯 Go。
# 用法: bash build.sh [环境] [平台...]，默认同时构建 linux/amd64 与 linux/arm64。

set -e

SCRIPT_DIR=$(cd "$(dirname "$0")" && pwd)
export SERVICE_DIR="${SCRIPT_DIR}" BASE_KIND=base
exec bash "${SCRIPT_DIR}/../../deploy/service-build.sh" "$@"
