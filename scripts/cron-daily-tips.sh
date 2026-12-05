#!/usr/bin/env bash
# 每天早上 05:00 定时刷新全站毛孩子今日天气照护贴士（智谱免费模型 glm-4-flash）
# Crontab 示例：
#   0 5 * * * /Users/wangyusong/goworkspace/go/src/zoo-go/scripts/cron-daily-tips.sh >> /tmp/zoo-daily-tips.log 2>&1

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

if [ -x "./zoo-job-daily-tips" ]; then
  exec ./zoo-job-daily-tips "$@"
else
  exec env GOTOOLCHAIN=auto go run ./cmd/job-daily-tips "$@"
fi
