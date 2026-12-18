const api = require('../../utils/api')
const { refreshBadge } = require('../../utils/badge')
const { money, discountLabel, tierProgress } = require('../../utils/format')
const { pickedStore } = require('../../utils/store')
const { errorText, toast } = require('../../utils/ui')

Page({
  data: { loading: true, error: '', noStore: false, me: null, card: null, binding: false },

  onShow() {
    refreshBadge()
    return this.load()
  },

  onPullDownRefresh() {
    return this.load().then(() => wx.stopPullDownRefresh())
  },

  async load() {
    const store = pickedStore()
    if (!store) {
      this.setData({ loading: false, noStore: true, me: null })
      return
    }
    this.setData({ loading: !this.data.me, error: '', noStore: false })
    try {
      const me = await api.me(store.id)
      this.setData({
        me,
        loading: false,
        card: {
          tierName: (me.tier && me.tier.name) || '会员',
          discount: discountLabel(me.tier && me.tier.discount_rate),
          wallet: money(me.wallet_balance),
          totalSpend: money(me.total_spend),
          progress: tierProgress(me),
        },
      })
    } catch (err) {
      this.setData({ loading: false, error: errorText(err) })
    }
  },

  // The getPhoneNumber button's callback: e.detail.code is present only
  // when the customer allowed it.
  async onPhone(e) {
    const code = e.detail && e.detail.code
    if (!code) {
      toast('需要授权手机号才能绑定')
      return
    }
    const store = pickedStore()
    if (!store || this.data.binding) return
    this.setData({ binding: true })
    try {
      const res = await api.bindPhone(store.id, code)
      wx.showToast({ title: res.merged ? '已合并到店会员' : '绑定成功', icon: 'success' })
      await this.load()
    } catch (err) {
      toast(errorText(err))
    } finally {
      this.setData({ binding: false })
    }
  },

  open(e) {
    wx.navigateTo({ url: e.currentTarget.dataset.url })
  },

  goStores() {
    wx.switchTab({ url: '/pages/stores/stores' })
  },
})
