const {request} = require('../../../utils/api')
const {money, STATUS_META, relativeTime, tapFeedback} = require('../../../utils/format')

const WITHDRAWAL_STATUS_META = {
    PENDING: {text: '打款处理中', cls: 'status-accent'},
    PAID: {text: '已到账零钱', cls: 'status-secondary'},
    REJECTED: {text: '已退回余额', cls: 'status-neutral'},
}

Page({
    data: {
        loading: true,
        submitting: false,
        totalText: '0',
        pendingText: '0',
        coolingText: '0',
        availableText: '0',
        withdrawingText: '0',
        withdrawnText: '0',
        availableFen: 0,
        completedOrders: 0,
        policy: {
            coolingHours: 24,
            minAmountFen: 5000,
            minAmountText: '50',
            maxDailyText: '5000',
            weeklyFreeLimit: 2,
            weeklyUsed: 0,
            weeklyLeft: 2,
            arrivalText: 'T+1 工作日到账微信零钱（0 手续费）',
            scheduleText: '验收后 24 小时冷静期自动解冻 · 每周二统一批结，满 ¥50 也可随时申请提现（每周限 2 次）',
        },
        canWithdraw: false,
        withdrawHint: '',
        withdrawals: [],
        records: [],
    },

    onShow() {
        this.loadEarnings()
    },

    onPullDownRefresh() {
        this.loadEarnings().finally(() => wx.stopPullDownRefresh())
    },

    async loadEarnings() {
        try {
            const earnings = await request('/v1/student/earnings')
            const rawPolicy = earnings.policy || {}
            const minAmountFen = Number(rawPolicy.minAmountFen || 5000)
            const maxDailyFen = Number(rawPolicy.maxDailyFen || 500000)
            const weeklyFreeLimit = Number(rawPolicy.weeklyFreeLimit || 2)
            const weeklyUsed = Number(rawPolicy.weeklyUsed || 0)
            const weeklyLeft = Math.max(0, weeklyFreeLimit - weeklyUsed)
            const availableFen = Number(earnings.availableFen || 0)
            const coolingHours = Number(rawPolicy.coolingHours !== undefined ? rawPolicy.coolingHours : 24)

            let canWithdraw = false
            let withdrawHint = ''
            if (weeklyLeft <= 0) {
                withdrawHint = `本周 ${weeklyFreeLimit} 次免费提现额度已用完，下周恢复`
            } else if (availableFen < minAmountFen) {
                withdrawHint = `满 ¥${money(minAmountFen)} 可申请提现（当前可提 ¥${money(availableFen)}）`
            } else {
                canWithdraw = true
                withdrawHint = `本次可全额提现 ¥${money(availableFen)} · 预计 T+1 工作日到账微信零钱`
            }

            const withdrawals = (earnings.withdrawals || []).map((item) => {
                const st = WITHDRAWAL_STATUS_META[item.status] || {text: item.status, cls: 'status-neutral'}
                return {
                    ...item,
                    amountText: money(item.netAmountFen || item.amountFen),
                    statusText: st.text,
                    statusClass: st.cls,
                    timeText: relativeTime(item.createdAt),
                    orderCount: (item.settlementIds || []).length,
                }
            })

            const records = (earnings.records || []).map((item) => ({
                ...item,
                amountText: money(item.amountFen),
                feeText: money(item.feeFen),
                studentText: money(item.studentFen),
                statusText: (STATUS_META[item.status] || {text: item.status}).text,
            }))

            this.setData({
                loading: false,
                totalText: money(earnings.totalFen),
                pendingText: money(earnings.pendingFen),
                coolingText: money(earnings.coolingFen),
                availableText: money(availableFen),
                withdrawingText: money(earnings.withdrawingFen),
                withdrawnText: money(earnings.withdrawnFen),
                availableFen,
                completedOrders: earnings.completedOrders,
                policy: {
                    coolingHours,
                    minAmountFen,
                    minAmountText: money(minAmountFen),
                    maxDailyText: money(maxDailyFen),
                    weeklyFreeLimit,
                    weeklyUsed,
                    weeklyLeft,
                    arrivalText: rawPolicy.arrivalText || 'T+1 工作日到账微信零钱（0 手续费）',
                    scheduleText: rawPolicy.scheduleText || '验收后 24 小时冷静期自动解冻 · 每周二统一批结，满 ¥50 也可随时申请提现（每周限 2 次）',
                },
                canWithdraw,
                withdrawHint,
                withdrawals,
                records,
            })
        } catch (error) {
            this.setData({loading: false})
            wx.showToast({title: error.message, icon: 'none'})
        }
    },

    requestWithdraw() {
        if (this.data.submitting) {
            return
        }
        if (!this.data.canWithdraw) {
            wx.showToast({title: this.data.withdrawHint || '暂不满足提现条件', icon: 'none'})
            return
        }
        tapFeedback()
        wx.showModal({
            title: '申请提现到微信零钱',
            content: `确认提现可提余额 ¥${this.data.availableText}？免手续费，预计 T+1 工作日打款至你绑定的微信零钱账户。`,
            confirmText: '确认提现',
            confirmColor: '#4E8A6E',
            success: async (res) => {
                if (!res.confirm) {
                    return
                }
                this.setData({submitting: true})
                try {
                    await request('/v1/student/withdrawals', {
                        method: 'POST',
                        data: {},
                    })
                    wx.showToast({title: '提现申请已提交，预计 T+1 到账', icon: 'none'})
                    await this.loadEarnings()
                } catch (error) {
                    wx.showToast({title: error.message, icon: 'none'})
                } finally {
                    this.setData({submitting: false})
                }
            },
        })
    },

    goTasks() {
        wx.reLaunch({url: '/pages/student/tasks/index'})
    },

    contactFinance() {
        wx.showModal({
            title: '提现与对账说明',
            content: '验收后经 24 小时冷静期无争议自动解冻，满 ¥50 即可申请免费提现（每周限 2 次，T+1 工作日到账微信零钱）；每周二 10:00 也会统一处理已达门槛的打款。如有疑问可联系客服核对订单号。',
            showCancel: false,
        })
    },
})
