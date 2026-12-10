import { message } from 'antd'

// copyText 优先使用 Clipboard API；HTTP 非安全上下文（如内网 IP）回退到 textarea 复制。
export async function copyText(text: string, label: string) {
  try {
    if (navigator.clipboard && window.isSecureContext) {
      await navigator.clipboard.writeText(text)
    } else {
      const textarea = document.createElement('textarea')
      textarea.value = text
      textarea.style.position = 'fixed'
      textarea.style.opacity = '0'
      document.body.appendChild(textarea)
      textarea.select()
      document.execCommand('copy')
      document.body.removeChild(textarea)
    }
    message.success(`${label} 已复制`)
  } catch {
    message.error('复制失败，请手动选择文本复制')
  }
}
