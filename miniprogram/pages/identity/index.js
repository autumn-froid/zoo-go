const {request} = require('../../utils/api')

const STATUS_TEXT = {
    UNVERIFIED: '未提交',
    PENDING: '审核中',
    VERIFIED: '已通过',
    REJECTED: '未通过',
}

Page({
    data: {
        loading: true,
        submitting: false,
        checkingFaceId: false,
        verification: null,
        statusText: '未提交',
        consentContent: '',
        consentVersion: '',
        faceIdEnabled: false,
        faceIdMpAppId: '',
        pendingBizToken: '',
        realName: '',
        idNumber: '',
        agreed: false,
        isPending: false,
        isPendingFaceId: false,
        isVerified: false,
        isRejected: false,
        reviewNote: '',
    },

    onShow() {
        if (this.data.pendingBizToken && this.data.faceIdEnabled) {
            this.queryFaceIdResult(true)
            return
        }
        this.loadVerification()
    },

    async loadVerification() {
        try {
            const data = await request('/v1/identity/verification')
            const verification = data.verification || {}
            const faceIdEnabled = Boolean(data.faceIdEnabled)
            const isPending = verification.status === 'PENDING'
            const isPendingFaceId = isPending && verification.provider === 'TENCENT_FACEID' && Boolean(verification.bizToken)
            this.setData({
                loading: false,
                verification,
                statusText: STATUS_TEXT[verification.status] || '未提交',
                consentContent: data.consentContent || '',
                consentVersion: data.consentVersion || '',
                faceIdEnabled,
                faceIdMpAppId: data.faceIdMpAppId || '',
                pendingBizToken: isPendingFaceId ? verification.bizToken : '',
                isPending,
                isPendingFaceId,
                isVerified: verification.status === 'VERIFIED',
                isRejected: verification.status === 'REJECTED',
                reviewNote: verification.reviewNote || '',
            })
        } catch (error) {
            this.setData({loading: false})
            wx.showToast({title: error.message, icon: 'none'})
        }
    },

    onFieldInput(event) {
        const field = event.currentTarget.dataset.field
        if (field) {
            this.setData({[field]: event.detail.value})
        }
    },

    onAgreementChange(event) {
        this.setData({agreed: event.detail.value.length > 0})
    },

    async submit() {
        if (this.data.submitting) {
            return
        }
        const realName = this.data.realName.trim()
        const idNumber = this.data.idNumber.trim().toUpperCase()
        if (realName.length < 2) {
            wx.showToast({title: '请填写真实姓名', icon: 'none'})
            return
        }
        if (!/^\d{17}[\dX]$/.test(idNumber)) {
            wx.showToast({title: '请填写有效的 18 位身份证件号码', icon: 'none'})
            return
        }
        if (!this.data.agreed) {
            wx.showToast({title: '请先同意实名核验授权说明', icon: 'none'})
            return
        }
        this.setData({submitting: true})
        try {
            if (this.data.faceIdEnabled) {
                const started = await request('/v1/identity/faceid/start', {
                    method: 'POST',
                    data: {
                        realName,
                        idNumber,
                        consent: true,
                        consentVersion: this.data.consentVersion,
                    },
                })
                const bizToken = started.bizToken || ''
                const mpAppId = started.mpAppId || this.data.faceIdMpAppId
                this.setData({pendingBizToken: bizToken})
                this.launchTencentFaceId(mpAppId, bizToken, started.verifyUrl)
                await this.loadVerification()
                return
            }
            await request('/v1/identity/verification', {
                method: 'POST',
                data: {
                    realName,
                    idNumber,
                    consent: true,
                    consentVersion: this.data.consentVersion,
                },
            })
            wx.showToast({title: '已提交，等待核验', icon: 'success'})
            this.setData({realName: '', idNumber: '', agreed: false})
            await this.loadVerification()
        } catch (error) {
            wx.showToast({title: error.message, icon: 'none'})
        } finally {
            this.setData({submitting: false})
        }
    },

    launchTencentFaceId(appId, bizToken, verifyUrl) {
        if (appId && wx.navigateToMiniProgram) {
            wx.navigateToMiniProgram({
                appId,
                path: `pages/index/index?bizToken=${encodeURIComponent(bizToken)}`,
                extraData: {bizToken},
                fail: () => {
                    if (verifyUrl) {
                        wx.setClipboardData({
                            data: verifyUrl,
                            success: () => wx.showToast({title: '已复制慧眼核身链接，请在浏览器打开完成认证', icon: 'none'}),
                        })
                    }
                },
            })
            return
        }
        if (verifyUrl) {
            wx.setClipboardData({
                data: verifyUrl,
                success: () => wx.showToast({title: '已复制慧眼核身链接，完成后返回查询结果', icon: 'none'}),
            })
        }
    },

    relaunchFaceId() {
        const verification = this.data.verification || {}
        const bizToken = this.data.pendingBizToken || verification.bizToken
        if (!bizToken) {
            return
        }
        this.launchTencentFaceId(this.data.faceIdMpAppId, bizToken, verification.faceVerifyUrl)
    },

    async queryFaceIdResult(silent = false) {
        if (this.data.checkingFaceId) {
            return
        }
        const bizToken = this.data.pendingBizToken || (this.data.verification && this.data.verification.bizToken) || ''
        if (!bizToken) {
            await this.loadVerification()
            return
        }
        this.setData({checkingFaceId: true})
        try {
            const res = await request('/v1/identity/faceid/result', {
                method: 'POST',
                data: {bizToken},
            })
            if (res.passed) {
                this.setData({pendingBizToken: ''})
                wx.showToast({title: '腾讯云慧眼核身已通过', icon: 'success'})
            } else if (res.pending) {
                if (!silent) {
                    wx.showToast({title: res.reason || '尚未完成人脸核身', icon: 'none'})
                }
            } else {
                this.setData({pendingBizToken: ''})
                wx.showToast({title: res.reason || '核身未通过，请重试', icon: 'none'})
            }
            await this.loadVerification()
        } catch (error) {
            if (!silent) {
                wx.showToast({title: error.message, icon: 'none'})
            }
            await this.loadVerification()
        } finally {
            this.setData({checkingFaceId: false})
        }
    },
})
