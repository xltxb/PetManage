const api = require('../../utils/api')
const { refreshBadge } = require('../../utils/badge')
const { pickedStore, pickStore } = require('../../utils/store')
const { errorText } = require('../../utils/ui')

Page({
  data: { loading: true, error: '', stores: [], pickedId: 0 },

  onLoad() {
    return this.load()
  },

  onShow() {
    refreshBadge()
  },

  onPullDownRefresh() {
    return this.load().then(() => wx.stopPullDownRefresh())
  },

  async load() {
    const picked = pickedStore()
    this.setData({ loading: true, error: '', pickedId: picked ? picked.id : 0 })
    try {
      const stores = await api.listStores()
      this.setData({ stores, loading: false })
    } catch (err) {
      this.setData({ loading: false, error: errorText(err) })
    }
  },

  choose(e) {
    const id = Number(e.currentTarget.dataset.id)
    const store = this.data.stores.find((s) => s.id === id)
    if (!store) return
    pickStore(store)
    this.setData({ pickedId: id })
    wx.navigateTo({ url: '/pages/services/services' })
  },
})
