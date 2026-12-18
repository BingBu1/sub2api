import { describe, expect, it } from 'vitest'
import { useWechatAlbum } from '../personalWechat'

const checkout = 'https://28548.z-pay.cn/pay/wxpay2/index2?O_id=123456&time=1&sign=test'
describe('Z-Pay mobile checkout', () => {
  it.each(['Android 14 Mobile', 'Android 10 HUAWEI HuaweiBrowser', 'OpenHarmony 5.0 Phone'])('keeps the provider QR on %s', ua => {
    expect(useWechatAlbum('wxpay', checkout, checkout, ua)).toBe(true)
  })
  it.each(['iPhone Mobile', 'Windows NT', 'Android MicroMessenger', 'Android wxwork', 'Macintosh'])('preserves %s', ua => {
    expect(useWechatAlbum('wxpay', checkout, checkout, ua)).toBe(false)
  })
  it.each(['wxpay_official', 'alipay', 'usdt_trc20'])('preserves %s', method => {
    expect(useWechatAlbum(method, checkout, checkout, 'Android')).toBe(false)
  })
  it.each(['25720.z-pay.cn', '28548.z-pay.cn.example.org'])('leaves other hosts alone: %s', host => {
    const url = checkout.replace('28548.z-pay.cn', host)
    expect(useWechatAlbum('wxpay', url, url, 'Android')).toBe(false)
  })
  it('does not rewrite dedicated H5 or ambiguous order URLs', () => {
    expect(useWechatAlbum('wxpay', checkout, 'weixin://wxpay/example', 'Android')).toBe(false)
    const url = checkout + '&O_id=2'
    expect(useWechatAlbum('wxpay', url, url, 'Android')).toBe(false)
  })
})
