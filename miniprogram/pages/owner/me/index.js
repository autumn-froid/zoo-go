const {request, mediaUrl} = require('../../../utils/api')
const {tapFeedback} = require('../../../utils/format')

const MENU = [
    {label: '实名认证', desc: '18+ 实名核验，保障入户安全'},
    {label: '订阅消息授权', desc: '接单、签到与完工节点提醒'},
    {label: '隐私设置', desc: '门牌限时开放与访问留痕'},
    {label: '服务协议与退款规则', desc: '查看三方安心照护确认书'},
    {label: '联系客服', desc: '09:00–21:00 在线协助'},
]

Page({
    data: {
        loading: true,
        profile: null,
        profileInitial: '宠',
        pets: [],
        address: null,
        menu: MENU,
        showAddressSheet: false,
        savingAddress: false,
        addrCommunity: '',
        addrDetail: '',
        addrLocationName: '',
        addrLatitude: 0,
        addrLongitude: 0,
        smokePayEnabled: false,
        smokePayConfigured: false,
        smokePayMchId: '',
        smokePayLoading: false,
        smokePayResult: null,
    },

    onLoad(options) {
        if (options && options.openAddress === '1') {
            this.pendingOpenAddress = true
        }
    },

    onShow() {
        this.loadProfile()
    },

    onPullDownRefresh() {
        this.loadProfile().finally(() => wx.stopPullDownRefresh())
    },

    async loadProfile() {
        try {
            const home = await request('/v1/owner/home')
            const profile = {
                ...home.profile,
                avatar: mediaUrl(home.profile.avatar),
            }
            const pets = (home.pets || []).map((pet) => ({
                ...pet,
                image: mediaUrl(pet.image),
            }))
            const address = home.address || null
            const openSheet = Boolean(this.pendingOpenAddress)
            this.pendingOpenAddress = false
            this.setData({
                loading: false,
                profile,
                profileInitial: (profile.name || '宠').slice(0, 1),
                pets,
                address,
                addrCommunity: address ? (address.community || '') : '',
                addrDetail: address ? (address.detail || '') : '',
                addrLocationName: address ? (address.locationName || address.community || '') : '',
                addrLatitude: address ? (address.latitude || 0) : 0,
                addrLongitude: address ? (address.longitude || 0) : 0,
                showAddressSheet: openSheet || this.data.showAddressSheet,
                menu: MENU.map((item) => {
                    if (item.label === '实名认证') {
                        const status = profile.identityStatus
                        const desc = status === 'VERIFIED'
                            ? `已认证 · ${profile.identityMasked || '18+ 已通过'}`
                            : status === 'PENDING' ? '资料审核中' : status === 'REJECTED' ? '未通过，请重新提交' : '交易前须完成'
                        return {...item, desc}
                    }
                    return item
                }),
            })
            this.loadSmokePayConfig()
        } catch (error) {
            this.setData({loading: false})
            wx.showToast({title: error.message, icon: 'none'})
        }
    },

    goAddPet() {
        tapFeedback()
        wx.navigateTo({url: '/pages/owner/pet-edit/index'})
    },

    openAddressSheet() {
        tapFeedback()
        this.setData({showAddressSheet: true})
    },

    closeAddressSheet() {
        this.setData({showAddressSheet: false})
    },

    onAddrInput(event) {
        const field = event.currentTarget.dataset.field
        if (field) {
            this.setData({[field]: event.detail.value})
        }
    },

    chooseMapLocation() {
        wx.chooseLocation({
            success: (result) => {
                const name = (result.name || result.address || '已选位置').trim()
                this.setData({
                    addrLocationName: name,
                    addrCommunity: this.data.addrCommunity || name,
                    addrLatitude: result.latitude,
                    addrLongitude: result.longitude,
                })
            },
            fail: (error) => {
                if ((error.errMsg || '').includes('cancel')) {
                    return
                }
                wx.showToast({title: '请授权定位，或点下方使用当前定位', icon: 'none'})
            },
        })
    },

    useCurrentGPS() {
        tapFeedback()
        wx.getLocation({
            type: 'gcj02',
            isHighAccuracy: true,
            success: (res) => {
                this.setData({
                    addrLatitude: res.latitude,
                    addrLongitude: res.longitude,
                    addrLocationName: this.data.addrLocationName || this.data.addrCommunity || '当前定位位置',
                })
                wx.showToast({title: '已获取当前位置坐标', icon: 'success'})
            },
            fail: () => {
                wx.showToast({title: '定位未授权，请在设置中开启', icon: 'none'})
            },
        })
    },

    async saveAddress() {
        if (this.data.savingAddress) {
            return
        }
        const community = this.data.addrCommunity.trim() || this.data.addrLocationName.trim()
        const detail = this.data.addrDetail.trim()
        if (!this.data.addrLatitude || !this.data.addrLongitude) {
            wx.showToast({title: '请先选一个地图定位点或使用当前定位', icon: 'none'})
            return
        }
        if (!community) {
            wx.showToast({title: '请填写小区或位置名称', icon: 'none'})
            return
        }
        if (!detail) {
            wx.showToast({title: '请填写详细门牌号', icon: 'none'})
            return
        }
        this.setData({savingAddress: true})
        try {
            const saved = await request('/v1/owner/address', {
                method: 'POST',
                data: {
                    community,
                    detail,
                    locationName: this.data.addrLocationName.trim() || community,
                    latitude: this.data.addrLatitude,
                    longitude: this.data.addrLongitude,
                },
            })
            tapFeedback()
            this.setData({
                address: saved,
                showAddressSheet: false,
            })
            wx.showToast({title: '服务地址已保存', icon: 'success'})
        } catch (error) {
            wx.showToast({title: error.message || '保存失败', icon: 'none'})
        } finally {
            this.setData({savingAddress: false})
        }
    },

    switchStudent() {
        tapFeedback()
        wx.reLaunch({url: '/pages/student/hall/index'})
    },

    goProfile() {
        wx.navigateTo({url: '/pages/profile/index'})
    },

    onMenu(event) {
        const label = event.currentTarget.dataset.label
        if (label === '联系客服') {
            wx.showModal({title: '联系客服', content: '客服在线时间 09:00–21:00，订单内也可随时一键上报异常。', showCancel: false, confirmColor: '#DF7A4B'})
            return
        }
        if (label === '订阅消息授权') {
            wx.requestSubscribeMessage({
                tmplIds: [],
                success: () => wx.showToast({title: '消息模板尚未配置', icon: 'none'}),
                fail: () => wx.showToast({title: '模板待配置', icon: 'none'}),
            })
            return
        }
        if (label === '实名认证') {
            wx.navigateTo({url: '/pages/identity/index'})
            return
        }
        if (label === '服务协议与退款规则') {
            wx.navigateTo({url: '/pages/agreement/index?role=owner'})
            return
        }
        wx.showToast({title: '该设置项即将上线', icon: 'none'})
    },

    async loadSmokePayConfig() {
        try {
            const cfg = await request('/v1/payments/wechat/smoke/config')
            this.setData({
                smokePayEnabled: Boolean(cfg && cfg.enabled),
                smokePayConfigured: Boolean(cfg && cfg.configured),
                smokePayMchId: (cfg && cfg.mchId) || '',
            })
        } catch (_ignore) {}
    },

    async testWeChatPayOneFen() {
        if (this.data.smokePayLoading) {
            return
        }
        tapFeedback()
        this.setData({smokePayLoading: true, smokePayResult: null})
        try {
            const challenge = await request('/v1/payments/wechat/smoke', {
                method: 'POST',
                data: {amountFen: 1},
            })
            await new Promise((resolve, reject) => {
                wx.requestPayment({
                    ...challenge.params,
                    success: resolve,
                    fail: (err) => reject(new Error(err.errMsg || 'wx.requestPayment 未完成')),
                })
            })
            const outTradeNo = challenge.smoke.outTradeNo
            let latest = null
            for (let i = 0; i < 8; i += 1) {
                latest = await request(`/v1/payments/wechat/smoke/${encodeURIComponent(outTradeNo)}`)
                if (latest && latest.status === 'PAID' && latest.notifyVerified) {
                    break
                }
                await new Promise((r) => setTimeout(r, 1000))
            }
            this.setData({smokePayResult: latest})
            wx.showModal({
                title: latest && latest.status === 'PAID' ? '0.01 元微信支付联调成功' : '支付确认中',
                content: latest
                    ? `单号：${latest.outTradeNo}\n微信单号：${latest.wechatTransactionId || '待返回'}\n异步回调验签：${latest.notifyVerified ? '已通过' : '主动查单已确认（等待回调）'}`
                    : '请稍后重试',
                showCancel: false,
                confirmColor: '#4E8A6E',
            })
        } catch (error) {
            wx.showModal({
                title: '联调支付报错',
                content: `${error.code ? `[${error.code}] ` : ''}${error.message || '未知错误'}`,
                showCancel: false,
            })
        } finally {
            this.setData({smokePayLoading: false})
        }
    },

    noop() {},
})
