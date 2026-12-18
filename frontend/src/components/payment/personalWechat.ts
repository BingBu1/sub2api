// This checkout is a signed QR target. It is not a browser-to-mini-program grant.
export function useWechatAlbum(method: string, payUrl: string, qrCode: string, ua: string): boolean {
  if (method !== 'wxpay' || !payUrl || payUrl !== qrCode || /MicroMessenger|wxwork|iPhone|iPad/i.test(ua)) return false
  const android = /Android/i.test(ua)
  if (!android && !/HarmonyOS|OpenHarmony|HUAWEI|HuaweiBrowser/i.test(ua)) return false
  if (!android && /Windows NT|Macintosh|Tablet|SmartTV/i.test(ua)) return false

  let url: URL
  try {
    url = new URL(payUrl)
  } catch {
    return false
  }
  if (url.origin !== 'https://28548.z-pay.cn' || url.pathname !== '/pay/wxpay2/index2' || url.username || url.password) return false
  return url.searchParams.getAll('O_id').length === 1 && /^[0-9]{1,32}$/.test(url.searchParams.get('O_id') || '')
}
