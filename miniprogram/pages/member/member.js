const api = require('../../utils/api')
const { money, discountLabel, tierProgress } = require('../../utils/format')
const { pickedStore } = require('../../utils/store')
const { errorText } = require('../../utils/ui')

Page({
  data: { loading: true, error: '', noStore: false, me: null, card: null },

  onShow() {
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

  open(e) {
    wx.navigateTo({ url: e.currentTarget.dataset.url })
  },

  goStores() {
    wx.switchTab({ url: '/pages/stores/stores' })
  },
})
