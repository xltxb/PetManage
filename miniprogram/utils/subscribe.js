// Mini-program subscribe messages: WeChat sends a booking confirmation or a
// reminder only after the customer allowed it, once per "allow". The
// template IDs are loaded ahead (loadTemplates), because
// wx.requestSubscribeMessage must run straight from a tap, before any
// network wait.
const api = require('./api')

let cache = { storeId: 0, templates: {} }

async function loadTemplates(storeId) {
  try {
    const templates = await api.subscribeTemplates(storeId)
    cache = { storeId, templates: templates || {} }
  } catch (err) {
    cache = { storeId, templates: {} }
  }
  return cache.templates
}

function templatesFor(storeId, codes) {
  if (cache.storeId !== storeId) return []
  return codes.map((c) => cache.templates[c]).filter(Boolean)
}

// request asks to allow the given notifications and records what was
// allowed. It never fails: a declined or failed prompt only means no
// WeChat message (the 消息 page still has it). Call it from a tap handler
// before any await.
function request(storeId, codes) {
  const ids = templatesFor(storeId, codes)
  if (!ids.length || typeof wx.requestSubscribeMessage !== 'function') return Promise.resolve(0)
  return new Promise((resolve) => {
    wx.requestSubscribeMessage({
      tmplIds: ids,
      success: (res) => resolve(ids.filter((id) => res[id] === 'accept')),
      fail: () => resolve([]),
    })
  }).then(async (accepted) => {
    if (!accepted.length) return 0
    try {
      await api.subscribe(storeId, accepted)
    } catch (err) {
      return 0
    }
    return accepted.length
  })
}

function hasTemplate(storeId, code) {
  return templatesFor(storeId, [code]).length > 0
}

module.exports = { loadTemplates, request, hasTemplate }
