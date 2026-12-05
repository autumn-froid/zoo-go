const {request, mediaUrl} = require('../../../utils/api')
const {money, tapFeedback} = require('../../../utils/format')

const FEEDING_SERVICES = ['喂食', '换水', '清理猫砂', '清理生活区', '拍照反馈']
const WALKING_SERVICES = ['牵绳遛狗', '饮水补给', '排便清理', '拍照反馈']
const WALK_DURATIONS = [
    {value: 30, label: '30 分钟'},
    {value: 45, label: '45 分钟'},
    {value: 60, label: '60 分钟'},
]

Page({
    data: {
        loading: true,
        submitting: false,
        pageTitle: '预约上门照护',
        serviceCategory: 'FEEDING',
        pets: [],
        petIds: [],
        serviceOptions: [],
        walkDurationOptions: WALK_DURATIONS,
        walkDurationMinutes: 30,
        dogWeightKg: 8,
        dayOptions: [],
        timeOptions: [],
        deadlineOptions: [],
        communityOptions: [],
        serviceDate: '',
        serviceDateText: '',
        visitDays: 1,
        timeWindow: '',
        deadlineMinutes: 60,
        community: '',
        locationName: '',
        latitude: 0,
        longitude: 0,
        addressDetail: '',
        mode: 'fixed',
        targetSitterId: '',
        targetSitterName: '',
        budget: 60,
        pricingPreview: null,
        note: '',
        safetyConfirmed: false,
        cameraConfirmed: false,
        mediaConsent: false,
        agreementAccepted: false,
        allSafetyConfirmed: false,
        agreement: null,
        agreementVersion: '',
        identityVerified: false,
        showAddressSheet: false,
        showBudgetSheet: false,
        showSafetySheet: false,
    },

    async onLoad(options) {
        const initCategory = options && options.category === 'WALKING' ? 'WALKING' : 'FEEDING'
        const initMode = options && options.mode === 'direct' && options.sitterId ? 'direct' : 'fixed'
        const targetSitterId = options && options.sitterId ? decodeURIComponent(options.sitterId) : ''
        const targetSitterName = options && options.sitterName ? decodeURIComponent(options.sitterName) : ''
        const preferredPetId = options && options.petId ? decodeURIComponent(options.petId) : ''
        try {
            const [meta, home, agreement] = await Promise.all([
                request('/v1/meta'),
                request('/v1/owner/home'),
                request('/v1/agreements/current?role=owner'),
            ])
            const rawPets = home.pets || []
            const hasPreferred = preferredPetId && rawPets.some((p) => p.id === preferredPetId)
            const pets = rawPets.map((pet, idx) => ({
                ...pet,
                image: mediaUrl(pet.image),
                selected: hasPreferred ? pet.id === preferredPetId : idx === 0,
            }))
            const petIds = pets.filter((p) => p.selected).map((p) => p.id)
            const day = meta.days[Math.min(1, meta.days.length - 1)] || meta.days[0]
            const savedAddress = home.address || null
            const rawServices = initCategory === 'WALKING' ? WALKING_SERVICES : (meta.serviceTypes || FEEDING_SERVICES)
            const community = savedAddress && meta.communities.includes(savedAddress.community)
                ? savedAddress.community
                : meta.communities[0]
            this.setData({
                loading: false,
                serviceCategory: initCategory,
                pageTitle: initCategory === 'WALKING' ? '预约上门遛狗' : '预约上门喂养',
                mode: initMode,
                targetSitterId,
                targetSitterName,
                pets,
                petIds,
                serviceOptions: rawServices.map((value, idx) => ({value, selected: idx < 2 || value === '拍照反馈'})),
                dayOptions: meta.days.map((item) => ({...item, selected: item.value === day.value})),
                timeOptions: meta.timeWindows.map((value, index) => ({value, selected: index === 0})),
                deadlineOptions: meta.deadlines.map((item) => ({...item, selected: item.minutes === 60})),
                serviceDate: day.value,
                serviceDateText: day.label,
                timeWindow: meta.timeWindows[0],
                community,
                communityOptions: meta.communities.map((value) => ({value, selected: value === community})),
                addressDetail: savedAddress ? savedAddress.detail : '',
                locationName: savedAddress ? savedAddress.locationName || '' : '',
                latitude: savedAddress ? savedAddress.latitude || 0 : 0,
                longitude: savedAddress ? savedAddress.longitude || 0 : 0,
                agreement,
                agreementVersion: agreement.version,
                identityVerified: Boolean(home.profile && home.profile.verified),
            })
            this.ready = true
            this.refreshPricingPreview()
        } catch (error) {
            this.setData({loading: false})
            wx.showToast({title: error.message, icon: 'none'})
        }
    },

    onShow() {
        if (this.ready) {
            this.refreshPets()
        }
    },

    async refreshPets() {
        try {
            const home = await request('/v1/owner/home')
            const selectedSet = new Set(this.data.petIds)
            const pets = (home.pets || []).map((pet, idx) => ({
                ...pet,
                image: mediaUrl(pet.image),
                selected: selectedSet.size ? selectedSet.has(pet.id) : idx === 0,
            }))
            const petIds = pets.filter((p) => p.selected).map((p) => p.id)
            const address = home.address
            this.setData({
                pets,
                petIds,
                addressDetail: this.data.addressDetail || (address ? address.detail : ''),
                identityVerified: Boolean(home.profile && home.profile.verified),
            })
        } catch (error) {
            wx.showToast({title: error.message, icon: 'none'})
        }
    },

    async refreshPricingPreview() {
        try {
            const preview = await request('/v1/pricing/preview', {
                method: 'POST',
                data: {
                    serviceCategory: this.data.serviceCategory,
                    baseAmountFen: this.data.budget * 100,
                    sitterId: this.data.targetSitterId || '',
                },
            })
            this.setData({
                pricingPreview: {
                    ...preview,
                    baseText: money(preview.baseAmountFen),
                    ownerFeeText: money(preview.ownerFeeFen),
                    ownerPayText: money(preview.ownerPayFen),
                },
            })
        } catch (_ignore) {
            this.setData({pricingPreview: null})
        }
    },

    selectCategory(event) {
        const value = event.currentTarget.dataset.value
        if (value === this.data.serviceCategory) {
            return
        }
        tapFeedback()
        const rawServices = value === 'WALKING' ? WALKING_SERVICES : FEEDING_SERVICES
        this.setData({
            serviceCategory: value,
            pageTitle: value === 'WALKING' ? '预约上门遛狗' : '预约上门喂养',
            serviceOptions: rawServices.map((s, idx) => ({value: s, selected: idx < 2 || s === '拍照反馈'})),
        })
        this.refreshPricingPreview()
    },

    clearDirectSitter() {
        tapFeedback()
        this.setData({mode: 'fixed', targetSitterId: '', targetSitterName: ''})
        this.refreshPricingPreview()
    },

    togglePet(event) {
        tapFeedback()
        const value = event.currentTarget.dataset.value
        const pets = this.data.pets.map((pet) => pet.id === value ? {...pet, selected: !pet.selected} : pet)
        const selectedIds = pets.filter((p) => p.selected).map((p) => p.id)
        if (selectedIds.length > 3) {
            wx.showToast({title: '单次最多选择 3 只毛孩子哦', icon: 'none'})
            return
        }
        this.setData({pets, petIds: selectedIds})
    },

    selectWalkDuration(event) {
        tapFeedback()
        this.setData({walkDurationMinutes: Number(event.currentTarget.dataset.value)})
    },

    changeDogWeight(event) {
        tapFeedback()
        const delta = Number(event.currentTarget.dataset.delta)
        const next = Math.max(1, Math.min(15, this.data.dogWeightKg + delta))
        this.setData({dogWeightKg: next})
    },

    toggleService(event) {
        tapFeedback()
        const value = event.currentTarget.dataset.value
        const serviceOptions = this.data.serviceOptions.map((item) => item.value === value ? {...item, selected: !item.selected} : item)
        this.setData({serviceOptions})
    },

    selectDay(event) {
        tapFeedback()
        const value = event.currentTarget.dataset.value
        const option = this.data.dayOptions.find((item) => item.value === value)
        this.setData({
            serviceDate: value,
            serviceDateText: option.label,
            dayOptions: this.data.dayOptions.map((item) => ({...item, selected: item.value === value})),
        })
    },

    changeVisitDays(event) {
        tapFeedback()
        const delta = Number(event.currentTarget.dataset.delta)
        const prevDays = this.data.visitDays
        const nextDays = Math.max(1, Math.min(7, prevDays + delta))
        if (nextDays === prevDays) {
            return
        }
        const perDay = Math.max(30, Math.round(this.data.budget / prevDays))
        const nextBudget = Math.max(30, Math.min(2000, perDay * nextDays))
        this.setData({visitDays: nextDays, budget: nextBudget})
        this.refreshPricingPreview()
    },

    selectTime(event) {
        tapFeedback()
        const value = event.currentTarget.dataset.value
        this.setData({
            timeWindow: value,
            timeOptions: this.data.timeOptions.map((item) => ({...item, selected: item.value === value})),
        })
    },

    selectDeadline(event) {
        tapFeedback()
        const value = Number(event.currentTarget.dataset.value)
        this.setData({
            deadlineMinutes: value,
            deadlineOptions: this.data.deadlineOptions.map((item) => ({...item, selected: item.minutes === value})),
        })
    },

    selectCommunity(event) {
        tapFeedback()
        const value = event.currentTarget.dataset.value
        this.setData({
            community: value,
            communityOptions: this.data.communityOptions.map((item) => ({...item, selected: item.value === value})),
        })
    },

    selectMode(event) {
        tapFeedback()
        this.setData({mode: event.currentTarget.dataset.value})
    },

    changeBudget(event) {
        tapFeedback()
        const delta = Number(event.currentTarget.dataset.delta)
        const next = Math.max(30, Math.min(2000, this.data.budget + delta))
        this.setData({budget: next})
        this.refreshPricingPreview()
    },

    onNoteInput(event) {
        this.setData({note: event.detail.value})
    },

    onAddressInput(event) {
        this.setData({addressDetail: event.detail.value})
    },

    chooseServiceLocation() {
        wx.chooseLocation({
            success: (result) => {
                const locationName = (result.name || result.address || '已选择位置').trim()
                this.setData({
                    locationName,
                    latitude: result.latitude,
                    longitude: result.longitude,
                    addressDetail: this.data.addressDetail || result.name || '',
                })
            },
            fail: (error) => {
                if ((error.errMsg || '').includes('cancel')) {
                    return
                }
                wx.showToast({title: '选择位置失败，请检查定位权限', icon: 'none'})
            },
        })
    },

    openAddressSheet() {
        tapFeedback()
        this.setData({showAddressSheet: true, showBudgetSheet: false, showSafetySheet: false})
    },

    openBudgetSheet() {
        tapFeedback()
        this.setData({showAddressSheet: false, showBudgetSheet: true, showSafetySheet: false})
    },

    openSafetySheet() {
        tapFeedback()
        this.setData({showAddressSheet: false, showBudgetSheet: false, showSafetySheet: true})
    },

    closeSheets() {
        this.setData({showAddressSheet: false, showBudgetSheet: false, showSafetySheet: false})
    },

    syncAllSafety(next = {}) {
        const state = {
            safetyConfirmed: next.safetyConfirmed !== undefined ? next.safetyConfirmed : this.data.safetyConfirmed,
            cameraConfirmed: next.cameraConfirmed !== undefined ? next.cameraConfirmed : this.data.cameraConfirmed,
            mediaConsent: next.mediaConsent !== undefined ? next.mediaConsent : this.data.mediaConsent,
            agreementAccepted: next.agreementAccepted !== undefined ? next.agreementAccepted : this.data.agreementAccepted,
        }
        this.setData({
            ...state,
            allSafetyConfirmed: Boolean(state.safetyConfirmed && state.cameraConfirmed && state.mediaConsent && state.agreementAccepted),
        })
    },

    toggleConsent(event) {
        tapFeedback()
        const field = event.currentTarget.dataset.field
        if (field) {
            this.syncAllSafety({[field]: !this.data[field]})
        }
    },

    toggleAgreement() {
        tapFeedback()
        this.syncAllSafety({agreementAccepted: !this.data.agreementAccepted})
    },

    confirmAllSafety() {
        tapFeedback()
        this.setData({
            safetyConfirmed: true,
            cameraConfirmed: true,
            mediaConsent: true,
            agreementAccepted: true,
            allSafetyConfirmed: true,
            showSafetySheet: false,
        })
    },

    goAddPet() {
        wx.navigateTo({url: '/pages/owner/pet-edit/index'})
    },

    showAgreement() {
        wx.navigateTo({url: '/pages/agreement/index?role=owner'})
    },

    goIdentity() {
        wx.navigateTo({url: '/pages/identity/index'})
    },

    async submit() {
        if (this.data.submitting) {
            return
        }
        const services = this.data.serviceOptions.filter((item) => item.selected).map((item) => item.value)
        if (!this.data.petIds.length) {
            wx.showToast({title: '先选一只毛孩子吧', icon: 'none'})
            return
        }
        if (!this.data.identityVerified) {
            wx.showModal({
                title: '先完成 18+ 实名核验',
                content: '为保障毛孩子和邻居双方入户安全，发布前需先实名核验一次。',
                confirmText: '去核验',
                confirmColor: '#DF7A4B',
                success: (result) => {
                    if (result.confirm) {
                        this.goIdentity()
                    }
                },
            })
            return
        }
        if (!services.length) {
            wx.showToast({title: '至少选一项需要帮忙的内容哦', icon: 'none'})
            return
        }
        if (!this.data.addressDetail.trim() || !this.data.latitude || !this.data.longitude) {
            this.openAddressSheet()
            wx.showToast({title: '先选一下定位和门牌吧', icon: 'none'})
            return
        }
        if (!this.data.allSafetyConfirmed) {
            this.openSafetySheet()
            wx.showToast({title: '确认安心约定后就能发布啦', icon: 'none'})
            return
        }
        this.setData({submitting: true})
        try {
            const payload = {
                petId: this.data.petIds[0],
                petIds: this.data.petIds,
                serviceCategory: this.data.serviceCategory,
                services,
                serviceDate: this.data.serviceDate,
                serviceDateText: this.data.serviceDateText,
                visitDays: this.data.visitDays,
                timeWindow: this.data.timeWindow,
                mode: this.data.mode,
                targetSitterId: this.data.mode === 'direct' ? this.data.targetSitterId : '',
                budgetFen: this.data.budget * 100,
                bidDurationMinutes: this.data.deadlineMinutes,
                community: this.data.community,
                locationName: this.data.locationName,
                latitude: this.data.latitude,
                longitude: this.data.longitude,
                addressDetail: this.data.addressDetail,
                note: this.data.note,
                safetyConfirmed: true,
                agreementVersion: this.data.agreementVersion,
                agreementItems: [
                    'owner_health_truth',
                    'owner_camera_disclosure',
                    'owner_media_consent',
                    'service_agreement',
                ],
                agreementAccepted: true,
            }
            if (this.data.serviceCategory === 'WALKING') {
                payload.walkDurationMinutes = this.data.walkDurationMinutes
                payload.dogWeightKg = this.data.dogWeightKg
            }
            const task = await request('/v1/tasks', {method: 'POST', data: payload})
            wx.showToast({title: '预约已发给附近邻居啦', icon: 'success'})
            setTimeout(() => {
                wx.redirectTo({url: `/pages/owner/task/index?id=${task.id}`})
            }, 450)
        } catch (error) {
            wx.showToast({title: error.message, icon: 'none'})
            this.setData({submitting: false})
        }
    },

    noop() {},
})
