const OWNER_TABS = [
    {label: '首页', icon: '/assets/icons/tab-home.svg', activeIcon: '/assets/icons/tab-home-active.svg', url: '/pages/owner/home/index', key: 'home'},
    {label: '时光', icon: '/assets/icons/tab-community.svg', activeIcon: '/assets/icons/tab-community-active.svg', url: '/pages/community/index?role=owner', key: 'community'},
    {label: '订单', icon: '/assets/icons/tab-orders.svg', activeIcon: '/assets/icons/tab-orders-active.svg', url: '/pages/owner/orders/index', key: 'orders'},
    {label: '我的', icon: '/assets/icons/tab-me.svg', activeIcon: '/assets/icons/tab-me-active.svg', url: '/pages/owner/me/index', key: 'me'},
]

const STUDENT_TABS = [
    {label: '大厅', icon: '/assets/icons/tab-hall.svg', activeIcon: '/assets/icons/tab-hall-active.svg', url: '/pages/student/hall/index', key: 'hall'},
    {label: '任务', icon: '/assets/icons/tab-tasks.svg', activeIcon: '/assets/icons/tab-tasks-active.svg', url: '/pages/student/tasks/index', key: 'tasks'},
    {label: '收益', icon: '/assets/icons/tab-earnings.svg', activeIcon: '/assets/icons/tab-earnings-active.svg', url: '/pages/student/earnings/index', key: 'earnings'},
    {label: '我的', icon: '/assets/icons/tab-me.svg', activeIcon: '/assets/icons/tab-me-active.svg', url: '/pages/student/verify/index', key: 'verify'},
]

Component({
    properties: {
        role: {type: String, value: 'owner'},
        active: {type: String, value: 'home'},
    },
    data: {tabs: OWNER_TABS},
    observers: {
        role(value) {
            this.setData({tabs: value === 'student' ? STUDENT_TABS : OWNER_TABS})
        },
    },
    lifetimes: {
        attached() {
            this.setData({tabs: this.data.role === 'student' ? STUDENT_TABS : OWNER_TABS})
        },
    },
    methods: {
        onTap(event) {
            const {url, key} = event.currentTarget.dataset
            if (key === this.data.active) {
                return
            }
            if (wx.vibrateShort) {
                wx.vibrateShort({type: 'light'})
            }
            wx.reLaunch({url})
        },
    },
})
