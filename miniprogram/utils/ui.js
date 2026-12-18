// errorText turns a thrown error into a line for the customer.
function errorText(err) {
  if (err && err.status === 0) return '网络不太好，请稍后再试'
  return (err && err.message) || '出了点问题，请稍后再试'
}

function toast(title) {
  wx.showToast({ title, icon: 'none', duration: 2500 })
}

module.exports = { errorText, toast }
