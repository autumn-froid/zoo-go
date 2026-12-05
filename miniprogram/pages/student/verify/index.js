const {request, mediaUrl} = require('../../../utils/api')
const {money, tapFeedback} = require('../../../utils/format')

const MENU = [
    {label: '常驻区域与接单半径', desc: '设置接单范围'},
    {label: '空闲时段设置', desc: '工作日 18:00 后 / 周末'},
    {label: '服务承诺与履约规范', desc: '到场签到、照护清单、照片凭证'},
    {label: '隐私与授权管理', desc: '门牌限时开放与访问留痕'},
    {label: '违规申诉与客服', desc: '订单异常与争议处理'},
]

const dateText = (value) => {
    if (!value) {
        return ''
    }
    const date = new Date(value)
    if (!Number.isFinite(date.getTime())) {
        return ''
    }
    return `${date.getFullYear()}-${String(date.getMonth() + 1).padStart(2, '0')}-${String(date.getDate()).padStart(2, '0')}`
}

Page({
    data: {
        loading: true,
        student: null,
        identity: null,
        identityVerified: false,
        identityStatusText: '接单前须完成',
        availableText: '0',
        initial: '宠',
        realNameInput: '',
        schoolInput: '',
        studentNoInput: '',
        majorInput: '',
        enrollmentYearInput: '',
        chsiCodeInput: '',
        agreed: false,
        isPending: false,
        isRejected: false,
        isExpired: false,
        canSubmit: false,
        reviewNote: '',
        expiresText: '',
        submitting: false,
        showChsiSheet: false,
        menu: MENU,
    },

    onShow() {
        this.loadProfile()
    },

    onPullDownRefresh() {
        this.loadProfile().finally(() => wx.stopPullDownRefresh())
    },

    async loadProfile() {
        try {
            const [student, earnings, identity] = await Promise.all([
                request('/v1/student/profile'),
                request('/v1/student/earnings'),
                request('/v1/identity/verification'),
            ])
            const verification = identity.verification || {}
            const identityVerified = verification.status === 'VERIFIED'
            const identityStatusText = identityVerified
                ? `已认证 · ${verification.idNumberMasked || '18+ 已核验'}`
                : verification.status === 'PENDING'
                    ? '实名资料审核中'
                    : verification.status === 'REJECTED'
                        ? '上次未通过，点此重新提交'
                        : '18+ 成年人均可实名接单'
            this.setData({
                loading: false,
                student: {...student, avatar: mediaUrl(student.avatar)},
                initial: (student.name || '宠').slice(0, 1),
                schoolInput: student.school || '',
                isPending: student.verificationStatus === 'PENDING',
                isRejected: student.verificationStatus === 'REJECTED',
                isExpired: student.verificationStatus === 'EXPIRED',
                canSubmit: !student.verified && student.verificationStatus !== 'PENDING',
                reviewNote: student.verificationNote || '',
                expiresText: dateText(student.verificationExpiresAt),
                availableText: money(earnings.availableFen),
                identity: verification,
                identityVerified,
                identityStatusText,
                menu: MENU.map((item) => {
                    if (item.label === '常驻区域与接单半径') {
                        return {...item, desc: `当前定位周边 · 约 ${student.serviceRadiusKm}km 内`}
                    }
                    return item
                }),
            })
        } catch (error) {
            this.setData({loading: false})
            wx.showToast({title: error.message, icon: 'none'})
        }
    },

    switchOwner() {
        tapFeedback()
        wx.reLaunch({url: '/pages/owner/home/index'})
    },

    goProfile() {
        wx.navigateTo({url: '/pages/profile/index'})
    },

    goIdentity() {
        tapFeedback()
        wx.navigateTo({url: '/pages/identity/index'})
    },

    openChsiSheet() {
        tapFeedback()
        this.setData({showChsiSheet: true})
    },

    closeChsiSheet() {
        this.setData({showChsiSheet: false})
    },

    onFieldInput(event) {
        const field = event.currentTarget.dataset.field
        if (field) {
            this.setData({[field]: event.detail.value})
        }
    },

    toggleAgreed() {
        tapFeedback()
        this.setData({agreed: !this.data.agreed})
    },

    showVerificationHelp() {
        wx.showModal({
            title: '获取学籍在线验证码',
            content: '登录学信网，申请《教育部学籍在线验证报告》。打开报告后，填写报告中的在线验证码，并确保报告在审核期间有效。',
            confirmText: '复制网址',
            confirmColor: '#4E8A6E',
            success: (result) => {
                if (result.confirm) {
                    wx.setClipboardData({data: 'https://www.chsi.com.cn/xlcx/'})
                }
            },
        })
    },

    async submitVerification() {
        const realName = this.data.realNameInput.trim()
        const school = this.data.schoolInput.trim()
        const studentNo = this.data.studentNoInput.trim()
        const major = this.data.majorInput.trim()
        const chsiCode = this.data.chsiCodeInput.trim()
        const enrollmentYear = Number(this.data.enrollmentYearInput)
        if (realName.length < 2) {
            wx.showToast({title: '请填写真实姓名', icon: 'none'})
            return
        }
        if (!school) {
            wx.showToast({title: '请填写就读高校', icon: 'none'})
            return
        }
        if (studentNo.length < 4) {
            wx.showToast({title: '请填写有效学号', icon: 'none'})
            return
        }
        if (!Number.isInteger(enrollmentYear) || enrollmentYear < 1980 || enrollmentYear > new Date().getFullYear()) {
            wx.showToast({title: '请填写有效入学年份', icon: 'none'})
            return
        }
        if (chsiCode.length < 6) {
            wx.showToast({title: '请填写学信网在线验证码', icon: 'none'})
            return
        }
        if (!this.data.agreed) {
            wx.showToast({title: '请先勾选同意核验', icon: 'none'})
            return
        }
        if (this.data.submitting) {
            return
        }
        this.setData({submitting: true})
        try {
            await request('/v1/student/verification', {
                method: 'POST',
                data: {realName, school, studentNo, major, enrollmentYear, chsiCode},
            })
            wx.showToast({title: '已提交，等待审核', icon: 'success'})
            this.setData({showChsiSheet: false})
            await this.loadProfile()
        } catch (error) {
            wx.showToast({title: error.message, icon: 'none'})
        } finally {
            this.setData({submitting: false})
        }
    },

    onMenu() {
        wx.showToast({title: '更多偏好设置即将上线', icon: 'none'})
    },

    noop() {},
})
