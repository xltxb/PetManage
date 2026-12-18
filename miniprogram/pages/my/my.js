const api = require('../../utils/api')
const { refreshBadge } = require('../../utils/badge')
const { dateTime, statusLabel, canCancel } = require('../../utils/format')
const { pickedStore } = require('../../utils/store')
const { errorText, toast } = require('../../utils/ui')

Page({
  data: { loading: true, error: '', noStore: false, list: [] },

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
      this.setData({ loading: false, noStore: true, list: [] })
      return
    }
    this.setData({ loading: true, error: '', noStore: false })
    try {
      const rows = await api.myAppointments(store.id)
      const list = rows.map((a) => ({
        ...a,
        when: dateTime(a.scheduled_start),
        statusText: statusLabel(a.status),
        cancellable: canCancel(a),
      }))
      this.setData({ list, loading: false })
    } catch (err) {
      this.setData({ loading: false, error: errorText(err) })
    }
  },

  goBook() {
    wx.switchTab({ url: '/pages/stores/stores' })
  },

  cancel(e) {
    const id = Number(e.currentTarget.dataset.id)
    const appt = this.data.list.find((a) => a.id === id)
    if (!appt) return undefined
    return new Promise((resolve) => {
      wx.showModal({
        title: '取消预约',
        content: `确定取消 ${appt.when} 的「${appt.service_name}」吗？`,
        confirmText: '取消预约',
        cancelText: '再想想',
        success: async ({ confirm }) => {
          if (confirm) {
            try {
              await api.cancelAppointment(id, appt.store_id)
              toast('已取消')
            } catch (err) {
              toast(errorText(err))
            }
            await this.load()
          }
          resolve()
        },
      })
    })
  },
})
