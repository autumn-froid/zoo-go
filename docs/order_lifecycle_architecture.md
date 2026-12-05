# 毛孩子上门照护 · 下单到服务完成与提现结算全链路流程图（V2 完整版）

![毛孩子上门照护全链路流程图](./pet_sitting_order_lifecycle_flowchart.jpg)

---

## 全链路系统状态机与防作弊 / 资金流（Mermaid 精确版）

```mermaid
flowchart TD
    subgraph S1["① 下单与智能匹配（宠主端）"]
        A1["18+ 实名核验（腾讯云慧眼人脸核身）& 宠物档案"] --> A2["5km→10km 匹配宠护师<br/>KM / Greedy 派单评分"]
        A2 --> A3["发布任务 POST /v1/tasks<br/>竞价 / 一口价 / 熟人直约<br/>status = BIDDING"]
    end

    subgraph S2["② 选标与托管支付（资金冻结）"]
        A3 --> B1["宠护师响应报价<br/>校验档期 student_slots"]
        B1 --> B2["宠主选标 AwardTask<br/>创建订单 UNPAID & 锁定时段"]
        B2 --> B3["微信支付托管成功<br/>状态 BOOKED · 结算单 NOT_READY<br/>短期解锁详细门牌"]
    end

    subgraph S3["③ 4 阶段防作弊可信履约（宠护师现场）"]
        B3 --> C1["到门签到 POST /checkin<br/>强制 GPS ≤ 500m<br/>强制相机现拍到门照 1 张（禁相册）<br/>服务端锁定 check_in_at · IN_SERVICE"]
        C1 --> C2["现场服务计时与留痕<br/>最低停留锁 默认 ≥ 20 分钟<br/>（遛狗取 max(20m, 80%×时长)）<br/>清单实时同步 POST /checklist<br/>相机现拍过程图 ≥ 2 张"]
        C2 --> C3["离场提交 POST /complete<br/>校验停留 ≥ 最低时长<br/>强制离场 GPS ≤ 500m<br/>强制相机现拍关门/反锁照 1 张<br/>status = PENDING_CONFIRM"]
    end

    subgraph S4["④ 可信报告验收与盲评（宠主端）"]
        C3 --> D1["查看「可信履约报告」<br/>实际时长 · 到门/离场距家米数<br/>三阶段时间戳与现拍照片"]
        D1 --> D2{"确认验收<br/>或 24h 无争议自动确认"}
        D2 -- "验收通过" --> D3["状态 COMPLETED<br/>释放档期 · 结算单 → ELIGIBLE<br/>自动弹出盲评打分（1–5 星）"]
        D3 --> D4["盲评隐私隔离<br/>仅平台算法与宠主可见<br/>宠护师端接口与页面全程隐藏"]
    end

    subgraph S5["⑤ T+1 冷静期与争议风控（平台托管）"]
        D3 --> E1["进入 24h（T+1）售后冷静期<br/>资金计入 CoolingFen"]
        D2 -- "发起异常争议" --> E2["POST /disputes<br/>订单 DISPUTED · 结算 ON_HOLD 冻结"]
        E1 -- "24h 内发起异常" --> E2
        E2 --> E3{"客服仲裁<br/>ResolveDispute"}
        E3 -- "REFUND" --> E4["原路退款至微信支付<br/>结算单 CANCELLED"]
        E3 -- "RELEASE" --> E5["解冻进入可提现余额 AvailableFen"]
        E1 -- "满 24h 无争议" --> E5
    end

    subgraph S6["⑥ 提现打款与终态归档（宠护师收益）"]
        E5 --> F1["满 ¥50 申请提现 POST /v1/student/withdrawals<br/>每周限 2 次免费 · 单日上限 ¥5,000<br/>（每周二 10:00 统一批结）"]
        F1 --> F2["原子锁定结算单 PROCESSING<br/>创建提现单 PENDING"]
        F2 --> F3["微信零钱打款（T+1 工作日到账）<br/>审核通过 → PAID · 订单/任务 SETTLED"]
    end
```

---

## 关键底层保障指标对照

| 环节 | 核心机制 | 对应实现 |
| :--- | :--- | :--- |
| **实名防冒名/代跑** | 腾讯云慧眼 FaceID（TC3-HMAC-SHA256 签名、`DetectAuth` + `GetDetectInfoEnhanced` 仅取文本结论不存原图） | `internal/faceid/client.go` / `POST /v1/identity/faceid/{start,result}` |
| **到门防假签到** | 强制 GPS `≤ 500m` + `sourceType: ['camera']` 到门照 | `CheckInWithMeta` (`internal/store/task_actions.go`) |
| **防闪进闪出敷衍** | 服务端锁定 `check_in_at`，最低停留默认 **20 分钟**（可配 `MIN_FEEDING_SERVICE_MINUTES`） | `minServiceDurationSeconds` / `Complete` |
| **过程与关门安全** | 照护清单实时落库 `/checklist` + 过程现拍 `≥ 2` 张 + 离场 GPS `≤ 500m` + 关门反锁照 | `UpdateVisitChecklist` / `Complete` |
| **盲评隐私隔离** | 客户确认即触发打分；宠护师所有接口抹除 `Rating` / `RatingStars` | `sanitizeTaskViewForSitter` / `studentProfile` |
| **资金 T+1 冷静期与提现** | 验收后 **24h 冷静期**（`WITHDRAWAL_COOLING_HOURS=24`）→ 满 **¥50** 可提（每周 2 次免费，T+1 到账微信零钱） | `RequestWithdrawal` / `ProcessWithdrawal` (`internal/store/withdrawals.go`) |

---

## 环境变量配置参考

```bash
# 腾讯云慧眼实名核身（配齐即自动启用；未配置时自动降级人工审核）
TENCENT_FACEID_SECRET_ID=AKIDxxxx
TENCENT_FACEID_SECRET_KEY=xxxx
TENCENT_FACEID_RULE_ID=0
TENCENT_FACEID_REGION=ap-beijing
TENCENT_FACEID_MP_APP_ID=wx1ece204642793251

# 可信履约与提现结算策略
STRICT_FULFILLMENT=true
MIN_FEEDING_SERVICE_MINUTES=20
WITHDRAWAL_COOLING_HOURS=24
WITHDRAWAL_MIN_FEN=5000
WITHDRAWAL_MAX_DAILY_FEN=500000
WITHDRAWAL_WEEKLY_LIMIT=2
```
