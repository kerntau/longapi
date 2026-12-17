import { sanitizeUrl } from '@/utils/url'

/** 后端会保存中文默认值，仅内置副标题随界面语言切换。 */
export function resolveSiteSubtitle(value: string | undefined, localizedDefault: string): string {
  if (!value?.trim() || value.trim() === '一个接口，连接多种 AI 模型。') {
    return localizedDefault
  }
  return value
}

export function updateFavicon(logoUrl: string): void {
  const sanitizedLogoUrl = sanitizeUrl(logoUrl, {
    allowRelative: true,
    allowDataUrl: true,
  })
  if (!sanitizedLogoUrl) {
    return
  }

  let link = document.querySelector<HTMLLinkElement>('link[rel="icon"]')
  if (!link) {
    link = document.createElement('link')
    link.rel = 'icon'
    document.head.appendChild(link)
  }

  if (/\.png(?:[?#]|$)|^data:image\/png[;,]/i.test(sanitizedLogoUrl)) {
    link.type = 'image/png'
  } else {
    link.type = sanitizedLogoUrl.endsWith('.svg') ? 'image/svg+xml' : 'image/x-icon'
  }
  link.href = sanitizedLogoUrl
}
