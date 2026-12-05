const {request, q, upload, mediaUrl} = require('../../../utils/api')
const {decorateTask, fmtTime, tapFeedback} = require('../../../utils/format')

const SITTER_DISPUTE_CATEGORIES = [
    {value: 'ACCESS_ISSUE', label: '门锁/无法入户'},
    {value: 'PET_HEALTH_RISK', label: '宠物应激/异常'},
    {value: 'INFO_MISMATCH', label: '与描述严重不符'},
    {value: 'SAFETY_ALERT', label: '人身/安全隐患'},
]

Page({
    data: {
        id: '',
        loading: true,
        actionLoading: false,
        task: null,
        arrivePhoto: null,
        photos: [],
        leavePhoto: null,
        evidence: [],
        checklistItems: [],
        checkedCount: 0,
        checklistSyncing: false,
        elapsedSec: 0,
        remainSec: 1200,
        minDurationSec: 1200,
        minDurationMinutes: 20,
        elapsedClockText: '00:00',
        remainClockText: '20:00',
        minDurationClockText: '20:00',
        timerPercent: 0,
        canSubmitLeave: false,
        showChat: false,
        messages: [],
        chatDraft: '',
        chatSending: false,
        showDispute: false,
        disputeCategories: SITTER_DISPUTE_CATEGORIES,
        disputeCategory: 'ACCESS_ISSUE',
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

    onHide() {
        this.stopServiceTimer()
    },

    onUnload() {
        this.stopServiceTimer()
    },

    stopServiceTimer() {
        if (this._serviceTimer) {
            clearInterval(this._serviceTimer)
            this._serviceTimer = null
        }
    },

    startServiceTimer(task) {
        this.stopServiceTimer()
        if (!task || task.status !== 'IN_SERVICE') {
            return
        }
        const update = () => {
            const proof = task.fulfillment || {}
            const minSec = Math.max(60, Number(proof.minDurationSeconds || 1200))
            const strict = proof.strictVerified !== false
            let elapsed = Math.max(0, Number(proof.durationSeconds || 0))
            if (proof.arrivedAt) {
                const arrivedMs = new Date(proof.arrivedAt).getTime()
                if (Number.isFinite(arrivedMs)) {
                    elapsed = Math.max(0, Math.floor((Date.now() - arrivedMs) / 1000))
                }
            }
            const remain = Math.max(0, minSec - elapsed)
            const percent = Math.min(100, Math.round((elapsed / minSec) * 100))
            const canSubmitLeave = !strict || remain === 0
            this.setData({
                elapsedSec: elapsed,
                remainSec: remain,
                minDurationSec: minSec,
                minDurationMinutes: Math.max(1, Math.round(minSec / 60)),
                elapsedClockText: fmtTime(elapsed),
                remainClockText: fmtTime(remain),
                minDurationClockText: fmtTime(minSec),
                timerPercent: percent,
                canSubmitLeave,
            })
        }
        update()
        this._serviceTimer = setInterval(update, 1000)
    },

    async loadOrder(showLoading = true) {
        if (showLoading) {
            this.setData({loading: true})
        }
        try {
            const task = await request(`/v1/orders/${this.data.id}?${q({role: 'student'})}`)
            const decorated = decorateTask(task)
            const evidence = (decorated.photos || []).map((url) => ({
                path: String(url).split('?')[0],
                url,
            }))
            const serverDoneMap = {}
            const serverDone = (decorated.fulfillment && decorated.fulfillment.checklistDone) || []
            for (const label of serverDone) {
                serverDoneMap[label] = true
            }
            const prevMap = {}
            for (const item of this.data.checklistItems) {
                prevMap[item.label] = item.done
            }
            const autoDone = ['PENDING_CONFIRM', 'COMPLETED', 'SETTLED'].includes(decorated.status) && serverDone.length === 0
            const checklistItems = (decorated.checklist || []).map((label) => ({
                label,
                done: autoDone || Boolean(serverDoneMap[label] || prevMap[label]),
            }))
            const checkedCount = checklistItems.filter((i) => i.done).length
            const minDurationSec = decorated.fulfillment ? decorated.fulfillment.minDurationSeconds : 1200
            this.setData({
                loading: false,
                task: decorated,
                evidence,
                checklistItems,
                checkedCount,
                minDurationSec,
                minDurationMinutes: Math.max(1, Math.round(minDurationSec / 60)),
                minDurationClockText: fmtTime(minDurationSec),
            })
            if (decorated.status === 'IN_SERVICE') {
                this.startServiceTimer(decorated)
            } else {
                this.stopServiceTimer()
            }
        } catch (error) {
            this.setData({loading: false})
            wx.showToast({title: error.message, icon: 'none'})
        }
    },

    async toggleCheckItem(event) {
        if (!this.data.task || this.data.task.status !== 'IN_SERVICE') {
            return
        }
        tapFeedback()
        const index = Number(event.currentTarget.dataset.index)
        const checklistItems = this.data.checklistItems.map((item, i) => i === index ? {...item, done: !item.done} : item)
        const checkedCount = checklistItems.filter((i) => i.done).length
        const checklistDone = checklistItems.filter((i) => i.done).map((i) => i.label)
        this.setData({checklistItems, checkedCount, checklistSyncing: true})
        try {
            await request(`/v1/orders/${this.data.id}/checklist`, {
                method: 'POST',
                data: {dayIndex: 1, checklistDone},
            })
        } catch (error) {
            wx.showToast({title: error.message || '清单同步失败', icon: 'none'})
        } finally {
            this.setData({checklistSyncing: false})
        }
    },

    getLocationRequired() {
        return new Promise((resolve, reject) => {
            wx.getLocation({
                type: 'gcj02',
                isHighAccuracy: true,
                highAccuracyExpireTime: 5000,
                success: (res) => resolve({latitude: res.latitude, longitude: res.longitude}),
                fail: () => {
                    wx.showModal({
                        title: '需要开启位置权限',
                        content: '上门签到与离场需核验现场 GPS 定位（500 米内），请在设置中允许使用位置信息。',
                        confirmText: '去开启',
                        confirmColor: '#4E8A6E',
                        success: (modalRes) => {
                            if (modalRes.confirm) {
                                wx.openSetting()
                            }
                        },
                    })
                    reject(new Error('未获取到现场定位，请开启位置权限后重试'))
                },
            })
        })
    },

    captureCameraOnly(count, onPaths) {
        const options = {
            count,
            mediaType: ['image'],
            sourceType: ['camera'],
            sizeType: ['compressed'],
            success: (result) => {
                const paths = result.tempFiles
                    ? result.tempFiles.map((file) => file.tempFilePath)
                    : (result.tempFilePaths || [])
                onPaths(paths.filter(Boolean))
            },
        }
        if (wx.chooseMedia) {
            wx.chooseMedia(options)
        } else {
            wx.chooseImage(options)
        }
    },

    chooseArrivePhoto() {
        tapFeedback()
        this.captureCameraOnly(1, (paths) => {
            if (!paths.length) {
                return
            }
            this.setData({arrivePhoto: {path: paths[0], url: '', src: paths[0]}})
        })
    },

    removeArrivePhoto() {
        this.setData({arrivePhoto: null})
    },

    previewArrivePhoto() {
        const photo = this.data.arrivePhoto
        if (!photo || !photo.src) {
            return
        }
        wx.previewImage({current: photo.src, urls: [photo.src]})
    },

    checkIn() {
        if (this.data.actionLoading) {
            return
        }
        if (!this.data.arrivePhoto) {
            wx.showToast({title: '请先用相机现拍 1 张到门照', icon: 'none'})
            return
        }
        tapFeedback()
        wx.showModal({
            title: '核验定位并到门签到',
            content: `系统将核验当前 GPS（需在服务地址 500 米内）并上传到门照，签到后开启至少 ${this.data.minDurationMinutes} 分钟的服务计时。`,
            confirmText: '确认签到',
            confirmColor: '#4E8A6E',
            success: async (result) => {
                if (!result.confirm) {
                    return
                }
                this.setData({actionLoading: true})
                try {
                    const loc = await this.getLocationRequired()
                    let arrivePhoto = this.data.arrivePhoto
                    if (!arrivePhoto.url) {
                        const uploaded = await upload(arrivePhoto.path)
                        arrivePhoto = {
                            ...arrivePhoto,
                            url: uploaded.path,
                            src: mediaUrl(uploaded.url),
                        }
                        this.setData({arrivePhoto})
                    }
                    await request(`/v1/orders/${this.data.id}/checkin`, {
                        method: 'POST',
                        data: {
                            latitude: loc.latitude,
                            longitude: loc.longitude,
                            arrivePhoto: arrivePhoto.url,
                            dayIndex: 1,
                        },
                    })
                    wx.showToast({title: '到门签到成功，已开始计时', icon: 'success'})
                    this.setData({arrivePhoto: null})
                    await this.loadOrder(false)
                } catch (error) {
                    wx.showToast({title: error.message, icon: 'none'})
                } finally {
                    this.setData({actionLoading: false})
                }
            },
        })
    },

    choosePhotos() {
        const remaining = Math.max(0, 6 - this.data.photos.length)
        if (!remaining) {
            wx.showToast({title: '最多现拍 6 张过程凭证', icon: 'none'})
            return
        }
        tapFeedback()
        this.captureCameraOnly(remaining, (paths) => {
            const photos = this.data.photos.concat(paths.map((path) => ({path, url: '', src: path})))
            this.setData({photos})
        })
    },

    removePhoto(event) {
        const index = Number(event.currentTarget.dataset.index)
        const photos = this.data.photos.slice()
        photos.splice(index, 1)
        this.setData({photos})
    },

    previewPhoto(event) {
        wx.previewImage({
            current: event.currentTarget.dataset.src,
            urls: this.data.photos.map((photo) => photo.src),
        })
    },

    chooseLeavePhoto() {
        tapFeedback()
        this.captureCameraOnly(1, (paths) => {
            if (!paths.length) {
                return
            }
            this.setData({leavePhoto: {path: paths[0], url: '', src: paths[0]}})
        })
    },

    removeLeavePhoto() {
        this.setData({leavePhoto: null})
    },

    previewLeavePhoto() {
        const photo = this.data.leavePhoto
        if (!photo || !photo.src) {
            return
        }
        wx.previewImage({current: photo.src, urls: [photo.src]})
    },

    previewProof(event) {
        const current = event.currentTarget.dataset.src
        const task = this.data.task
        const urls = (task && task.fulfillment && task.fulfillment.allProofPhotos && task.fulfillment.allProofPhotos.length)
            ? task.fulfillment.allProofPhotos
            : this.data.evidence.map((photo) => photo.url)
        if (!urls.length) {
            return
        }
        wx.previewImage({current, urls})
    },

    onEvidenceImageError() {
        const now = Date.now()
        if (this.evidenceRefreshAt && now - this.evidenceRefreshAt < 60000) {
            return
        }
        this.evidenceRefreshAt = now
        this.loadOrder(false)
    },

    complete() {
        if (this.data.actionLoading) {
            return
        }
        if (!this.data.canSubmitLeave) {
            wx.showToast({
                title: `停留未满 ${this.data.minDurationMinutes} 分钟，还需 ${this.data.remainClockText}`,
                icon: 'none',
            })
            return
        }
        if (this.data.photos.length < 2) {
            wx.showToast({title: '请用相机现拍至少 2 张过程实拍', icon: 'none'})
            return
        }
        if (!this.data.leavePhoto) {
            wx.showToast({title: '离场前请用相机现拍 1 张关门/反锁照', icon: 'none'})
            return
        }
        tapFeedback()
        wx.showModal({
            title: '核验离场并提交完工',
            content: '请确认宠物安全在室内、水粮清洁妥当且家门已反锁。系统将核验离场 GPS 并提交可信履约报告。',
            confirmText: '确认离场提交',
            confirmColor: '#4E8A6E',
            success: async (result) => {
                if (!result.confirm) {
                    return
                }
                this.setData({actionLoading: true})
                try {
                    const loc = await this.getLocationRequired()
                    const photos = this.data.photos.slice()
                    for (let index = 0; index < photos.length; index += 1) {
                        if (!photos[index].url) {
                            const uploaded = await upload(photos[index].path)
                            photos[index] = {
                                ...photos[index],
                                url: uploaded.path,
                                src: mediaUrl(uploaded.url),
                            }
                            this.setData({photos})
                        }
                    }
                    let leavePhoto = this.data.leavePhoto
                    if (!leavePhoto.url) {
                        const uploaded = await upload(leavePhoto.path)
                        leavePhoto = {
                            ...leavePhoto,
                            url: uploaded.path,
                            src: mediaUrl(uploaded.url),
                        }
                        this.setData({leavePhoto})
                    }
                    const checklistDone = this.data.checklistItems.filter((i) => i.done).map((i) => i.label)
                    await request(`/v1/orders/${this.data.id}/complete`, {
                        method: 'POST',
                        data: {
                            photos: photos.map((photo) => photo.url).filter(Boolean),
                            leavePhoto: leavePhoto.url,
                            leaveLatitude: loc.latitude,
                            leaveLongitude: loc.longitude,
                            checklistDone,
                        },
                    })
                    this.stopServiceTimer()
                    wx.showToast({title: '可信履约报告已提交', icon: 'success'})
                    this.setData({photos: [], leavePhoto: null})
                    await this.loadOrder(false)
                } catch (error) {
                    wx.showToast({title: error.message, icon: 'none'})
                } finally {
                    this.setData({actionLoading: false})
                }
            },
        })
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
            wx.showToast({title: '请描述现场异常情况', icon: 'none'})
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
            wx.showToast({title: '异常已上报，客服介入中', icon: 'success'})
            await this.loadOrder(false)
        } catch (error) {
            wx.showToast({title: error.message, icon: 'none'})
        } finally {
            this.setData({actionLoading: false})
        }
    },

    noop() {},
})
