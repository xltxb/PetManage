const api = require('../../utils/api')
const { signedMoney, signedPoints, money, ledgerLabel, dateMinute } = require('../../utils/format')
const { loadPage } = require('../../utils/paging')
const { pickedStore } = require('../../utils/store')

Page({
  data: { kind: 'wallet', list: [], page: 0, hasMore: true, loading: false, error: '' },

  onLoad(query) {
    const kind = query.kind === 'points' ? 'points' : 'wallet'
    this.store = pickedStore()
    if (!this.store) {
      wx.switchTab({ url: '/pages/stores/stores' })
      return undefined
    }
    this.setData({ kind })
    wx.setNavigationBarTitle({ title: kind === 'points' ? '积分明细' : '储值明细' })
    return this.more(true)
  },

  onPullDownRefresh() {
    return this.more(true).then(() => wx.stopPullDownRefresh())
  },

  onReachBottom() {
    return this.more(false)
  },

  more(reset) {
    const kind = this.data.kind
    const points = kind === 'points'
    return loadPage(
      this,
      (page, size) => api.ledger(this.store.id, kind, page, size),
      (row) => ({
        id: row.id,
        label: ledgerLabel(kind, row.type),
        store: row.store_name,
        when: dateMinute(row.created_at),
        // A merge line moves no money; it marks where two accounts joined.
        amount: row.type === 'merge' ? '' : points ? signedPoints(row.amount) : signedMoney(row.amount),
        plus: row.amount >= 0,
        balance: points ? `${row.balance_after}` : money(row.balance_after),
      }),
      reset,
    )
  },

  retry() {
    return this.more(this.data.page === 0)
  },
})
