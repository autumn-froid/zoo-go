const MOOD_LIST = [
    {
        code: 'BIRTHDAY',
        name: '生日',
        stamp: '岁岁平安',
        bg: '#FBF2DF',
        cardBg: '#FFFDF9',
        accent: '#C47B2B',
        accentSoft: '#F8E7C6',
        ink: '#4A3620',
        icon: '/assets/icons/mood-birthday.svg',
        prompt: '祝小家伙岁岁平安，罐罐自由',
        placeholder: '写下今年生日最可爱的小瞬间吧…',
        milestoneLabel: '毛孩子几岁啦？（选填）',
        milestonePlaceholder: '比如：2 岁啦',
        sharePrefix: '岁岁平安',
    },
    {
        code: 'ANNIVERSARY',
        name: '纪念日',
        stamp: '相伴纪念',
        bg: '#F8ECE9',
        cardBg: '#FFFDF9',
        accent: '#B46A61',
        accentSoft: '#F3DDD9',
        ink: '#4D2F2C',
        icon: '/assets/icons/mood-anniversary.svg',
        prompt: '谢谢你来到我的生活里',
        placeholder: '记下和毛孩子相遇或相伴的纪念日吧…',
        milestoneLabel: '相伴多久啦？（选填）',
        milestonePlaceholder: '比如：回家第 365 天',
        sharePrefix: '相伴纪念',
    },
    {
        code: 'HAPPY',
        name: '快乐',
        stamp: '撒欢时刻',
        bg: '#FDF0E8',
        cardBg: '#FFFDF9',
        accent: '#DF7A4B',
        accentSoft: '#FADFD0',
        ink: '#4F3021',
        icon: '/assets/icons/mood-happy.svg',
        prompt: '今天也被毛孩子治愈啦',
        placeholder: '记下今天毛孩子让你笑出声的小事…',
        sharePrefix: '撒欢时刻',
    },
    {
        code: 'SAD',
        name: '难过',
        stamp: '想念与难过',
        bg: '#F2EFF5',
        cardBg: '#FCFBFD',
        accent: '#7B7189',
        accentSoft: '#E5DFEC',
        ink: '#3C3645',
        icon: '/assets/icons/mood-sad.svg',
        prompt: '把想念和眼泪，安静放在这里',
        placeholder: '慢慢写下想说的话，这里没有评论，也不会被打扰…',
        sharePrefix: '安静的想念',
    },
    {
        code: 'SICK',
        name: '生病',
        stamp: '乖乖养病',
        bg: '#ECF4EF',
        cardBg: '#FCFDFC',
        accent: '#4E8A6E',
        accentSoft: '#D7EBDF',
        ink: '#294235',
        icon: '/assets/icons/mood-sick.svg',
        prompt: '乖乖吃药好好休息，很快会好起来',
        placeholder: '记录今天的照顾与恢复状态，愿毛孩子早日康复…',
        sharePrefix: '早日康复',
    },
    {
        code: 'LOW',
        name: '小低落',
        stamp: '有点小低落',
        bg: '#F1EEE9',
        cardBg: '#FCFBF9',
        accent: '#7D746C',
        accentSoft: '#E5DFD7',
        ink: '#3F3934',
        icon: '/assets/icons/mood-low.svg',
        prompt: '今天慢一点，也没关系的',
        placeholder: '有点累也没关系，摸摸毛孩子记下此刻吧…',
        sharePrefix: '慢一点也没关系',
    },
    {
        code: 'DAILY',
        name: '日常',
        stamp: '平凡日常',
        bg: '#FAF6F0',
        cardBg: '#FFFDF9',
        accent: '#8C7E73',
        accentSoft: '#EFE7DC',
        ink: '#2E2622',
        icon: '/assets/icons/mood-daily.svg',
        prompt: '平淡又可爱的一天',
        placeholder: '拍一张今天的毛孩子，留住平凡的小确幸…',
        sharePrefix: '毛孩子时光',
    },
]

const MOOD_MAP = MOOD_LIST.reduce((acc, item) => {
    acc[item.code] = item
    return acc
}, {})

const getMoodTheme = (code) => MOOD_MAP[(code || 'DAILY').toUpperCase()] || MOOD_MAP.DAILY

const MONTHS_EN = ['JAN', 'FEB', 'MAR', 'APR', 'MAY', 'JUN', 'JUL', 'AUG', 'SEP', 'OCT', 'NOV', 'DEC']

const formatDateStamp = (value) => {
    const d = value ? new Date(value) : new Date()
    if (!Number.isFinite(d.getTime())) {
        return {monthEn: 'TODAY', day: '01', full: '2026.12.05'}
    }
    const yyyy = d.getFullYear()
    const mm = String(d.getMonth() + 1).padStart(2, '0')
    const dd = String(d.getDate()).padStart(2, '0')
    return {
        monthEn: MONTHS_EN[d.getMonth()] || 'DEC',
        day: dd,
        full: `${yyyy}.${mm}.${dd}`,
    }
}

const buildShareTitle = (post) => {
    const theme = getMoodTheme(post.mood)
    const petPart = post.petName ? `${post.petName}` : '毛孩子'
    if (post.mood === 'BIRTHDAY') {
        return `${petPart}${post.milestoneText ? ' ' + post.milestoneText : '生日快乐'} · ${theme.stamp}`
    }
    if (post.mood === 'ANNIVERSARY') {
        return `和${petPart}${post.milestoneText ? ' ' + post.milestoneText : '的纪念日'} · ${theme.stamp}`
    }
    if (post.mood === 'SICK') {
        return `${petPart}乖乖养病中 · 祝早日康复`
    }
    if (post.mood === 'SAD') {
        return `记录一份关于${petPart}的想念`
    }
    if (post.mood === 'LOW') {
        return `有点小低落，幸好有${petPart}陪着`
    }
    const snippet = (post.content || '').trim().slice(0, 18)
    return snippet ? `${petPart}的时光卡｜${snippet}` : `${petPart}的时光纪念卡 · ${theme.stamp}`
}

function roundRectPath(ctx, x, y, w, h, r) {
    const radius = Math.min(r, w / 2, h / 2)
    ctx.beginPath()
    ctx.moveTo(x + radius, y)
    ctx.arcTo(x + w, y, x + w, y + h, radius)
    ctx.arcTo(x + w, y + h, x, y + h, radius)
    ctx.arcTo(x, y + h, x, y, radius)
    ctx.arcTo(x, y, x + w, y, radius)
    ctx.closePath()
}

function drawPawMark(ctx, cx, cy, scale, color) {
    ctx.save()
    ctx.fillStyle = color
    // Main pad
    ctx.beginPath()
    ctx.ellipse(cx, cy + 4 * scale, 7.5 * scale, 5.8 * scale, 0, 0, Math.PI * 2)
    ctx.fill()
    // Four toes
    const toes = [
        [-7.6, -4.4],
        [-2.8, -8.2],
        [2.8, -8.2],
        [7.6, -4.4],
    ]
    for (const [dx, dy] of toes) {
        ctx.beginPath()
        ctx.arc(cx + dx * scale, cy + dy * scale, 2.7 * scale, 0, Math.PI * 2)
        ctx.fill()
    }
    ctx.restore()
}

function wrapTextLines(ctx, text, maxWidth, maxLines) {
    const raw = String(text || '').replace(/\r/g, '').trim()
    if (!raw) {
        return []
    }
    const paragraphs = raw.split('\n')
    const lines = []
    for (const para of paragraphs) {
        let current = ''
        for (const ch of Array.from(para)) {
            const test = current + ch
            if (ctx.measureText(test).width > maxWidth && current) {
                lines.push(current)
                current = ch
                if (lines.length >= maxLines) {
                    break
                }
            } else {
                current = test
            }
        }
        if (current && lines.length < maxLines) {
            lines.push(current)
        }
        if (lines.length >= maxLines) {
            break
        }
    }
    if (lines.length === maxLines) {
        const last = lines[maxLines - 1]
        const totalChars = lines.join('').length
        if (raw.replace(/\n/g, '').length > totalChars && last.length > 2) {
            lines[maxLines - 1] = `${last.slice(0, -1)}…`
        }
    }
    return lines
}

function loadCanvasImage(canvas, src) {
    return new Promise((resolve) => {
        if (!src) {
            resolve(null)
            return
        }
        const mount = (localPath) => {
            const img = canvas.createImage()
            img.onload = () => resolve(img)
            img.onerror = () => resolve(null)
            img.src = localPath
        }
        if (/^https?:\/\//i.test(src)) {
            wx.getImageInfo({
                src,
                success: (res) => mount(res.path),
                fail: () => resolve(null),
            })
            return
        }
        mount(src)
    })
}

function drawCoverImage(ctx, img, x, y, w, h, radius) {
    if (!img) {
        return
    }
    ctx.save()
    roundRectPath(ctx, x, y, w, h, radius)
    ctx.clip()
    const iw = img.width || w
    const ih = img.height || h
    const scale = Math.max(w / iw, h / ih)
    const dw = iw * scale
    const dh = ih * scale
    const dx = x + (w - dw) / 2
    const dy = y + (h - dh) / 2
    ctx.drawImage(img, dx, dy, dw, dh)
    ctx.restore()
}

/**
 * Render 3:4 High-Res Keepsake Postcard Poster (750 x 1040) on WeChat Canvas 2D
 * style: 'mood' | 'polaroid' | 'letter'
 */
async function renderPosterCard(canvas, post, options = {}) {
    const W = 750
    const H = 1040
    canvas.width = W
    canvas.height = H
    const ctx = canvas.getContext('2d')
    const theme = getMoodTheme(post.mood)
    const style = options.style || 'mood'
    const showFooter = options.showFooter !== false
    const dateStamp = formatDateStamp(post.createdAt)

    // 1. Background paper
    const paperBg = style === 'polaroid' ? '#FAF6F0' : style === 'letter' ? '#FFFDF9' : theme.bg
    ctx.fillStyle = paperBg
    ctx.fillRect(0, 0, W, H)

    // Soft inner stationery frame
    const pad = 38
    const innerX = pad
    const innerY = pad
    const innerW = W - pad * 2
    const innerH = H - pad * 2

    ctx.save()
    roundRectPath(ctx, innerX, innerY, innerW, innerH, 38)
    ctx.fillStyle = style === 'letter' ? theme.bg : '#FFFDF9'
    ctx.shadowColor = 'rgba(72, 54, 40, 0.08)'
    ctx.shadowBlur = 28
    ctx.shadowOffsetY = 10
    ctx.fill()
    ctx.restore()

    if (style === 'letter') {
        ctx.save()
        roundRectPath(ctx, innerX + 16, innerY + 16, innerW - 32, innerH - 32, 28)
        ctx.strokeStyle = theme.accentSoft
        ctx.lineWidth = 2
        ctx.stroke()
        ctx.restore()
    }

    // 2. Top Date Stamp & Mood Pill
    const contentX = innerX + 40
    const contentW = innerW - 80
    const headerY = innerY + 46

    ctx.fillStyle = theme.accent
    ctx.font = '700 24px -apple-system, "PingFang SC", sans-serif'
    ctx.textBaseline = 'top'
    ctx.fillText(`${dateStamp.monthEn} ${dateStamp.day}`, contentX, headerY)

    ctx.fillStyle = '#9A8D84'
    ctx.font = '500 21px -apple-system, "PingFang SC", sans-serif'
    ctx.fillText(dateStamp.full, contentX, headerY + 32)

    // Mood stamp badge on top right
    const badgeLabel = post.milestoneText
        ? `${theme.stamp} · ${post.milestoneText}`
        : theme.stamp
    ctx.font = '600 22px -apple-system, "PingFang SC", sans-serif'
    const badgeTextW = ctx.measureText(badgeLabel).width
    const badgeW = Math.min(340, badgeTextW + 52)
    const badgeH = 50
    const badgeX = contentX + contentW - badgeW
    const badgeY = headerY + 2

    ctx.save()
    roundRectPath(ctx, badgeX, badgeY, badgeW, badgeH, 25)
    ctx.fillStyle = theme.accentSoft
    ctx.fill()
    ctx.fillStyle = theme.accent
    ctx.textBaseline = 'middle'
    ctx.fillText(badgeLabel, badgeX + 26, badgeY + badgeH / 2 + 1)
    ctx.restore()

    // Subtle hairline under header
    ctx.strokeStyle = 'rgba(111, 99, 91, 0.12)'
    ctx.lineWidth = 1.5
    ctx.beginPath()
    ctx.moveTo(contentX, headerY + 74)
    ctx.lineTo(contentX + contentW, headerY + 74)
    ctx.stroke()

    // Load up to 3 images
    const rawImages = (post.images || []).slice(0, 3).map((item) => (typeof item === 'string' ? item : item.url))
    const loaded = (await Promise.all(rawImages.map((src) => loadCanvasImage(canvas, src)))).filter(Boolean)

    let cursorY = headerY + 102

    if (loaded.length > 0) {
        // Photo layout (single polaroid or multi-photo collage)
        const photoH = 448
        if (loaded.length === 1) {
            // Subtle polaroid matte frame
            ctx.save()
            roundRectPath(ctx, contentX, cursorY, contentW, photoH, 26)
            ctx.fillStyle = theme.bg
            ctx.fill()
            ctx.restore()
            drawCoverImage(ctx, loaded[0], contentX, cursorY, contentW, photoH, 26)
        } else if (loaded.length === 2) {
            const gap = 14
            const halfW = (contentW - gap) / 2
            drawCoverImage(ctx, loaded[0], contentX, cursorY, halfW, photoH, 24)
            drawCoverImage(ctx, loaded[1], contentX + halfW + gap, cursorY, halfW, photoH, 24)
        } else {
            const gap = 14
            const leftW = Math.round(contentW * 0.6)
            const rightW = contentW - leftW - gap
            const rightH = (photoH - gap) / 2
            drawCoverImage(ctx, loaded[0], contentX, cursorY, leftW, photoH, 24)
            drawCoverImage(ctx, loaded[1], contentX + leftW + gap, cursorY, rightW, rightH, 20)
            drawCoverImage(ctx, loaded[2], contentX + leftW + gap, cursorY + rightH + gap, rightW, rightH, 20)
            const extra = (post.images || []).length - 3
            if (extra > 0) {
                ctx.save()
                roundRectPath(ctx, contentX + leftW + gap, cursorY + rightH + gap, rightW, rightH, 20)
                ctx.fillStyle = 'rgba(46, 38, 34, 0.42)'
                ctx.fill()
                ctx.fillStyle = '#FFFDF9'
                ctx.font = '700 32px -apple-system, "PingFang SC", sans-serif'
                ctx.textAlign = 'center'
                ctx.textBaseline = 'middle'
                ctx.fillText(`+${extra}`, contentX + leftW + gap + rightW / 2, cursorY + rightH + gap + rightH / 2)
                ctx.restore()
            }
        }
        cursorY += photoH + 34

        // Pet identity line
        const petTitle = post.petName
            ? (post.petBreed ? `${post.petName} · ${post.petBreed}` : post.petName)
            : (post.author && post.author.name ? `${post.author.name} 的毛孩子` : '毛孩子时光')
        ctx.fillStyle = '#2E2622'
        ctx.font = '700 30px -apple-system, "PingFang SC", sans-serif'
        ctx.textAlign = 'left'
        ctx.textBaseline = 'top'
        ctx.fillText(petTitle, contentX, cursorY)
        cursorY += 46

        // Main journal text (up to 4 lines)
        const bodyText = (post.content || '').trim() || theme.prompt
        ctx.fillStyle = '#5E534B'
        ctx.font = '400 26px -apple-system, "PingFang SC", sans-serif'
        const lines = wrapTextLines(ctx, bodyText, contentW, 4)
        for (const line of lines) {
            ctx.fillText(line, contentX, cursorY)
            cursorY += 42
        }
    } else {
        // Pure Text Stationery Letter Layout (especially dignified for Sad / Low / Diary)
        const letterY = cursorY + 24
        const letterH = 620
        ctx.save()
        roundRectPath(ctx, contentX, letterY, contentW, letterH, 30)
        ctx.fillStyle = style === 'letter' ? '#FFFDF9' : theme.bg
        ctx.fill()
        ctx.restore()

        // Delicate opening quote mark
        ctx.fillStyle = theme.accent
        ctx.globalAlpha = 0.28
        ctx.font = '700 112px Georgia, serif'
        ctx.textBaseline = 'top'
        ctx.fillText('“', contentX + 34, letterY + 18)
        ctx.globalAlpha = 1

        // Spacious editorial text
        const bodyText = (post.content || '').trim() || theme.prompt
        ctx.fillStyle = theme.ink || '#2E2622'
        ctx.font = '500 31px -apple-system, "PingFang SC", sans-serif'
        const lines = wrapTextLines(ctx, bodyText, contentW - 84, 7)
        let textY = letterY + 116
        for (const line of lines) {
            ctx.fillText(line, contentX + 42, textY)
            textY += 54
        }

        // Signature at bottom right of stationery card
        const sig = post.petName
            ? `—— 记于 ${dateStamp.full} · 与${post.petName}`
            : `—— 记于 ${dateStamp.full} · ${theme.stamp}`
        ctx.fillStyle = theme.accent
        ctx.font = '500 23px -apple-system, "PingFang SC", sans-serif'
        ctx.textAlign = 'right'
        ctx.fillText(sig, contentX + contentW - 40, letterY + letterH - 58)
        ctx.textAlign = 'left'
    }

    // 3. Keepsake Footer
    const footY = innerY + innerH - 86
    ctx.save()
    ctx.strokeStyle = 'rgba(111, 99, 91, 0.16)'
    ctx.lineWidth = 1.5
    ctx.setLineDash([6, 6])
    ctx.beginPath()
    ctx.moveTo(contentX, footY)
    ctx.lineTo(contentX + contentW, footY)
    ctx.stroke()
    ctx.restore()

    drawPawMark(ctx, contentX + 16, footY + 42, 1.05, theme.accent)

    ctx.fillStyle = '#6F635B'
    ctx.font = '600 22px -apple-system, "PingFang SC", sans-serif'
    ctx.textBaseline = 'middle'
    ctx.fillText(showFooter ? '邻宠到家 · 毛孩子时光册' : theme.prompt, contentX + 42, footY + 42)

    ctx.fillStyle = '#9A8D84'
    ctx.font = '500 20px -apple-system, "PingFang SC", sans-serif'
    ctx.textAlign = 'right'
    ctx.fillText(showFooter ? '记录毛孩子的每一刻' : dateStamp.full, contentX + contentW, footY + 42)
    ctx.textAlign = 'left'

    return new Promise((resolve, reject) => {
        wx.canvasToTempFilePath({
            canvas,
            width: W,
            height: H,
            destWidth: W * 2,
            destHeight: H * 2,
            fileType: 'png',
            success: (res) => resolve(res.tempFilePath),
            fail: reject,
        })
    })
}

/**
 * Render 5:4 WeChat Chat Share Card (500 x 400) for onShareAppMessage imageUrl
 */
async function renderShareCard54(canvas, post) {
    const W = 500
    const H = 400
    canvas.width = W
    canvas.height = H
    const ctx = canvas.getContext('2d')
    const theme = getMoodTheme(post.mood)
    const dateStamp = formatDateStamp(post.createdAt)

    ctx.fillStyle = theme.bg
    ctx.fillRect(0, 0, W, H)

    const firstRaw = (post.images || [])[0]
    const firstSrc = firstRaw ? (typeof firstRaw === 'string' ? firstRaw : firstRaw.url) : ''
    const img = firstSrc ? await loadCanvasImage(canvas, firstSrc) : null

    if (img) {
        drawCoverImage(ctx, img, 18, 18, W - 36, 274, 20)
        // Bottom warm strip
        ctx.save()
        roundRectPath(ctx, 18, 304, W - 36, 78, 18)
        ctx.fillStyle = '#FFFDF9'
        ctx.fill()
        ctx.restore()

        drawPawMark(ctx, 44, 343, 0.85, theme.accent)
        const title = post.petName ? `${post.petName} · ${theme.stamp}` : theme.stamp
        ctx.fillStyle = '#2E2622'
        ctx.font = '700 22px -apple-system, "PingFang SC", sans-serif'
        ctx.textBaseline = 'middle'
        ctx.fillText(title, 66, 334)

        const sub = post.milestoneText || dateStamp.full
        ctx.fillStyle = '#6F635B'
        ctx.font = '500 18px -apple-system, "PingFang SC", sans-serif'
        ctx.fillText(sub, 66, 360)

        // Right mini mood pill
        ctx.fillStyle = theme.accent
        ctx.font = '600 18px -apple-system, "PingFang SC", sans-serif'
        ctx.textAlign = 'right'
        ctx.fillText('邻宠时光卡', W - 36, 344)
        ctx.textAlign = 'left'
    } else {
        // Clean 5:4 stationery quote card
        ctx.save()
        roundRectPath(ctx, 20, 20, W - 40, H - 40, 24)
        ctx.fillStyle = '#FFFDF9'
        ctx.fill()
        ctx.restore()

        ctx.save()
        roundRectPath(ctx, 42, 42, 148, 38, 19)
        ctx.fillStyle = theme.accentSoft
        ctx.fill()
        ctx.fillStyle = theme.accent
        ctx.font = '600 18px -apple-system, "PingFang SC", sans-serif'
        ctx.textBaseline = 'middle'
        ctx.fillText(theme.stamp, 60, 61)
        ctx.restore()

        ctx.fillStyle = '#2E2622'
        ctx.font = '500 24px -apple-system, "PingFang SC", sans-serif'
        ctx.textBaseline = 'top'
        const lines = wrapTextLines(ctx, (post.content || '').trim() || theme.prompt, W - 92, 4)
        let y = 108
        for (const line of lines) {
            ctx.fillText(line, 46, y)
            y += 40
        }

        drawPawMark(ctx, 56, H - 56, 0.85, theme.accent)
        ctx.fillStyle = '#6F635B'
        ctx.font = '600 18px -apple-system, "PingFang SC", sans-serif'
        ctx.textBaseline = 'middle'
        ctx.fillText(post.petName ? `${post.petName} · ${dateStamp.full}` : `邻宠时光册 · ${dateStamp.full}`, 78, H - 56)
    }

    return new Promise((resolve, reject) => {
        wx.canvasToTempFilePath({
            canvas,
            width: W,
            height: H,
            destWidth: W * 2,
            destHeight: H * 2,
            fileType: 'png',
            success: (res) => resolve(res.tempFilePath),
            fail: reject,
        })
    })
}

/**
 * Render Multi-Moment Milestone Keepsake Card (750 x dynamic height) on Canvas 2D
 * style: 'timeline' | 'film' | 'almanac'
 */
async function renderMilestoneCard(canvas, posts, options = {}) {
    const items = (posts || []).slice(0, 6)
    if (!items.length) {
        throw new Error('请至少选择 2 条时光记录')
    }
    // Sort chronologically (oldest -> newest) so the milestone tells a story
    const ordered = items.slice().sort((a, b) => new Date(a.createdAt).getTime() - new Date(b.createdAt).getTime())
    const style = options.style || 'timeline'
    const showFooter = options.showFooter !== false
    const customTitle = (options.title || '').trim()

    // Determine pet name & date range
    const firstPet = ordered.find((p) => p.petName)
    const defaultTitle = firstPet ? `${firstPet.petName} 的时光里程` : '毛孩子的成长里程'
    const title = customTitle || defaultTitle
    const startStamp = formatDateStamp(ordered[0].createdAt)
    const endStamp = formatDateStamp(ordered[ordered.length - 1].createdAt)
    const rangeText = startStamp.full === endStamp.full
        ? startStamp.full
        : `${startStamp.full} — ${endStamp.full}`

    // Collect up to 3 hero photos for film strip mode + 1 thumb per item
    const photoUrls = []
    for (const p of ordered) {
        const raw = (p.images || [])[0]
        const src = raw ? (typeof raw === 'string' ? raw : raw.url) : ''
        photoUrls.push(src)
    }
    const loadedPerItem = await Promise.all(photoUrls.map((src) => (src ? loadCanvasImage(canvas, src) : Promise.resolve(null))))
    const filmHeroImages = loadedPerItem.filter(Boolean).slice(0, 3)

    const W = 750
    const pad = 34
    const innerX = pad
    const innerY = pad
    const innerW = W - pad * 2
    const contentX = innerX + 36
    const contentW = innerW - 72

    const hasFilmStrip = style === 'film' && filmHeroImages.length > 0
    const headerH = hasFilmStrip ? 420 : 216
    const rowH = 166
    const footerH = 112
    const innerH = headerH + ordered.length * rowH + footerH
    const H = innerH + pad * 2

    canvas.width = W
    canvas.height = H
    const ctx = canvas.getContext('2d')

    // 1. Outer paper background
    const outerBg = style === 'almanac' ? '#FBF2DF' : style === 'film' ? '#F3ECE2' : '#FAF6F0'
    ctx.fillStyle = outerBg
    ctx.fillRect(0, 0, W, H)

    // 2. Inner stationery sheet
    ctx.save()
    roundRectPath(ctx, innerX, innerY, innerW, innerH, 36)
    ctx.fillStyle = '#FFFDF9'
    ctx.shadowColor = 'rgba(72, 54, 40, 0.08)'
    ctx.shadowBlur = 28
    ctx.shadowOffsetY = 10
    ctx.fill()
    ctx.restore()

    if (style === 'almanac') {
        ctx.save()
        roundRectPath(ctx, innerX + 14, innerY + 14, innerW - 28, innerH - 28, 26)
        ctx.strokeStyle = 'rgba(196, 123, 43, 0.28)'
        ctx.lineWidth = 2
        ctx.stroke()
        ctx.restore()
    }

    // 3. Header block
    let y = innerY + 42
    // Kicker pill
    ctx.save()
    const kickerText = `时光里程 · 收录 ${ordered.length} 个瞬间`
    ctx.font = '600 21px -apple-system, "PingFang SC", sans-serif'
    const kw = ctx.measureText(kickerText).width + 44
    roundRectPath(ctx, contentX, y, kw, 42, 21)
    ctx.fillStyle = style === 'almanac' ? '#F8E7C6' : '#FDF0E8'
    ctx.fill()
    ctx.fillStyle = style === 'almanac' ? '#A86B22' : '#DF7A4B'
    ctx.textBaseline = 'middle'
    ctx.fillText(kickerText, contentX + 22, y + 21)
    ctx.restore()

    // Main title
    ctx.fillStyle = '#2E2622'
    ctx.font = '700 40px -apple-system, "PingFang SC", sans-serif'
    ctx.textBaseline = 'top'
    ctx.fillText(title.slice(0, 14), contentX, y + 58)

    // Date range & mood summary
    ctx.fillStyle = '#8C7E73'
    ctx.font = '500 22px -apple-system, "PingFang SC", sans-serif'
    ctx.fillText(rangeText, contentX, y + 114)

    // Optional Film Hero Photo Strip
    if (hasFilmStrip) {
        const stripY = y + 156
        const stripH = 196
        const gap = 12
        if (filmHeroImages.length === 1) {
            drawCoverImage(ctx, filmHeroImages[0], contentX, stripY, contentW, stripH, 22)
        } else if (filmHeroImages.length === 2) {
            const halfW = (contentW - gap) / 2
            drawCoverImage(ctx, filmHeroImages[0], contentX, stripY, halfW, stripH, 20)
            drawCoverImage(ctx, filmHeroImages[1], contentX + halfW + gap, stripY, halfW, stripH, 20)
        } else {
            const tileW = (contentW - gap * 2) / 3
            for (let i = 0; i < 3; i += 1) {
                drawCoverImage(ctx, filmHeroImages[i], contentX + i * (tileW + gap), stripY, tileW, stripH, 18)
            }
        }
    }

    // Header divider
    const listStartY = innerY + headerH
    ctx.strokeStyle = 'rgba(111, 99, 91, 0.12)'
    ctx.lineWidth = 1.5
    ctx.beginPath()
    ctx.moveTo(contentX, listStartY - 22)
    ctx.lineTo(contentX + contentW, listStartY - 22)
    ctx.stroke()

    // 4. Vertical Milestone Timeline Entries
    const axisX = contentX + 18
    if (ordered.length > 1) {
        ctx.save()
        ctx.strokeStyle = 'rgba(223, 122, 75, 0.28)'
        ctx.lineWidth = 3
        ctx.setLineDash(style === 'almanac' ? [5, 5] : [])
        ctx.beginPath()
        ctx.moveTo(axisX, listStartY + 28)
        ctx.lineTo(axisX, listStartY + (ordered.length - 1) * rowH + 28)
        ctx.stroke()
        ctx.restore()
    }

    for (let i = 0; i < ordered.length; i += 1) {
        const item = ordered[i]
        const theme = getMoodTheme(item.mood)
        const stamp = formatDateStamp(item.createdAt)
        const rowY = listStartY + i * rowH
        const thumbImg = loadedPerItem[i]

        // Timeline dot with soft halo
        ctx.save()
        ctx.beginPath()
        ctx.arc(axisX, rowY + 28, 13, 0, Math.PI * 2)
        ctx.fillStyle = theme.accentSoft
        ctx.fill()
        ctx.beginPath()
        ctx.arc(axisX, rowY + 28, 6.5, 0, Math.PI * 2)
        ctx.fillStyle = theme.accent
        ctx.fill()
        ctx.restore()

        // Entry soft card
        const cardX = axisX + 28
        const cardW = contentX + contentW - cardX
        const cardH = rowH - 22
        ctx.save()
        roundRectPath(ctx, cardX, rowY, cardW, cardH, 22)
        ctx.fillStyle = style === 'timeline' ? theme.bg : '#FAF6F0'
        ctx.fill()
        ctx.restore()

        // Left text area inside entry card
        const hasThumb = Boolean(thumbImg)
        const thumbSize = 112
        const textX = cardX + 22
        const textMaxW = hasThumb ? cardW - thumbSize - 56 : cardW - 44

        // Top meta row: date + mood badge + milestone
        ctx.fillStyle = '#8C7E73'
        ctx.font = '600 20px -apple-system, "PingFang SC", sans-serif'
        ctx.textBaseline = 'middle'
        const shortDate = `${stamp.monthEn} ${stamp.day}`
        ctx.fillText(shortDate, textX, rowY + 28)

        const badgeStr = item.milestoneText ? `${theme.stamp} · ${item.milestoneText}` : theme.stamp
        ctx.font = '600 19px -apple-system, "PingFang SC", sans-serif'
        const bw = Math.min(textMaxW - 96, ctx.measureText(badgeStr).width + 26)
        const bx = textX + 90
        ctx.save()
        roundRectPath(ctx, bx, rowY + 13, bw, 30, 15)
        ctx.fillStyle = theme.accentSoft
        ctx.fill()
        ctx.fillStyle = theme.accent
        ctx.fillText(badgeStr, bx + 13, rowY + 28)
        ctx.restore()

        // Entry body (2 clean lines)
        const body = (item.content || '').trim() || theme.prompt
        ctx.fillStyle = '#2E2622'
        ctx.font = '400 23px -apple-system, "PingFang SC", sans-serif'
        ctx.textBaseline = 'top'
        const lines = wrapTextLines(ctx, body, textMaxW, 2)
        let ly = rowY + 54
        for (const line of lines) {
            ctx.fillText(line, textX, ly)
            ly += 34
        }

        // Right thumbnail photo if available
        if (hasThumb) {
            drawCoverImage(ctx, thumbImg, cardX + cardW - thumbSize - 16, rowY + (cardH - thumbSize) / 2, thumbSize, thumbSize, 16)
        }
    }

    // 5. Keepsake Footer
    const footY = innerY + innerH - 86
    ctx.save()
    ctx.strokeStyle = 'rgba(111, 99, 91, 0.16)'
    ctx.lineWidth = 1.5
    ctx.setLineDash([6, 6])
    ctx.beginPath()
    ctx.moveTo(contentX, footY)
    ctx.lineTo(contentX + contentW, footY)
    ctx.stroke()
    ctx.restore()

    drawPawMark(ctx, contentX + 16, footY + 42, 1.05, '#DF7A4B')
    ctx.fillStyle = '#6F635B'
    ctx.font = '600 22px -apple-system, "PingFang SC", sans-serif'
    ctx.textBaseline = 'middle'
    ctx.fillText(showFooter ? '邻宠到家 · 毛孩子成长里程卡' : title, contentX + 42, footY + 42)

    ctx.fillStyle = '#9A8D84'
    ctx.font = '500 20px -apple-system, "PingFang SC", sans-serif'
    ctx.textAlign = 'right'
    ctx.fillText(`${ordered.length} 段珍贵记忆`, contentX + contentW, footY + 42)
    ctx.textAlign = 'left'

    return new Promise((resolve, reject) => {
        wx.canvasToTempFilePath({
            canvas,
            width: W,
            height: H,
            destWidth: W * 2,
            destHeight: H * 2,
            fileType: 'png',
            success: (res) => resolve(res.tempFilePath),
            fail: reject,
        })
    })
}

/**
 * Render 5:4 WeChat Chat Cover Card (500 x 400) for a Milestone Collection
 */
async function renderMilestoneShare54(canvas, posts, options = {}) {
    const ordered = (posts || []).slice(0, 6).sort((a, b) => new Date(a.createdAt).getTime() - new Date(b.createdAt).getTime())
    const W = 500
    const H = 400
    canvas.width = W
    canvas.height = H
    const ctx = canvas.getContext('2d')

    ctx.fillStyle = '#FAF6F0'
    ctx.fillRect(0, 0, W, H)

    ctx.save()
    roundRectPath(ctx, 18, 18, W - 36, H - 36, 24)
    ctx.fillStyle = '#FFFDF9'
    ctx.fill()
    ctx.restore()

    const firstPet = ordered.find((p) => p.petName)
    const title = (options.title || '').trim() || (firstPet ? `${firstPet.petName} 的时光里程` : '毛孩子的成长里程')

    // Top badge
    ctx.save()
    roundRectPath(ctx, 38, 38, 174, 34, 17)
    ctx.fillStyle = '#FDF0E8'
    ctx.fill()
    ctx.fillStyle = '#DF7A4B'
    ctx.font = '600 17px -apple-system, "PingFang SC", sans-serif'
    ctx.textBaseline = 'middle'
    ctx.fillText(`时光里程 · ${ordered.length} 个瞬间`, 54, 55)
    ctx.restore()

    ctx.fillStyle = '#2E2622'
    ctx.font = '700 28px -apple-system, "PingFang SC", sans-serif'
    ctx.textBaseline = 'top'
    ctx.fillText(title.slice(0, 14), 38, 84)

    // Preview up to 3 timeline bullets
    let y = 136
    for (let i = 0; i < Math.min(3, ordered.length); i += 1) {
        const p = ordered[i]
        const theme = getMoodTheme(p.mood)
        const stamp = formatDateStamp(p.createdAt)
        ctx.beginPath()
        ctx.arc(48, y + 18, 6, 0, Math.PI * 2)
        ctx.fillStyle = theme.accent
        ctx.fill()

        ctx.fillStyle = '#6F635B'
        ctx.font = '600 17px -apple-system, "PingFang SC", sans-serif'
        ctx.textBaseline = 'middle'
        ctx.fillText(`${stamp.monthEn} ${stamp.day} · ${theme.stamp}`, 66, y + 18)

        const snippet = ((p.content || '').trim() || theme.prompt).slice(0, 22)
        ctx.fillStyle = '#2E2622'
        ctx.font = '400 19px -apple-system, "PingFang SC", sans-serif'
        ctx.fillText(snippet, 66, y + 46)
        y += 68
    }

    drawPawMark(ctx, 50, H - 46, 0.8, '#DF7A4B')
    ctx.fillStyle = '#8C7E73'
    ctx.font = '500 17px -apple-system, "PingFang SC", sans-serif'
    ctx.textBaseline = 'middle'
    ctx.fillText('邻宠到家 · 毛孩子时光册', 70, H - 46)

    return new Promise((resolve, reject) => {
        wx.canvasToTempFilePath({
            canvas,
            width: W,
            height: H,
            destWidth: W * 2,
            destHeight: H * 2,
            fileType: 'png',
            success: (res) => resolve(res.tempFilePath),
            fail: reject,
        })
    })
}

module.exports = {
    MOOD_LIST,
    getMoodTheme,
    formatDateStamp,
    buildShareTitle,
    renderPosterCard,
    renderShareCard54,
    renderMilestoneCard,
    renderMilestoneShare54,
}
