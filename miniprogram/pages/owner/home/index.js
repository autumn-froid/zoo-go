const {request, mediaUrl} = require('../../../utils/api')
const {decorateTask, BADGE_LABELS, tapFeedback} = require('../../../utils/format')

const GUARANTEE_ICON_SRC = {
    shield: '/assets/icons/shield.svg',
    eye: '/assets/icons/lock.svg',
    snow: '/assets/icons/heart.svg',
}

function greetingForHour() {
    const hour = new Date().getHours()
    if (hour < 11) {
        return '早上好，毛孩子吃早餐了吗'
    }
    if (hour < 14) {
        return '午安，今天也很安心'
    }
    if (hour < 18) {
        return '下午好，陪毛孩子晒晒太阳'
    }
    return '晚上好，出门有邻居照看'
}

Page({
    data: {
        loading: true,
        error: '',
        greetingText: greetingForHour(),
        profile: null,
        hasAddress: false,
        addressLabel: '',
        tasks: [],
        pets: [],
        dailyTips: [],
        activePetId: '',
        activePet: null,
        activeDailyTip: null,
        guarantees: [],
        matchedSitters: [],
        matchSummary: '',
        activeTrack: null,
        mapMarkers: [],
        mapPolyline: [],
        mapPoints: [],
        showGuarantee: false,
    },

    onLoad() {
        this.loadHome()
    },

    onShow() {
        this.setData({greetingText: greetingForHour()})
        if (!this.data.loading) {
            this.loadHome(false)
        }
    },

    onPullDownRefresh() {
        this.loadHome(false).finally(() => wx.stopPullDownRefresh())
    },

    async loadHome(showLoading = true) {
        if (showLoading) {
            this.setData({loading: true, error: ''})
        }
        try {
            const home = await request('/v1/owner/home')
            const addr = home.address || null
            const hasAddress = Boolean(addr && addr.latitude && addr.longitude)
            const addressLabel = hasAddress ? (addr.locationName || addr.community || '我的服务地址') : ''

            const pets = (home.pets || []).map((pet) => ({...pet, image: mediaUrl(pet.image)}))
            const dailyTips = home.dailyTips || (home.dailyTip ? [home.dailyTip] : [])
            const activePet = pets.find((p) => p.id === this.data.activePetId) || pets[0] || null
            const activeDailyTip = (activePet && dailyTips.find((t) => t.petId === activePet.id))
                || dailyTips[0]
                || home.dailyTip
                || null

            let matchedSitters = []
            let matchSummary = ''
            if (hasAddress) {
                try {
                    const match = await request(`/v1/sitters/match?lat=${addr.latitude}&lng=${addr.longitude}`)
                    matchSummary = match.matchSummary || ''
                    matchedSitters = (match.sitters || []).map((item) => ({
                        ...item,
                        avatarUrl: mediaUrl(item.avatar) || '/assets/avatars/student-1.jpg',
                        ratingText: item.rating > 0 ? Number(item.rating).toFixed(1) : '4.8',
                        distanceText: Number(item.distanceKm || 0).toFixed(1),
                        introText: item.intro || '已通过 18+ 实名核验，耐心温柔，熟悉喂养换水与日常陪伴。',
                        badgeLabels: (item.badges || ['IDENTITY_VERIFIED']).slice(0, 2).map((code) => BADGE_LABELS[code] || code),
                    }))
                } catch (_ignore) {
                    matchedSitters = []
                }
            }

            let activeTrack = null
            let mapMarkers = []
            let mapPolyline = []
            let mapPoints = []
            if (home.activeTrack) {
                const t = home.activeTrack
                activeTrack = {
                    ...t,
                    sitterAvatarUrl: mediaUrl(t.sitterAvatar) || '/assets/avatars/student-1.jpg',
                    distanceText: Number(t.distanceKm || 0).toFixed(2),
                    centerLat: (t.homeLatitude + t.sitterLatitude) / 2,
                    centerLng: (t.homeLongitude + t.sitterLongitude) / 2,
                }
                mapPoints = [
                    {latitude: t.homeLatitude, longitude: t.homeLongitude},
                    {latitude: t.sitterLatitude, longitude: t.sitterLongitude},
                ]
                mapMarkers = [
                    {
                        id: 1,
                        latitude: t.homeLatitude,
                        longitude: t.homeLongitude,
                        width: 28,
                        height: 28,
                        callout: {
                            content: `${t.petName} 的家`,
                            display: 'ALWAYS',
                            padding: 6,
                            borderRadius: 10,
                            bgColor: '#FFFDF9',
                            color: '#2E2622',
                            fontSize: 11,
                        },
                    },
                    {
                        id: 2,
                        latitude: t.sitterLatitude,
                        longitude: t.sitterLongitude,
                        width: 28,
                        height: 28,
                        callout: {
                            content: `${t.sitterName} · 距 ${activeTrack.distanceText}km`,
                            display: 'ALWAYS',
                            padding: 6,
                            borderRadius: 10,
                            bgColor: '#DF7A4B',
                            color: '#FFFDF9',
                            fontSize: 11,
                        },
                    },
                ]
                mapPolyline = [{
                    points: mapPoints,
                    color: '#4E8A6E',
                    width: 4,
                    dottedLine: true,
                }]
            }

            this.setData({
                loading: false,
                error: '',
                profile: home.profile,
                hasAddress,
                addressLabel,
                tasks: (home.tasks || []).map(decorateTask),
                pets,
                dailyTips,
                activePetId: activePet ? activePet.id : '',
                activePet,
                activeDailyTip,
                guarantees: (home.guarantees || []).map((item) => ({
                    ...item,
                    iconSrc: GUARANTEE_ICON_SRC[item.icon] || '/assets/icons/shield.svg',
                })),
                matchedSitters,
                matchSummary,
                activeTrack,
                mapMarkers,
                mapPolyline,
                mapPoints,
            })
        } catch (error) {
            this.setData({loading: false, error: error.message})
        }
    },

    switchDailyPet(event) {
        tapFeedback()
        const id = event.currentTarget.dataset.id
        const activePet = this.data.pets.find((p) => p.id === id) || null
        const activeDailyTip = this.data.dailyTips.find((t) => t.petId === id) || this.data.activeDailyTip
        this.setData({activePetId: id, activePet, activeDailyTip})
    },

    goMatchFeeding() {
        tapFeedback()
        wx.navigateTo({url: '/pages/owner/sitters/index?category=FEEDING'})
    },

    goMatchWalking() {
        tapFeedback()
        wx.navigateTo({url: '/pages/owner/sitters/index?category=WALKING'})
    },

    goMatchAll() {
        tapFeedback()
        wx.navigateTo({url: '/pages/owner/sitters/index'})
    },

    openTrackedOrder() {
        if (!this.data.activeTrack) {
            return
        }
        tapFeedback()
        wx.navigateTo({url: `/pages/owner/order/index?id=${this.data.activeTrack.orderId}`})
    },

    openGuaranteeSheet() {
        tapFeedback()
        this.setData({showGuarantee: true})
    },

    closeGuaranteeSheet() {
        this.setData({showGuarantee: false})
    },

    goOrders() {
        wx.reLaunch({url: '/pages/owner/orders/index'})
    },

    goMyAddress() {
        tapFeedback()
        wx.reLaunch({url: '/pages/owner/me/index?openAddress=1'})
    },

    goMyPets() {
        tapFeedback()
        wx.reLaunch({url: '/pages/owner/me/index'})
    },

    goTask(event) {
        const {id, orderId, status} = event.currentTarget.dataset
        const url = ['BIDDING', 'PENDING_PAYMENT'].includes(status)
            ? `/pages/owner/task/index?id=${id}`
            : `/pages/owner/order/index?id=${orderId}`
        wx.navigateTo({url})
    },

    goStudent() {
        wx.reLaunch({url: '/pages/student/hall/index'})
    },

    retry() {
        this.loadHome()
    },

    noop() {},
})
