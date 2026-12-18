// loadPage fetches one page of a list into a page's data:
//   list, page (last loaded), hasMore, loading, error.
// fetch(page) returns the rows of that page; map turns a row into what the
// WXML shows. reset starts again from page 1.
const { errorText } = require('./ui')

const PAGE_SIZE = 20

async function loadPage(ctx, fetch, map, reset) {
  const d = ctx.data
  if (d.loading || (!reset && !d.hasMore)) return
  const page = reset ? 1 : d.page + 1
  ctx.setData({ loading: true, error: '' })
  try {
    const rows = await fetch(page, PAGE_SIZE)
    const list = (reset ? [] : d.list).concat(rows.map(map))
    ctx.setData({ list, page, hasMore: rows.length === PAGE_SIZE, loading: false })
  } catch (err) {
    ctx.setData({ loading: false, error: errorText(err) })
  }
}

module.exports = { loadPage, PAGE_SIZE }
