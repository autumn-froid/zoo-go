const {request} = require('../../../utils/api')
const {decorateTask, money, tapFeedback} = require('../../../utils/format')

Page({
    data: {
        loading: true,
        error: '',
        student: null,
        profile: null,
        canTakeOrders: false,
        ratingText: '新入驻',
        tasks: [],
        filteredTasks: [],
        categoryFilter: 'ALL',
        locating: false,
        locationDenied: false,
    },

    onLoad() {
        this.loadHall()
    },

    onShow() {
        if (!this.data.loading) {
            this.loadHall(false)
        }
    },

    onPullDownRefresh() {
        this.loadHall(false).finally(() => wx.stopPullDownRefresh())
    },

    async loadHall(showLoading = true) {
        if (showLoading) {
            this.setData({loading: true, error: '', locationDenied: false})
        }
        this.setData({locating: true})
        try {
            const location = await this.getCurrentLocation()
            await request('/v1/student/location', {
                method: 'POST',
                data: {
                    latitude: location.latitude,
                    longitude: location.longitude,
                    radiusKm: 5,
                },
            })
            const [profile, student, tasks] = await Promise.all([
                request('/v1/auth/me'),
                request('/v1/student/profile'),
                request('/v1/student/tasks/available'),
            ])
            const earlyBirdActive = Boolean(student.earlyBird && student.earlyBirdRemaining > 0)
            const decorated = (tasks || []).map((task) => {
                const view = decorateTask(task)
                const rate = earlyBirdActive ? 1.0 : 0.85
                const netEstimate = money(Math.round(task.budgetFen * rate))
                const modeLabel = task.mode === 'direct' ? '熟人直约' : task.mode === 'fixed' ? '一口价' : '预算上限'
                return {
                    ...view,
                    modeLabel,
                    netHint: earlyBirdActive ? `早鸟 0 佣金 · 预计全额 ¥${netEstimate}` : `预计到手约 ¥${netEstimate}（熟人复购更低）`,
                    myBidText: task.myBid ? money(task.myBid.priceFen) : '',
                }
            })
            const categoryFilter = this.data.categoryFilter
            this.setData({
                loading: false,
                error: '',
                profile,
                student,
                canTakeOrders: Boolean(profile && profile.verified),
                ratingText: student.rating > 0 ? Number(student.rating).toFixed(1) : '新入驻',
                tasks: decorated,
                filteredTasks: this.filterByCategory(decorated, categoryFilter),
                locating: false,
                locationDenied: false,
            })
        } catch (error) {
            const locationDenied = /auth deny|auth denied|authorize no response|location/i.test(error.errMsg || '')
            this.setData({
                loading: false,
                locating: false,
                locationDenied,
                error: locationDenied ? '需要获取你的当前位置，才能匹配 5 公里内的照护任务。' : error.message,
            })
        }
    },

    filterByCategory(list, filter) {
        if (filter === 'ALL') {
            return list
        }
        return list.filter((item) => item.serviceCategory === filter)
    },

    selectCategoryFilter(event) {
        tapFeedback()
        const value = event.currentTarget.dataset.value
        this.setData({
            categoryFilter: value,
            filteredTasks: this.filterByCategory(this.data.tasks, value),
        })
    },

    getCurrentLocation() {
        return new Promise((resolve, reject) => {
            wx.getLocation({
                type: 'gcj02',
                isHighAccuracy: true,
                highAccuracyExpireTime: 4000,
                success: resolve,
                fail: reject,
            })
        })
    },

    goTask(event) {
        wx.navigateTo({url: `/pages/student/task/index?id=${event.currentTarget.dataset.id}`})
    },

    goOwner() {
        wx.reLaunch({url: '/pages/owner/home/index'})
    },

    goVerify() {
        if (!this.data.canTakeOrders) {
            wx.navigateTo({url: '/pages/identity/index'})
            return
        }
        wx.reLaunch({url: '/pages/student/verify/index'})
    },

    retry() {
        this.loadHall()
    },

    openLocationSetting() {
        wx.openSetting({
            success: (result) => {
                if (result.authSetting['scope.userLocation']) {
                    this.loadHall()
                }
            },
        })
    },
})
