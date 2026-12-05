const {request, q} = require('../../../utils/api')
const {decorateTask, tapFeedback} = require('../../../utils/format')

const TIMELINE = [
    {key: 'BOOKED', label: '已预约'},
    {key: 'IN_SERVICE', label: '服务中'},
    {key: 'PENDING_CONFIRM', label: '待验收'},
    {key: 'COMPLETED', label: '已完成'},
]

const DISPUTE_CATEGORIES = [
    {value: 'INCOMPLETE_SERVICE', label: '照护未完成'},
    {value: 'PET_SAFETY', label: '宠物安全异常'},
    {value: 'PROPERTY_ISSUE', label: '门锁/财物异常'},
    {value: 'NO_SHOW', label: '未按时上门'},
]

Page({
    data: {
        id: '',
        loading: true,
        actionLoading: false,
        task: null,
        timeline: [],
        showRating: false,
        stars: 5,
        ratingComment: '',
        starOptions: [1, 2, 3, 4, 5].map((value) => ({value})),
        showChat: false,
        messages: [],
        chatDraft: '',
        chatSending: false,
        showDispute: false,
        disputeCategories: DISPUTE_CATEGORIES,
        disputeCategory: 'INCOMPLETE_SERVICE',
        disputeDesc: '',
    },

    onLoad(options) {
        if (!options.id) {
            wx.showToast({title: '缺少订单编号', icon: 'none'})
            return
        }
        this.setData({id: options.id})
        this.loadOrder()
    },

    onShow() {
        if (this.data.task) {
            this.loadOrder(false)
        }
    },

    async loadOrder(showLoading = true) {
        if (showLoading) {
            this.setData({loading: true})
        }
        try {
            const task = await request(`/v1/orders/${this.data.id}?${q({role: 'owner'})}`)
            if (['BIDDING', 'PENDING_PAYMENT'].includes(task.status)) {
                wx.redirectTo({url: `/pages/owner/task/index?id=${task.id}`})
                return
            }
            const decorated = decorateTask(task)
            const statusForTimeline = task.status === 'SETTLED' ? 'COMPLETED' : task.status
            const currentIndex = Math.max(0, TIMELINE.findIndex((item) => item.key === statusForTimeline))
            const timeline = TIMELINE.map((item, index) => ({
                ...item,
                done: index <= currentIndex,
                current: index === currentIndex,
                isLast: index === TIMELINE.length - 1,
            }))
            this.setData({loading: false, task: decorated, timeline})
        } catch (error) {
            this.setData({loading: false})
            wx.showToast({title: error.message, icon: 'none'})
        }
    },

    async openChat() {
        tapFeedback()
        this.setData({showChat: true})
        await this.loadMessages()
    },

    closeChat() {
        this.setData({showChat: false})
    },

    async loadMessages() {
        try {
            const messages = await request(`/v1/orders/${this.data.id}/messages`)
            this.setData({messages: messages || []})
        } catch (error) {
            wx.showToast({title: error.message, icon: 'none'})
        }
    },

    onChatInput(event) {
        this.setData({chatDraft: event.detail.value})
    },

    async sendChat() {
        const content = this.data.chatDraft.trim()
        if (!content || this.data.chatSending) {
            return
        }
        this.setData({chatSending: true})
        try {
            await request(`/v1/orders/${this.data.id}/messages`, {
                method: 'POST',
                data: {content},
            })
            this.setData({chatDraft: ''})
            await this.loadMessages()
        } catch (error) {
            wx.showToast({title: error.message, icon: 'none'})
        } finally {
            this.setData({chatSending: false})
        }
    },

    openDisputeSheet() {
        tapFeedback()
        this.setData({showDispute: true})
    },

    closeDisputeSheet() {
        this.setData({showDispute: false})
    },

    selectDisputeCategory(event) {
        this.setData({disputeCategory: event.currentTarget.dataset.value})
    },

    onDisputeInput(event) {
        this.setData({disputeDesc: event.detail.value})
    },

    async submitDispute() {
        const description = this.data.disputeDesc.trim()
        if (!description) {
            wx.showToast({title: '请填写异常说明', icon: 'none'})
            return
        }
        if (this.data.actionLoading) {
            return
        }
        this.setData({actionLoading: true})
        try {
            await request(`/v1/orders/${this.data.id}/disputes`, {
                method: 'POST',
                data: {category: this.data.disputeCategory, description},
            })
            this.setData({showDispute: false, disputeDesc: ''})
            wx.showToast({title: '已上报并冻结结算', icon: 'success'})
            await this.loadOrder(false)
        } catch (error) {
            wx.showToast({title: error.message, icon: 'none'})
        } finally {
            this.setData({actionLoading: false})
        }
    },

    copyAddress() {
        if (!this.data.task || !this.data.task.addressDetail) {
            return
        }
        wx.setClipboardData({data: this.data.task.addressDetail})
    },

    previewPhoto(event) {
        const current = event.currentTarget.dataset.src
        const task = this.data.task
        const urls = (task && task.fulfillment && task.fulfillment.allProofPhotos && task.fulfillment.allProofPhotos.length)
            ? task.fulfillment.allProofPhotos
            : (task && task.photos) || []
        if (!urls.length) {
            return
        }
        wx.previewImage({current, urls})
    },

    confirmOrder() {
        const task = this.data.task
        if (!task || this.data.actionLoading) {
            return
        }
        wx.showModal({
            title: '确认验收',
            content: '确认服务已完成且凭证无误？验收后托管资金将解锁并结算给宠护师。',
            confirmText: '确认验收',
            confirmColor: '#4E8A6E',
            success: async (result) => {
                if (!result.confirm) {
                    return
                }
                this.setData({actionLoading: true})
                try {
                    await request(`/v1/orders/${this.data.id}/confirm`, {
                        method: 'POST',
                        data: {},
                    })
                    wx.showToast({title: '验收完成，请为本次服务打分', icon: 'none'})
                    await this.loadOrder(false)
                    if (this.data.task && !this.data.task.rated) {
                        this.setData({showRating: true})
                    }
                } catch (error) {
                    wx.showToast({title: error.message, icon: 'none'})
                } finally {
                    this.setData({actionLoading: false})
                }
            },
        })
    },

    openRating() {
        tapFeedback()
        this.setData({showRating: true})
    },

    closeRating() {
        this.setData({showRating: false})
    },

    noop() {},

    selectStar(event) {
        this.setData({stars: Number(event.currentTarget.dataset.value)})
    },

    onRatingComment(event) {
        this.setData({ratingComment: event.detail.value})
    },

    async submitRating() {
        if (this.data.actionLoading) {
            return
        }
        this.setData({actionLoading: true})
        try {
            await request(`/v1/orders/${this.data.id}/rate`, {
                method: 'POST',
                data: {
                    role: 'OWNER',
                    stars: this.data.stars,
                    comment: this.data.ratingComment.trim(),
                },
            })
            this.setData({showRating: false, ratingComment: ''})
            wx.showToast({title: '评价已提交', icon: 'success'})
            await this.loadOrder(false)
        } catch (error) {
            wx.showToast({title: error.message, icon: 'none'})
        } finally {
            this.setData({actionLoading: false})
        }
    },

    requestRefund() {
        const task = this.data.task
        if (!task || !task.canRefund || this.data.actionLoading) {
            return
        }
        wx.showModal({
            title: '取消并申请退款',
            content: '退款审核通过后，费用将从托管通道原路退回微信支付账户。',
            editable: true,
            placeholderText: '请填写退款原因（选填）',
            confirmText: '提交退款',
            confirmColor: '#DF7A4B',
            success: async (result) => {
                if (!result.confirm) {
                    return
                }
                this.setData({actionLoading: true})
                try {
                    await request(`/v1/orders/${this.data.id}/refunds`, {
                        method: 'POST',
                        data: {reason: (result.content || '').trim() || '主人申请取消服务并退款'},
                    })
                    wx.showToast({title: '退款申请已提交', icon: 'success'})
                    await this.loadOrder(false)
                } catch (error) {
                    wx.showToast({title: error.message, icon: 'none'})
                } finally {
                    this.setData({actionLoading: false})
                }
            },
        })
    },

    rebookDirect() {
        tapFeedback()
        const winner = this.data.task && this.data.task.winner
        if (winner && winner.id) {
            wx.navigateTo({
                url: `/pages/owner/publish/index?mode=direct&sitterId=${encodeURIComponent(winner.id)}&sitterName=${encodeURIComponent(winner.name || '')}`,
            })
            return
        }
        wx.navigateTo({url: '/pages/owner/publish/index'})
    },
})
