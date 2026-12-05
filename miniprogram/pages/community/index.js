const {request, upload, mediaUrl} = require('../../utils/api')
const {decoratePost, tapFeedback} = require('../../utils/format')
const {
    MOOD_LIST,
    getMoodTheme,
    buildShareTitle,
    renderPosterCard,
    renderShareCard54,
    renderMilestoneCard,
    renderMilestoneShare54,
} = require('../../utils/moment-card')

const MILESTONE_TITLE_PRESETS = ['这一年的成长', '相伴纪念册', '生日回忆录', '乖乖康复记', '我们的暖心时光']

Page({
    data: {
        role: 'owner',
        loading: true,
        loadingMore: false,
        publishing: false,
        error: '',
        moodList: MOOD_LIST,
        activeMood: 'ALL',
        posts: [],
        nextCursor: '',
        hasMore: false,
        myPets: [],
        // Composer drawer
        showComposer: false,
        draftMood: 'HAPPY',
        draftMoodTheme: getMoodTheme('HAPPY'),
        milestoneText: '',
        selectedPetId: '',
        content: '',
        images: [],
        visibility: 'PUBLIC',
        canPublish: false,
        // Share keepsake card drawer (single moment)
        showShareSheet: false,
        sharePost: null,
        posterStyle: 'mood',
        showPosterFooter: true,
        renderingPoster: false,
        posterTempPath: '',
        share54TempPath: '',
        // Multi-moment Milestone Card mode & drawer
        selectMode: false,
        selectedPostIds: [],
        showMilestoneSheet: false,
        milestoneCardTitle: '',
        milestoneTitlePresets: MILESTONE_TITLE_PRESETS,
        milestoneStyle: 'timeline',
        showMilestoneFooter: true,
        renderingMilestone: false,
        milestoneTempPath: '',
        milestoneShare54Path: '',
    },

    onLoad(options) {
        const role = options && options.role === 'student' ? 'student' : 'owner'
        this.setData({role})
        this.loadPosts(true)
        this.loadMyPets()
    },

    onShow() {
        if (!this.data.loading) {
            this.loadPosts(true, false)
            this.loadMyPets()
        }
    },

    onPullDownRefresh() {
        this.loadPosts(true, false).finally(() => wx.stopPullDownRefresh())
    },

    onReachBottom() {
        this.loadMore()
    },

    onShareAppMessage() {
        if (this.data.showMilestoneSheet && this.data.selectedPostIds.length >= 2) {
            const firstId = this.data.selectedPostIds[0]
            return {
                title: `${this.data.milestoneCardTitle || '毛孩子的成长里程'} · 收录 ${this.data.selectedPostIds.length} 个珍贵瞬间`,
                path: `/pages/moment/index?id=${encodeURIComponent(firstId)}`,
                imageUrl: this.data.milestoneShare54Path || this.data.milestoneTempPath || '',
            }
        }
        const post = this.data.sharePost
        if (post) {
            return {
                title: buildShareTitle(post),
                path: `/pages/moment/index?id=${encodeURIComponent(post.id)}`,
                imageUrl: this.data.share54TempPath || this.data.posterTempPath || '',
            }
        }
        return {
            title: '邻宠到家 · 毛孩子时光册',
            path: '/pages/community/index?role=owner',
        }
    },

    async loadMyPets() {
        try {
            const pets = await request('/v1/owner/pets')
            this.setData({myPets: pets || []})
        } catch (_ignore) {
            // Optional for sitter-only accounts
        }
    },

    async loadPosts(reset = false, showLoading = true) {
        if (reset && showLoading) {
            this.setData({loading: true, error: ''})
        }
        try {
            const cursor = reset ? '' : this.data.nextCursor
            const parts = ['limit=10']
            if (cursor) {
                parts.push(`cursor=${encodeURIComponent(cursor)}`)
            }
            if (this.data.activeMood && this.data.activeMood !== 'ALL') {
                parts.push(`mood=${encodeURIComponent(this.data.activeMood)}`)
            }
            const feed = await request(`/v1/community/posts?${parts.join('&')}`)
            const selectedIds = this.data.selectedPostIds || []
            const decorateWithSelection = (raw) => {
                const d = decoratePost(raw)
                const idx = selectedIds.indexOf(d.id)
                return {...d, selectOrder: idx >= 0 ? idx + 1 : 0}
            }
            const items = (feed.items || []).map(decorateWithSelection)
            this.setData({
                loading: false,
                error: '',
                posts: reset ? items : this.data.posts.concat(items),
                nextCursor: feed.nextCursor || '',
                hasMore: Boolean(feed.hasMore),
            })
        } catch (error) {
            this.setData({loading: false, error: error.message})
        }
    },

    async loadMore() {
        if (this.data.loading || this.data.loadingMore || !this.data.hasMore) {
            return
        }
        this.setData({loadingMore: true})
        await this.loadPosts(false, false)
        this.setData({loadingMore: false})
    },

    selectMoodFilter(event) {
        tapFeedback()
        const code = event.currentTarget.dataset.code
        if (code === this.data.activeMood) {
            return
        }
        this.setData({activeMood: code})
        this.loadPosts(true)
    },

    openComposer() {
        tapFeedback()
        const defaultPetId = this.data.selectedPetId || (this.data.myPets[0] ? this.data.myPets[0].id : '')
        this.setData({showComposer: true, selectedPetId: defaultPetId})
    },

    closeComposer() {
        this.setData({showComposer: false})
    },

    pickDraftMood(event) {
        tapFeedback()
        const code = event.currentTarget.dataset.code
        this.setData({
            draftMood: code,
            draftMoodTheme: getMoodTheme(code),
            milestoneText: code === 'BIRTHDAY' || code === 'ANNIVERSARY' ? this.data.milestoneText : '',
        })
    },

    toggleDraftPet(event) {
        tapFeedback()
        const id = event.currentTarget.dataset.id
        this.setData({selectedPetId: this.data.selectedPetId === id ? '' : id})
    },

    onMilestoneInput(event) {
        this.setData({milestoneText: event.detail.value})
    },

    onContentInput(event) {
        const content = event.detail.value
        this.setData({
            content,
            canPublish: Boolean(content.trim() || this.data.images.length),
        })
    },

    selectVisibility(event) {
        tapFeedback()
        this.setData({visibility: event.currentTarget.dataset.value})
    },

    chooseImages() {
        const remaining = 9 - this.data.images.length
        if (remaining <= 0) {
            wx.showToast({title: '每次最多选 9 张照片哦', icon: 'none'})
            return
        }
        const options = {
            count: remaining,
            mediaType: ['image'],
            sourceType: ['album', 'camera'],
            sizeType: ['compressed'],
            success: (result) => {
                const paths = result.tempFiles
                    ? result.tempFiles.map((file) => file.tempFilePath)
                    : (result.tempFilePaths || [])
                const images = this.data.images.concat(paths.filter(Boolean).map((path) => ({path, url: '', src: path})))
                this.setData({
                    images,
                    canPublish: Boolean(this.data.content.trim() || images.length),
                })
            },
        }
        if (wx.chooseMedia) {
            wx.chooseMedia(options)
        } else {
            wx.chooseImage(options)
        }
    },

    removeImage(event) {
        const index = Number(event.currentTarget.dataset.index)
        const images = this.data.images.slice()
        images.splice(index, 1)
        this.setData({
            images,
            canPublish: Boolean(this.data.content.trim() || images.length),
        })
    },

    previewSelectedImage(event) {
        wx.previewImage({
            current: event.currentTarget.dataset.src,
            urls: this.data.images.map((item) => item.src),
        })
    },

    previewPostImage(event) {
        const post = this.data.posts[Number(event.currentTarget.dataset.postIndex)]
        if (!post) {
            return
        }
        wx.previewImage({
            current: event.currentTarget.dataset.src,
            urls: post.images.map((item) => item.url),
            fail: () => this.refreshPostMedia(),
        })
    },

    onPostImageError() {
        this.refreshPostMedia()
    },

    refreshPostMedia() {
        const now = Date.now()
        if (this.mediaRefreshAt && now - this.mediaRefreshAt < 60000) {
            return
        }
        this.mediaRefreshAt = now
        this.loadPosts(true, false)
    },

    async publish() {
        if (this.data.publishing) {
            return
        }
        const content = this.data.content.trim()
        if (!content && !this.data.images.length) {
            wx.showToast({title: '写点文字或选一张照片吧', icon: 'none'})
            return
        }
        this.setData({publishing: true})
        try {
            const images = this.data.images.slice()
            for (let index = 0; index < images.length; index += 1) {
                if (!images[index].url) {
                    const result = await upload(images[index].path)
                    images[index] = {
                        ...images[index],
                        url: result.path,
                        src: mediaUrl(result.url),
                    }
                    this.setData({images})
                }
            }
            const pet = this.data.myPets.find((p) => p.id === this.data.selectedPetId)
            const created = await request('/v1/community/posts', {
                method: 'POST',
                data: {
                    content,
                    images: images.map((item) => item.url).filter(Boolean),
                    mood: this.data.draftMood,
                    petId: pet ? pet.id : '',
                    petName: pet ? pet.name : '',
                    petBreed: pet ? (pet.breed || pet.species) : '',
                    milestoneText: this.data.milestoneText.trim(),
                    visibility: this.data.visibility,
                },
            })
            tapFeedback()
            this.setData({
                showComposer: false,
                content: '',
                images: [],
                milestoneText: '',
                canPublish: false,
            })
            wx.showToast({
                title: this.data.visibility === 'PRIVATE' ? '已珍藏到时光册' : (created && created.moderationStatus === 'PENDING' ? '已记下，等待审核公开' : '时光卡已记下'),
                icon: 'success',
            })
            await this.loadPosts(true, false)
        } catch (error) {
            wx.showToast({title: error.message || '发布失败', icon: 'none'})
        } finally {
            this.setData({publishing: false})
        }
    },

    async toggleHug(event) {
        tapFeedback()
        const idx = Number(event.currentTarget.dataset.index)
        const target = this.data.posts[idx]
        if (!target) {
            return
        }
        try {
            const res = await request(`/v1/community/posts/${target.id}/hug`, {method: 'POST'})
            const key = `posts[${idx}]`
            this.setData({
                [`${key}.hugCount`]: res.hugCount,
                [`${key}.huggedByMe`]: res.huggedByMe,
            })
        } catch (error) {
            wx.showToast({title: error.message || '操作失败', icon: 'none'})
        }
    },

    // 打开分享纪念卡抽屉并实时渲染 3:4 海报 + 5:4 微信卡片
    openShareSheet(event) {
        tapFeedback()
        const idx = Number(event.currentTarget.dataset.index)
        const post = this.data.posts[idx]
        if (!post) {
            return
        }
        this.setData({
            showShareSheet: true,
            sharePost: post,
            posterTempPath: '',
            share54TempPath: '',
        })
        this.generateShareCards(post)
    },

    closeShareSheet() {
        this.setData({showShareSheet: false})
    },

    switchPosterStyle(event) {
        tapFeedback()
        const style = event.currentTarget.dataset.style
        if (style === this.data.posterStyle || !this.data.sharePost) {
            return
        }
        this.setData({posterStyle: style, posterTempPath: ''})
        this.generateShareCards(this.data.sharePost)
    },

    togglePosterFooter() {
        tapFeedback()
        if (!this.data.sharePost) {
            return
        }
        this.setData({showPosterFooter: !this.data.showPosterFooter, posterTempPath: ''})
        this.generateShareCards(this.data.sharePost)
    },

    getCanvasNode(selector) {
        return new Promise((resolve) => {
            wx.createSelectorQuery()
                .in(this)
                .select(selector)
                .fields({node: true, size: true})
                .exec((res) => {
                    resolve(res && res[0] ? res[0].node : null)
                })
        })
    },

    async generateShareCards(post) {
        this.setData({renderingPoster: true})
        try {
            const [posterCanvas, shareCanvas] = await Promise.all([
                this.getCanvasNode('#posterCanvas'),
                this.getCanvasNode('#share54Canvas'),
            ])
            if (posterCanvas) {
                const posterPath = await renderPosterCard(posterCanvas, post, {
                    style: this.data.posterStyle,
                    showFooter: this.data.showPosterFooter,
                })
                this.setData({posterTempPath: posterPath})
            }
            if (shareCanvas) {
                const sharePath = await renderShareCard54(shareCanvas, post)
                this.setData({share54TempPath: sharePath})
            }
        } catch (_err) {
            wx.showToast({title: '生成卡片预览失败，请重试', icon: 'none'})
        } finally {
            this.setData({renderingPoster: false})
        }
    },

    previewPoster() {
        if (!this.data.posterTempPath) {
            return
        }
        wx.previewImage({
            current: this.data.posterTempPath,
            urls: [this.data.posterTempPath],
        })
    },

    savePosterToAlbum() {
        const filePath = this.data.posterTempPath
        if (!filePath) {
            return
        }
        tapFeedback()
        wx.saveImageToPhotosAlbum({
            filePath,
            success: () => {
                wx.showToast({title: '纪念卡已保存到相册', icon: 'success'})
            },
            fail: (err) => {
                if ((err.errMsg || '').includes('auth deny')) {
                    wx.showModal({
                        title: '需要相册权限',
                        content: '请在设置中开启「保存到相册」权限，即可保存这张时光纪念卡发朋友圈。',
                        confirmText: '去开启',
                        confirmColor: '#DF7A4B',
                        success: (r) => {
                            if (r.confirm) {
                                wx.openSetting()
                            }
                        },
                    })
                    return
                }
                wx.showToast({title: '保存已取消', icon: 'none'})
            },
        })
    },

    // 多选时光 → 合成单张「成长里程卡」
    toggleSelectMode() {
        tapFeedback()
        const nextMode = !this.data.selectMode
        const posts = this.data.posts.map((p) => ({...p, selectOrder: 0}))
        this.setData({
            selectMode: nextMode,
            selectedPostIds: [],
            posts,
        })
    },

    onMomentCardTap(event) {
        if (!this.data.selectMode) {
            return
        }
        tapFeedback()
        const id = event.currentTarget.dataset.id
        let ids = this.data.selectedPostIds.slice()
        const pos = ids.indexOf(id)
        if (pos >= 0) {
            ids.splice(pos, 1)
        } else {
            if (ids.length >= 6) {
                wx.showToast({title: '一张里程卡最多收录 6 条时光哦', icon: 'none'})
                return
            }
            ids.push(id)
        }
        const posts = this.data.posts.map((p) => {
            const idx = ids.indexOf(p.id)
            return {...p, selectOrder: idx >= 0 ? idx + 1 : 0}
        })
        this.setData({selectedPostIds: ids, posts})
    },

    getSelectedMoments() {
        const byId = {}
        for (const p of this.data.posts) {
            byId[p.id] = p
        }
        return this.data.selectedPostIds.map((id) => byId[id]).filter(Boolean)
    },

    openMilestoneSheet() {
        const selected = this.getSelectedMoments()
        if (selected.length < 2) {
            wx.showToast({title: '请至少选择 2 条时光记录', icon: 'none'})
            return
        }
        tapFeedback()
        const firstPet = selected.find((p) => p.petName)
        const defaultTitle = this.data.milestoneCardTitle || (firstPet ? `${firstPet.petName} 的时光里程` : '毛孩子的成长里程')
        this.setData({
            showMilestoneSheet: true,
            milestoneCardTitle: defaultTitle,
            milestoneTempPath: '',
            milestoneShare54Path: '',
        })
        this.generateMilestoneCards(selected, defaultTitle)
    },

    closeMilestoneSheet() {
        this.setData({showMilestoneSheet: false})
    },

    onMilestoneTitleInput(event) {
        this.setData({milestoneCardTitle: event.detail.value})
    },

    pickMilestoneTitle(event) {
        tapFeedback()
        const title = event.currentTarget.dataset.title
        this.setData({milestoneCardTitle: title, milestoneTempPath: ''})
        this.generateMilestoneCards(this.getSelectedMoments(), title)
    },

    refreshMilestoneCard() {
        tapFeedback()
        this.setData({milestoneTempPath: ''})
        this.generateMilestoneCards(this.getSelectedMoments(), this.data.milestoneCardTitle)
    },

    switchMilestoneStyle(event) {
        tapFeedback()
        const style = event.currentTarget.dataset.style
        if (style === this.data.milestoneStyle) {
            return
        }
        this.setData({milestoneStyle: style, milestoneTempPath: ''})
        this.generateMilestoneCards(this.getSelectedMoments(), this.data.milestoneCardTitle)
    },

    toggleMilestoneFooter() {
        tapFeedback()
        this.setData({showMilestoneFooter: !this.data.showMilestoneFooter, milestoneTempPath: ''})
        this.generateMilestoneCards(this.getSelectedMoments(), this.data.milestoneCardTitle)
    },

    async generateMilestoneCards(selected, title) {
        if (!selected || selected.length < 2) {
            return
        }
        this.setData({renderingMilestone: true})
        try {
            const [milestoneCanvas, shareCanvas] = await Promise.all([
                this.getCanvasNode('#milestoneCanvas'),
                this.getCanvasNode('#share54Canvas'),
            ])
            if (milestoneCanvas) {
                const path = await renderMilestoneCard(milestoneCanvas, selected, {
                    title,
                    style: this.data.milestoneStyle,
                    showFooter: this.data.showMilestoneFooter,
                })
                this.setData({milestoneTempPath: path})
            }
            if (shareCanvas) {
                const sharePath = await renderMilestoneShare54(shareCanvas, selected, {title})
                this.setData({milestoneShare54Path: sharePath})
            }
        } catch (_err) {
            wx.showToast({title: '生成里程卡失败，请重试', icon: 'none'})
        } finally {
            this.setData({renderingMilestone: false})
        }
    },

    previewMilestonePoster() {
        if (!this.data.milestoneTempPath) {
            return
        }
        wx.previewImage({
            current: this.data.milestoneTempPath,
            urls: [this.data.milestoneTempPath],
        })
    },

    saveMilestoneToAlbum() {
        const filePath = this.data.milestoneTempPath
        if (!filePath) {
            return
        }
        tapFeedback()
        wx.saveImageToPhotosAlbum({
            filePath,
            success: () => {
                wx.showToast({title: '成长里程卡已保存到相册', icon: 'success'})
            },
            fail: (err) => {
                if ((err.errMsg || '').includes('auth deny')) {
                    wx.showModal({
                        title: '需要相册权限',
                        content: '请在设置中开启「保存到相册」权限，即可保存这张成长里程卡发朋友圈。',
                        confirmText: '去开启',
                        confirmColor: '#DF7A4B',
                        success: (r) => {
                            if (r.confirm) {
                                wx.openSetting()
                            }
                        },
                    })
                    return
                }
                wx.showToast({title: '保存已取消', icon: 'none'})
            },
        })
    },

    retry() {
        this.loadPosts(true)
    },

    noop() {},
})
