import type { CSSProperties } from 'react'

// 下拉选项分类标签统一配色，保证各通用组件中同类信息颜色一致。
export const OPTION_TAG_COLORS = {
  station: 'purple',
  link: 'blue',
  deviceType: 'cyan',
  endpoint: 'orange',
  count: 'green',
} as const

export const OPTION_TAG_STYLE: CSSProperties = {
  margin: 0,
  fontSize: '11px',
  lineHeight: '18px',
}
