const api = require('../../utils/api')
const { dateMinute } = require('../../utils/format')
const { loadPage } = require('../../utils/paging')
const { pickedStore } = require('../../utils/store')
const { clearBadge } = require('../../utils/badge')

// Tab pages are opened with switchTab, the others with navigateTo.
const TAB_PAGES = ['/pages/stores/stores', '/pages/my/my', '/pages/messages/messages', '/pages/member/member']

Page({
  data: { noStore: false, list: [], page: 0, hasMore: true, loading: false, error: '', focus: 0 },

  // A WeChat template message can open this page with ?id=<message>.
  onLoad(query) {
    this.setData({ focus: Number(query && query.id) || 0 })
  },

  onShow() {
    return this.refresh()
  },

  onPullDownRefresh() {
    return this.refresh().then(() => wx.stopPullDownRefresh())
  },

  onReachBottom() {
    return this.more(false)
  },

  async refresh() {
    this.store = pickedStore()
    if (!this.store) {
      this.setData({ noStore: true, list: [] })
      return
    }
    this.setData({ noStore: false })
    await this.more(true)
    // Shown now: mark read. The dots stay for this visit.
    if (this.data.list.some((m) => !m.read)) {
      try {
        await api.readMessages(this.store.id)
        clearBadge()
      } catch (err) {
        // Read state is not worth an error; the next visit retries.
      }
    }
  },

  more(reset) {
    return loadPage(
      this,
      (page, size) => api.messages(this.store.id, page, size),
      (m) => ({
        id: m.id,
        title: m.title,
        content: m.content,
        store: m.store_name,
        when: dateMinute(m.created_at),
        read: m.read,
        link: m.link,
      }),
      reset,
    )
  },

  retry() {
    return this.more(this.data.page === 0)
  },

  open(e) {
    const link = e.currentTarget.dataset.link
    if (!link) return
    if (TAB_PAGES.includes(link)) wx.switchTab({ url: link })
    else wx.navigateTo({ url: link })
  },

  goStores() {
    wx.switchTab({ url: '/pages/stores/stores' })
  },
})
