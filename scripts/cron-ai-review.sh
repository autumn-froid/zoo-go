#!/usr/bin/env bash
# 定时/按需使用智谱免费 AI（glm-4-flash 文本 / glm-4v-flash 视觉）审核「毛孩子时光册」待审图文
# Crontab 示例（每 2 分钟巡检一次）：
#   */2 * * * * /Users/wangyusong/goworkspace/go/src/zoo-go/scripts/cron-ai-review.sh >> /tmp/zoo-ai-review.log 2>&1

set -euo pipefail
ROOT_DIR="$(cd "$(dirname "$0")/.." && pwd)"
cd "$ROOT_DIR"

if [ -f ".env.local" ]; then
  set -a
  source ".env.local"
  set +a
elif [ -f ".env" ]; then
  set -a
  source ".env"
  set +a
fi

if [ -x "./zoo-job-ai-review" ]; then
  exec ./zoo-job-ai-review "$@"
else
  exec env GOTOOLCHAIN=auto go run ./cmd/job-ai-review "$@"
fi
