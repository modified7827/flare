#!/usr/bin/env sh
# Flare 一键安装（Linux）
#
# 用法：
#   ./install.sh                          # 只构建镜像 flare:latest
#   ./install.sh /opt/flare               # 构建镜像 + 创建/替换容器，数据目录挂到 /app
#   ./install.sh --compose /path/compose目录 # 构建镜像 + 在该目录 docker compose up -d
#
# 可选环境变量：IMAGE_NAME（默认 flare）、CONTAINER_NAME（默认 flare）、PORT（默认 5005，映射到容器内 5005）
# SKIP_BUILD=1 时跳过镜像构建，直接使用已存在的 ${IMAGE_NAME}:latest
# 免登录模式默认开启（FLARE_DISABLE_LOGIN=1）；如需账号密码：DISABLE_LOGIN=0 ./install.sh ...

set -e
cd "$(dirname "$0")"

IMAGE_NAME="${IMAGE_NAME:-flare}"
CONTAINER_NAME="${CONTAINER_NAME:-flare}"
PORT="${PORT:-5005}"
TARGET="${1:-}"

if [ "${SKIP_BUILD:-0}" = "1" ]; then
  echo "==> 跳过镜像构建（SKIP_BUILD=1），使用现有镜像 ${IMAGE_NAME}:latest"
else
  echo "==> 构建镜像 ${IMAGE_NAME}:latest"
  docker build -t "${IMAGE_NAME}:latest" .
fi

case "$TARGET" in
  "") ;;
  --compose)
    echo "==> 重建容器（compose 目录：$2）"
    cd "$2" && docker compose up -d --force-recreate
    exit 0
    ;;
  *)
    DATA_DIR="$TARGET"
    echo "==> 替换容器 ${CONTAINER_NAME}（数据目录：${DATA_DIR}）"
    docker rm -f "$CONTAINER_NAME" 2>/dev/null || true
    docker run -d --name "${CONTAINER_NAME}" --restart unless-stopped \
      -p "${PORT}:5005" -v "${DATA_DIR}:/app" \
      -e "FLARE_DISABLE_LOGIN=${DISABLE_LOGIN:-1}" \
      "${IMAGE_NAME}:latest"
    docker ps --filter "name=${CONTAINER_NAME}" --format "table {{.Names}}\t{{.Image}}\t{{.Status}}"
    ;;
esac

echo ""
echo "完成。手动启动参考："
echo "  docker run -d --name ${CONTAINER_NAME} -p ${PORT}:5005 -v /opt/flare:/app -e FLARE_DISABLE_LOGIN=1 ${IMAGE_NAME}:latest"
