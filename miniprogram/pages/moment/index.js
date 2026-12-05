const {request} = require('../../utils/api')
const {decoratePost, tapFeedback} = require('../../utils/format')
const {buildShareTitle} = require('../../utils/moment-card')

Page({
    data: {
        id: '',
        loading: true,
        error: '',
        post: null,
    },

    onLoad(options) {
        const id = options && options.id ? decodeURIComponent(options.id) : ''
        if (!id) {
            this.setData({loading: false, error: '未找到这张时光纪念卡'})
            return
        }
        this.setData({id})
        this.loadDetail()
    },

    onShareAppMessage() {
        const post = this.data.post
        if (post) {
            return {
                title: buildShareTitle(post),
                path: `/pages/moment/index?id=${encodeURIComponent(post.id)}`,
                imageUrl: post.images && post.images[0] ? post.images[0].url : '',
            }
        }
        return {
            title: '邻宠到家 · 毛孩子时光纪念卡',
            path: '/pages/community/index?role=owner',
        }
    },

    async loadDetail() {
        this.setData({loading: true, error: ''})
        try {
            const raw = await request(`/v1/community/posts/${encodeURIComponent(this.data.id)}`)
            this.setData({loading: false, post: decoratePost(raw)})
        } catch (error) {
            this.setData({loading: false, error: error.message || '这张时光卡暂时无法查看'})
        }
    },

    previewPhoto(event) {
        if (!this.data.post) {
            return
        }
        wx.previewImage({
            current: event.currentTarget.dataset.src,
            urls: this.data.post.images.map((i) => i.url),
        })
    },

    async toggleHug() {
        if (!this.data.post) {
            return
        }
        tapFeedback()
        try {
            const res = await request(`/v1/community/posts/${encodeURIComponent(this.data.post.id)}/hug`, {method: 'POST'})
            this.setData({
                'post.hugCount': res.hugCount,
                'post.huggedByMe': res.huggedByMe,
            })
        } catch (error) {
            wx.showToast({title: error.message || '操作失败', icon: 'none'})
        }
    },

    goGallery() {
        tapFeedback()
        wx.reLaunch({url: '/pages/community/index?role=owner'})
    },
})
