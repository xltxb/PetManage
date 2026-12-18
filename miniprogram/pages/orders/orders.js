const api = require('../../utils/api')
const { money, dateMinute, orderStatusLabel, bizTypeLabel, methodsLabel } = require('../../utils/format')
const { loadPage } = require('../../utils/paging')
const { pickedStore } = require('../../utils/store')

Page({
  data: { list: [], page: 0, hasMore: true, loading: false, error: '' },

  onLoad() {
    this.store = pickedStore()
    if (!this.store) {
      wx.switchTab({ url: '/pages/stores/stores' })
      return undefined
    }
    return this.more(true)
  },

  onPullDownRefresh() {
    return this.more(true).then(() => wx.stopPullDownRefresh())
  },

  onReachBottom() {
    return this.more(false)
  },

  more(reset) {
    return loadPage(
      this,
      (page, size) => api.orders(this.store.id, page, size),
      (o) => ({
        id: o.id,
        code: o.code,
        when: dateMinute(o.paid_at),
        store: o.store_name,
        type: bizTypeLabel(o.biz_type),
        status: orderStatusLabel(o.status),
        refunded: o.status === 'refunded',
        items: o.items.map((it, i) => ({
          key: i,
          name: it.name,
          quantity: it.quantity,
          amount: money(it.amount),
        })),
        total: money(o.total_amount),
        discount: o.discount_amount > 0 ? money(o.discount_amount) : '',
        paid: money(o.paid_amount),
        methods: methodsLabel(o.methods),
      }),
      reset,
    )
  },

  retry() {
    return this.more(this.data.page === 0)
  },
})
