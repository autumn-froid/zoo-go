# pet-feeding-app

上门喂宠小程序（Taro + React + TypeScript），支持微信小程序与 H5。

> 主人发布上门喂宠任务和价格上限，经实名、学籍审核的成年学生在服务范围内报价或响应一口价任务；主人选择服务者并支付，学生按标准流程上门履约，平台负责撮合、证据留存、售后与合规结算。

从 `zoo-go` 单体仓经 `git subtree split --prefix pet-feeding-app` 拆分而来，保留 `pet-feeding-app/` 相关历史，可作为独立仓库开发。

## 要求

- Node.js LTS (>= 18)
- npm >= 9

## 快速开始

```bash
npm ci
npm run dev:weapp   # 微信小程序（watch）
npm run dev:h5      # H5（watch）
```

构建：

```bash
npm run build:weapp
npm run build:h5
```

质量门禁（本地与 CI 跑同一组命令）：

```bash
npm run lint
npm run typecheck
npm run format:check
npm run test:e2e
```

提交信息遵循 [Conventional Commits](https://www.conventionalcommits.org/)，
由 commitlint 在 `commit-msg` hook 与 CI（`commitlint` workflow）中校验，例如：

```bash
git commit -m "feat: 支持订单评价"
```

## CI

- `ci` workflow：`lint / format / typecheck` → `build weapp + h5`（产物上传为 artifact）→ `playwright` 端到端
- `commitlint` workflow：校验 PR 中的每条提交信息

## 目录

- `src/` Taro 应用入口与页面（`app.ts`、`app.config.ts`、`pages/`）
- `config/` Taro 编译配置（`dev.ts`、`prod.ts`、`index.ts`）
- `types/` 全局类型声明
- `e2e/` Playwright 端到端用例（`playwright.config.ts` 的 `testDir`）
- `.github/workflows/` CI（`ci`：lint/format/typecheck + 构建 + Playwright；`commitlint`：提交信息规范）

## 小程序配置

`project.config.json` 使用 `touristappid` 占位，正式发布前请填入自己的 `appid`，并按需提供 `project.private.config.json`（已在 `.gitignore` 中忽略，不会提交）。

## 环境变量

- `.env.development` / `.env.production` / `.env.test` 为示例占位
- 本地敏感配置请使用 `.env.local` 或 `*.local`（已忽略），不要提交密钥
