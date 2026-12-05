const {mediaUrl} = require('./api')
const {getMoodTheme, formatDateStamp} = require('./moment-card')

const STATUS_META = {
    BIDDING: {text: '竞价中', tone: 'primary'},
    PENDING_PAYMENT: {text: '待付款', tone: 'accent'},
    BOOKED: {text: '已预约', tone: 'secondary'},
    IN_SERVICE: {text: '服务中', tone: 'secondary'},
    PENDING_CONFIRM: {text: '待验收', tone: 'accent'},
    REFUNDING: {text: '退款中', tone: 'accent'},
    COMPLETED: {text: '已完成', tone: 'secondary'},
    SETTLED: {text: '已结算', tone: 'neutral'},
    DISPUTED: {text: '争议冻结中', tone: 'danger'},
    REFUNDED: {text: '已退款', tone: 'neutral'},
    CANCELLED: {text: '已取消', tone: 'neutral'},
    EXPIRED: {text: '已过期', tone: 'neutral'},
    NOT_READY: {text: '渠道托管中', tone: 'secondary'},
    ELIGIBLE: {text: '待结算打款', tone: 'accent'},
    ON_HOLD: {text: '争议冻结', tone: 'danger'},
    PAID: {text: '已支付', tone: 'secondary'},
    PAID_LATE: {text: '超时支付待退款', tone: 'accent'},
    PREPARING: {text: '支付准备中', tone: 'accent'},
    PREPARED: {text: '待微信支付', tone: 'accent'},
    CLOSED: {text: '支付已关闭', tone: 'neutral'},
    REQUESTED: {text: '退款待审核', tone: 'accent'},
    PROCESSING: {text: '退款处理中', tone: 'accent'},
    SUCCESS: {text: '退款成功', tone: 'secondary'},
    FAILED: {text: '处理失败', tone: 'neutral'},
    REJECTED: {text: '退款已驳回', tone: 'neutral'},
    UNPAID: {text: '待支付', tone: 'accent'},
}

const money = (fen) => {
    const value = Number(fen || 0) / 100
    return Number.isInteger(value) ? String(value) : value.toFixed(2)
}

const fmtTime = (seconds) => {
    const total = Math.max(0, Number(seconds) || 0)
    const minutes = Math.floor(total / 60)
    const secs = Math.floor(total % 60)
    return `${String(minutes).padStart(2, '0')}:${String(secs).padStart(2, '0')}`
}

const formatClock = (value) => {
    if (!value) {
        return ''
    }
    const date = new Date(value)
    if (!Number.isFinite(date.getTime())) {
        return ''
    }
    return `${String(date.getHours()).padStart(2, '0')}:${String(date.getMinutes()).padStart(2, '0')}`
}

const formatDurationText = (seconds) => {
    const total = Math.max(0, Math.floor(Number(seconds) || 0))
    if (total === 0) {
        return '刚到场'
    }
    if (total < 60) {
        return `${total} 秒`
    }
    const mins = Math.floor(total / 60)
    const secs = total % 60
    if (secs === 0 || mins >= 60) {
        return `${mins} 分钟`
    }
    return `${mins} 分 ${secs} 秒`
}

const BADGE_LABELS = {
    IDENTITY_VERIFIED: '实名核验',
    COLLEGE_VERIFIED: '高校学籍徽章',
    EARLY_BIRD: '早鸟宠护师',
    GOLD_SITTER: '金牌宠护师',
}

const decorateFulfillment = (task) => {
    const raw = task.fulfillment
    const photos = (task.photos || []).map(mediaUrl)
    if (!raw) {
        return null
    }
    const arrivePhotoUrl = raw.arrivePhoto ? mediaUrl(raw.arrivePhoto) : ''
    const leavePhotoUrl = raw.leavePhoto ? mediaUrl(raw.leavePhoto) : ''
    const processPhotoUrls = (raw.processPhotos && raw.processPhotos.length ? raw.processPhotos.map(mediaUrl) : photos)
    const durationSeconds = Math.max(0, Number(raw.durationSeconds || 0))
    const minDurationSeconds = Math.max(60, Number(raw.minDurationSeconds || 1200))
    const checklistDone = Array.isArray(raw.checklistDone) ? raw.checklistDone : []
    const checklistDoneMap = {}
    for (const item of checklistDone) {
        checklistDoneMap[item] = true
    }
    const checklistStatus = (task.checklist || []).map((label) => ({
        label,
        done: Boolean(checklistDoneMap[label]) || ['PENDING_CONFIRM', 'COMPLETED', 'SETTLED'].includes(task.status) && checklistDone.length === 0,
    }))
    const allProofPhotos = [arrivePhotoUrl, ...processPhotoUrls, leavePhotoUrl].filter(Boolean)
    return {
        ...raw,
        arrivePhotoUrl,
        leavePhotoUrl,
        processPhotoUrls,
        allProofPhotos,
        arrivedTimeText: formatClock(raw.arrivedAt),
        leftTimeText: formatClock(raw.leftAt),
        arriveDistanceText: raw.arriveDistanceM > 0 ? `${raw.arriveDistanceM}m` : '≤500m 现场',
        leaveDistanceText: raw.leaveDistanceM > 0 ? `${raw.leaveDistanceM}m` : '≤500m 现场',
        durationSeconds,
        minDurationSeconds,
        minDurationMinutes: Math.max(1, Math.round(minDurationSeconds / 60)),
        durationText: formatDurationText(durationSeconds),
        checklistDone,
        checklistStatus,
        checklistDoneCount: checklistStatus.filter((i) => i.done).length,
        checklistTotalCount: checklistStatus.length,
        hasAnyProof: Boolean(raw.arrivedAt || arrivePhotoUrl || processPhotoUrls.length || leavePhotoUrl),
    }
}

const decorateTask = (task) => {
    const meta = STATUS_META[task.status] || {text: task.status, tone: 'neutral'}
    const refundMeta = task.refund ? (STATUS_META[task.refund.status] || {text: task.refund.status, tone: 'neutral'}) : null
    const settleMeta = task.settlement ? (STATUS_META[task.settlement.status] || {text: task.settlement.status, tone: 'neutral'}) : null
    const services = task.services || []
    const isWalking = task.serviceCategory === 'WALKING'
    const visitDays = Number(task.visitDays || 1)
    const fulfillment = decorateFulfillment(task)
    return {
        ...task,
        pet: {
            ...(task.pet || {}),
            image: mediaUrl(task.pet && task.pet.image),
        },
        photos: (task.photos || []).map(mediaUrl),
        fulfillment,
        isWalking,
        categoryLabel: isWalking ? '上门遛狗' : '上门喂养',
        visitDays,
        visitDaysText: visitDays > 1 ? `连约 ${visitDays} 天` : '单日服务',
        statusText: meta.text,
        statusClass: `status-${meta.tone}`,
        budgetText: money(task.budgetFen),
        priceText: money(task.priceFen),
        servicesText: services.join(' · '),
        servicesInline: services.join('、'),
        serviceTitle: isWalking
            ? `上门遛狗${task.walkDurationMinutes ? ` ${task.walkDurationMinutes}分钟` : ''}`
            : (services.length ? `${services[0]}等${services.length}项` : '上门照护'),
        distanceText: task.distanceKm !== undefined && task.distanceKm !== null ? Number(task.distanceKm).toFixed(1) : '',
        remainingText: fmtTime(task.remainingSec),
        payRemainingText: fmtTime(task.payRemainingSec),
        winnerName: task.winner ? task.winner.name : '',
        winnerAvatar: task.winner ? task.winner.avatar : '',
        orderStatusText: task.order ? (STATUS_META[task.order.status] || {text: task.order.status}).text : '',
        paymentStatusText: task.order && task.order.paymentStatus ? (STATUS_META[task.order.paymentStatus] || {text: task.order.paymentStatus}).text : '',
        baseAmountText: task.order ? money(task.order.baseAmountFen || task.order.amountFen) : money(task.priceFen),
        ownerFeeText: task.order ? money(task.order.ownerFeeFen || 0) : '0',
        sitterFeeText: task.order ? money(task.order.sitterFeeFen || 0) : '0',
        amountText: task.order ? money(task.order.amountFen) : money(task.priceFen),
        feeText: task.order ? money(task.order.feeFen) : '',
        studentReceiveText: task.order ? money(task.order.studentFen) : '',
        settlementStatusText: settleMeta ? settleMeta.text : '',
        settlementStatusClass: settleMeta ? `status-${settleMeta.tone}` : '',
        hasOrder: Boolean(task.order),
        refundStatusText: refundMeta ? refundMeta.text : '',
        refundStatusClass: refundMeta ? `status-${refundMeta.tone}` : '',
        refundAmountText: task.refund ? money(task.refund.amountFen) : '',
        canRefund: task.status === 'BOOKED' && task.order && task.order.status === 'PAID' && !task.refund,
        canDispute: ['BOOKED', 'IN_SERVICE', 'PENDING_CONFIRM', 'COMPLETED'].includes(task.status) && !task.dispute,
        canPay: task.status === 'PENDING_PAYMENT',
        isFulfilling: ['BOOKED', 'IN_SERVICE', 'PENDING_CONFIRM', 'DISPUTED'].includes(task.status),
        isDone: ['COMPLETED', 'SETTLED'].includes(task.status),
    }
}

const decorateBid = (bid) => ({
    ...bid,
    student: {
        ...bid.student,
        avatar: mediaUrl(bid.student.avatar),
    },
    priceText: money(bid.priceFen),
    distanceText: Number(bid.student.distanceKm || 0).toFixed(1),
    ratingText: Number(bid.student.rating || 0).toFixed(1),
    avatar: mediaUrl(bid.student.avatar),
})

const tapFeedback = () => {
    if (wx.vibrateShort) {
        wx.vibrateShort({type: 'light'})
    }
}

const relativeTime = (value) => {
    const time = new Date(value).getTime()
    if (!Number.isFinite(time)) {
        return ''
    }
    const seconds = Math.max(0, Math.floor((Date.now() - time) / 1000))
    if (seconds < 60) {
        return '刚刚'
    }
    if (seconds < 3600) {
        return `${Math.floor(seconds / 60)} 分钟前`
    }
    if (seconds < 86400) {
        return `${Math.floor(seconds / 3600)} 小时前`
    }
    if (seconds < 7 * 86400) {
        return `${Math.floor(seconds / 86400)} 天前`
    }
    const date = new Date(value)
    return `${date.getMonth() + 1}月${date.getDate()}日`
}

const decoratePost = (post) => {
    const author = post.author || {}
    const moderationStatus = post.moderationStatus || 'APPROVED'
    const statusText = moderationStatus === 'PENDING' ? '审核中'
        : moderationStatus === 'MACHINE_REVIEWING' ? '机审中'
            : moderationStatus === 'REJECTED' ? '未通过' : ''
    const statusClass = moderationStatus === 'MACHINE_REVIEWING' ? 'machine-reviewing' : moderationStatus.toLowerCase()
    const moodTheme = getMoodTheme(post.mood)
    const dateStamp = formatDateStamp(post.createdAt)
    return {
        ...post,
        mood: moodTheme.code,
        moodName: moodTheme.name,
        moodStamp: moodTheme.stamp,
        moodBg: moodTheme.bg,
        moodAccent: moodTheme.accent,
        moodAccentSoft: moodTheme.accentSoft,
        moodIcon: moodTheme.icon,
        moodPrompt: moodTheme.prompt,
        dateStamp,
        visibility: post.visibility || 'PUBLIC',
        isPrivate: (post.visibility || 'PUBLIC') === 'PRIVATE',
        hugCount: Number(post.hugCount || 0),
        huggedByMe: Boolean(post.huggedByMe),
        moderationStatus,
        statusText,
        statusClass,
        author: {
            ...author,
            avatarUrl: mediaUrl(author.avatar),
            initial: (author.name || '宠').slice(0, 1),
            verified: Boolean(author.ownerVerified || author.studentVerified),
        },
        images: (post.images || []).map((raw) => ({
            path: String(raw).split('?')[0],
            url: mediaUrl(raw),
        })),
        timeText: relativeTime(post.createdAt),
    }
}

module.exports = {
    STATUS_META,
    BADGE_LABELS,
    money,
    fmtTime,
    formatClock,
    formatDurationText,
    decorateTask,
    decorateBid,
    decoratePost,
    relativeTime,
    tapFeedback,
}
