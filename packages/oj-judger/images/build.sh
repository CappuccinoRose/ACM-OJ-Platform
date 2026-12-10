#!/usr/bin/env sh
# 构建五个判题镜像并输出按摘要锁定的环境变量。
# 用法：sh packages/oj-judger/images/build.sh [tag]
set -eu

root=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
tag=${1:-m3}
out="$root/digests.env"
: > "$out"

for language in c cpp java python go; do
  image="oj-judge-$language:$tag"
  docker build --pull -t "$image" "$root/$language"
  # Docker 的 Image ID 就是 sha256:<config-id>。本地按 image ID 引用可精确锁定，
  # 不会命中可变标签；生产发布时应换成仓库 manifest 摘要 repo@sha256:<manifest>。
  digest=$(docker image inspect --format '{{.Id}}' "$image")
  variable="JUDGE_IMAGE_$(echo "$language" | tr '[:lower:]' '[:upper:]')"
  printf '%s=%s\n' "$variable" "$digest" >> "$out"
done

cat "$out"
