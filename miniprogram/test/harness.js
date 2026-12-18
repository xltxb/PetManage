// A small stand-in for the mini-program runtime, enough to drive the pages'
// logic in Node: Page(), setData, storage, wx.request, navigation and toasts.
const path = require('node:path')

const ROOT = path.join(__dirname, '..')

function fakeWx(routes) {
  const storage = {}
  const log = { requests: [], nav: [], toasts: [], modals: [] }
  const wx = {
    log,
    storage,
    modalAnswer: true,
    getAccountInfoSync: () => ({ miniProgram: { appId: 'wxTEST' } }),
    login: ({ success }) => success({ code: 'code-1' }),
    getStorageSync: (k) => storage[k],
    setStorageSync: (k, v) => { storage[k] = v },
    removeStorageSync: (k) => { delete storage[k] },
    request(opts) {
      log.requests.push(opts)
      const u = new URL(opts.url)
      const key = `${opts.method} ${u.pathname.replace(/^\/api\/v1/, '')}`
      const handler = routes[key]
      setImmediate(() => {
        if (!handler) return opts.success({ statusCode: 404, data: { code: 40400, message: `no route ${key}` } })
        const [status, body] = handler({ ...opts, query: Object.fromEntries(u.searchParams) })
        if (status === 0) return opts.fail({ errMsg: 'request:fail' })
        return opts.success({ statusCode: status, data: body })
      })
    },
    navigateTo: ({ url }) => log.nav.push(['navigateTo', url]),
    redirectTo: ({ url }) => log.nav.push(['redirectTo', url]),
    switchTab: ({ url }) => log.nav.push(['switchTab', url]),
    showToast: ({ title }) => log.toasts.push(title),
    showModal: (opts) => { log.modals.push(opts); setImmediate(() => opts.success({ confirm: wx.modalAnswer })) },
    setNavigationBarTitle: () => {},
    // Answers each template with wx.subscribeAnswer[id] (default "reject").
    subscribeAnswer: {},
    requestSubscribeMessage: (opts) => {
      log.subscribePrompts = (log.subscribePrompts || []).concat([opts.tmplIds])
      const res = {}
      opts.tmplIds.forEach((id) => { res[id] = wx.subscribeAnswer[id] || 'reject' })
      setImmediate(() => opts.success(res))
    },
    setTabBarBadge: ({ index, text }) => { log.badge = { index, text } },
    removeTabBarBadge: ({ index }) => { log.badge = { index, text: '' } },
    stopPullDownRefresh: () => {},
  }
  return wx
}

// setPath applies one setData key, including 'a.b' paths.
function setPath(obj, key, value) {
  const parts = key.split('.')
  let o = obj
  for (const p of parts.slice(0, -1)) o = o[p]
  o[parts[parts.length - 1]] = value
}

// loadPage runs a page file with a fresh module cache and returns its instance.
function loadPage(name, wx) {
  for (const k of Object.keys(require.cache)) if (k.startsWith(ROOT)) delete require.cache[k]
  global.wx = wx
  let def = null
  global.Page = (d) => { def = d }
  require(path.join(ROOT, 'pages', name, `${name}.js`))
  const page = { ...def, data: JSON.parse(JSON.stringify(def.data)) }
  page.setData = (patch) => { for (const k of Object.keys(patch)) setPath(page.data, k, patch[k]) }
  return page
}

const ok = (data, status = 200) => [status, { code: 0, message: 'ok', data }]
const fail = (status, code, message) => [status, { code, message }]
const tap = (dataset) => ({ currentTarget: { dataset } })
const tick = () => new Promise((r) => setImmediate(r))

module.exports = { fakeWx, loadPage, ok, fail, tap, tick }
