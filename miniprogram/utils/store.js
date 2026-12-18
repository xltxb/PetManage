// The store the customer picked, kept across launches.
const KEY = 'pawprint.pickedStore'

function pickedStore() {
  return wx.getStorageSync(KEY) || null
}

function pickStore(store) {
  wx.setStorageSync(KEY, { id: store.id, name: store.name, address: store.address || '' })
}

module.exports = { pickedStore, pickStore }
