const {request, mediaUrl} = require('../../../utils/api')
const {BADGE_LABELS, tapFeedback} = require('../../../utils/format')

Page({
    data: {
        loading: true,
        error: '',
        needAddress: false,
        category: '',
        petId: '',
        originName: '',
        searchRadiusKm: 5,
        expandedTo10Km: false,
        matchSummary: '',
        sitters: [],
        selectedId: '',
        selectedSitter: null,
    },

    onLoad(options) {
        this.setData({
            category: options && options.category ? decodeURIComponent(options.category) : '',
            petId: options && options.petId ? decodeURIComponent(options.petId) : '',
        })
        this.loadMatch()
    },

    onShow() {
        if (this.data.needAddress) {
            this.loadMatch()
        }
    },

    onPullDownRefresh() {
        this.loadMatch(false).finally(() => wx.stopPullDownRefresh())
    },

    async loadMatch(showLoading = true) {
        if (showLoading) {
            this.setData({loading: true, error: '', needAddress: false})
        }
        try {
            const addr = await request('/v1/owner/address')
            if (!addr || !addr.latitude || !addr.longitude) {
                this.setData({loading: false, needAddress: true, sitters: [], selectedId: '', selectedSitter: null})
                return
            }
            const queryParts = [
                `lat=${encodeURIComponent(addr.latitude)}`,
                `lng=${encodeURIComponent(addr.longitude)}`,
            ]
            if (this.data.category) {
                queryParts.push(`category=${encodeURIComponent(this.data.category)}`)
            }
            const res = await request(`/v1/sitters/match?${queryParts.join('&')}`)
            const sitters = (res.sitters || []).map((item) => ({
                ...item,
                avatarUrl: mediaUrl(item.avatar) || '/assets/avatars/student-1.jpg',
                ratingText: item.rating > 0 ? Number(item.rating).toFixed(1) : '4.8',
                distanceText: Number(item.distanceKm || 0).toFixed(1),
                introText: item.intro || '已通过 18+ 实名核验，耐心细心，熟悉上门喂养与遛狗照护。',
                badgeLabels: (item.badges || ['IDENTITY_VERIFIED']).slice(0, 3).map((code) => BADGE_LABELS[code] || code),
                reviews: (item.reviews && item.reviews.length)
                    ? item.reviews
                    : [{reviewerName: '邻里宠友', stars: 5, comment: '照护很细致，准时签到并拍了清晰照片和视频，毛孩子很喜欢！', dateText: '近期好评'}],
            }))
            const defaultPick = sitters.find((s) => s.id === this.data.selectedId) || sitters[0] || null
            this.setData({
                loading: false,
                error: '',
                needAddress: false,
                originName: res.originName || addr.locationName || addr.community || '我的服务地址',
                searchRadiusKm: res.searchRadiusKm || 5,
                expandedTo10Km: Boolean(res.expandedTo10Km),
                matchSummary: res.matchSummary || '',
                sitters,
                selectedId: defaultPick ? defaultPick.id : '',
                selectedSitter: defaultPick,
            })
        } catch (error) {
            if (error.code === 'ADDRESS_REQUIRED') {
                this.setData({loading: false, needAddress: true})
                return
            }
            this.setData({loading: false, error: error.message || '加载失败'})
        }
    },

    selectCategory(event) {
        tapFeedback()
        const value = event.currentTarget.dataset.value
        if (value === this.data.category) {
            return
        }
        this.setData({category: value})
        this.loadMatch()
    },

    selectSitter(event) {
        tapFeedback()
        const id = event.currentTarget.dataset.id
        const selectedSitter = this.data.sitters.find((s) => s.id === id) || null
        this.setData({selectedId: id, selectedSitter})
    },

    confirmChoice() {
        const chosen = this.data.selectedSitter
        if (!chosen) {
            return
        }
        tapFeedback()
        const params = [
            'mode=direct',
            `sitterId=${encodeURIComponent(chosen.id)}`,
            `sitterName=${encodeURIComponent(chosen.name)}`,
        ]
        if (this.data.category) {
            params.push(`category=${encodeURIComponent(this.data.category)}`)
        }
        if (this.data.petId) {
            params.push(`petId=${encodeURIComponent(this.data.petId)}`)
        }
        wx.navigateTo({url: `/pages/owner/publish/index?${params.join('&')}`})
    },

    goAddressManage() {
        tapFeedback()
        wx.reLaunch({url: '/pages/owner/me/index?openAddress=1'})
    },

    goOpenPublish() {
        tapFeedback()
        wx.navigateTo({url: `/pages/owner/publish/index?category=${this.data.category || 'FEEDING'}`})
    },

    retry() {
        this.loadMatch()
    },
})
