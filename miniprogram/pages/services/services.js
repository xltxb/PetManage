const api = require('../../utils/api')
const { money } = require('../../utils/format')
const { pickedStore } = require('../../utils/store')
const { errorText } = require('../../utils/ui')

Page({
  data: { loading: true, error: '', store: null, offerings: [] },

  onLoad() {
    const store = pickedStore()
    if (!store) {
      wx.redirectTo({ url: '/pages/stores/stores' })
      return undefined
    }
    this.setData({ store })
    wx.setNavigationBarTitle({ title: store.name })
    return this.load()
  },

  async load() {
    this.setData({ loading: true, error: '' })
    try {
      const list = await api.listServiceOfferings(this.data.store.id)
      const offerings = list.map((o) => ({ ...o, priceText: money(o.price) }))
      this.setData({ offerings, loading: false })
    } catch (err) {
      this.setData({ loading: false, error: errorText(err) })
    }
  },

  choose(e) {
    const id = Number(e.currentTarget.dataset.id)
    const o = this.data.offerings.find((x) => x.id === id)
    if (!o) return
    const q = `offeringId=${o.id}&name=${encodeURIComponent(o.name)}&price=${o.price}&duration=${o.duration_min}`
    wx.navigateTo({ url: `/pages/book/book?${q}` })
  },
})
