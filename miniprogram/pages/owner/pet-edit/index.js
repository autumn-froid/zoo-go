const {request, upload} = require('../../../utils/api')
const {tapFeedback} = require('../../../utils/format')

const FLAGS = ['温顺粘人', '慢热怕生', '爱玩互动', '有点护食', '需要喂药', '老年慢养']
const CAT_BREEDS = ['英短', '美短', '布偶', '橘猫', '狸花猫', '银渐层']
const DOG_BREEDS = ['柯基', '泰迪', '比熊', '柴犬', '博美', '金毛']
const AGE_PRESETS = ['1 岁以内', '1–3 岁', '3–7 岁', '7 岁以上']

Page({
    data: {
        submitting: false,
        name: '',
        species: '猫',
        breed: '',
        breedPresets: CAT_BREEDS,
        age: '',
        agePresets: AGE_PRESETS,
        note: '',
        imagePath: '',
        flagOptions: FLAGS.map((value) => ({value, selected: false})),
        selectedFlags: [],
    },

    onNameInput(event) {
        this.setData({name: event.detail.value})
    },

    selectSpecies(event) {
        tapFeedback()
        const value = event.currentTarget.dataset.value
        this.setData({
            species: value,
            breedPresets: value === '狗' ? DOG_BREEDS : CAT_BREEDS,
        })
    },

    pickBreed(event) {
        tapFeedback()
        const value = event.currentTarget.dataset.value
        this.setData({breed: this.data.breed === value ? '' : value})
    },

    onBreedInput(event) {
        this.setData({breed: event.detail.value})
    },

    pickAge(event) {
        tapFeedback()
        const value = event.currentTarget.dataset.value
        this.setData({age: this.data.age === value ? '' : value})
    },

    onAgeInput(event) {
        this.setData({age: event.detail.value})
    },

    onNoteInput(event) {
        this.setData({note: event.detail.value})
    },

    toggleFlag(event) {
        tapFeedback()
        const value = event.currentTarget.dataset.value
        const flagOptions = this.data.flagOptions.map((item) =>
            item.value === value ? {...item, selected: !item.selected} : item
        )
        this.setData({
            flagOptions,
            selectedFlags: flagOptions.filter((item) => item.selected).map((item) => item.value),
        })
    },

    choosePhoto() {
        if (!wx.chooseMedia && !wx.chooseImage) {
            wx.showToast({title: '当前微信版本不支持选择图片', icon: 'none'})
            return
        }
        const options = {
            count: 1,
            mediaType: ['image'],
            sourceType: ['album', 'camera'],
            sizeType: ['compressed'],
            success: (result) => {
                const file = result.tempFiles ? result.tempFiles[0] : null
                const path = file ? file.tempFilePath : (result.tempFilePaths || [])[0]
                if (path) {
                    this.setData({imagePath: path})
                }
            },
        }
        if (wx.chooseMedia) {
            wx.chooseMedia(options)
        } else {
            wx.chooseImage(options)
        }
    },

    async submit() {
        if (this.data.submitting) {
            return
        }
        const name = this.data.name.trim()
        if (!name) {
            wx.showToast({title: '先给毛孩子填个名字吧', icon: 'none'})
            return
        }
        this.setData({submitting: true})
        try {
            let image = ''
            if (this.data.imagePath) {
                image = (await upload(this.data.imagePath)).path
            }
            await request('/v1/pets', {
                method: 'POST',
                data: {
                    name,
                    species: this.data.species,
                    breed: this.data.breed,
                    age: this.data.age,
                    image,
                    note: this.data.note,
                    flags: this.data.selectedFlags,
                },
            })
            tapFeedback()
            wx.showToast({title: '毛孩子名片已保存', icon: 'success'})
            setTimeout(() => {
                const pages = getCurrentPages()
                if (pages.length > 1) {
                    wx.navigateBack()
                } else {
                    wx.reLaunch({url: '/pages/owner/home/index'})
                }
            }, 500)
        } catch (error) {
            this.setData({submitting: false})
            wx.showToast({title: error.message, icon: 'none'})
        }
    },
})
