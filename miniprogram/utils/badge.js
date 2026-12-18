// The unread count on the 消息 tab. Only for a customer already logged in:
// the badge is not worth a login.
const api = require('./api')
const { pickedStore } = require('./store')

const MESSAGES_TAB = 2

async function refreshBadge() {
  const store = pickedStore()
  if (!store || !api.isLoggedIn()) return
  try {
    const n = await api.unreadMessages(store.id)
    if (n > 0) wx.setTabBarBadge({ index: MESSAGES_TAB, text: n > 99 ? '99+' : String(n) })
    else wx.removeTabBarBadge({ index: MESSAGES_TAB })
  } catch (err) {
    // A badge is not worth an error message.
  }
}

function clearBadge() {
  wx.removeTabBarBadge({ index: MESSAGES_TAB })
}

module.exports = { refreshBadge, clearBadge, MESSAGES_TAB }
