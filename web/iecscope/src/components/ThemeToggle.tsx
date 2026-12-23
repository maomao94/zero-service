import { Segmented } from 'antd'
import { Cloud, Moon, Sun } from 'lucide-react'
import { useTheme } from '../hooks/useTheme'
import type { Theme } from '../hooks/useTheme'

const THEMES: Array<{ value: Theme; label: string; Icon: typeof Moon }> = [
  { value: 'dark', label: '深色', Icon: Moon },
  { value: 'dim', label: '暗淡', Icon: Cloud },
  { value: 'light', label: '浅色', Icon: Sun },
]

/** 主题切换器：使用 Ant Design Segmented，样式与主题 Token 统一。 */
export function ThemeToggle() {
  const { theme, setTheme } = useTheme()

  return (
    <Segmented
      block
      size="small"
      className="theme-switch"
      aria-label="界面主题"
      value={theme}
      onChange={(value) => setTheme(value as Theme)}
      options={THEMES.map(({ value, label, Icon }) => ({
        value,
        label: (
          <span className="theme-switch-label">
            <Icon size={13} />
            <span>{label}</span>
          </span>
        ),
      }))}
    />
  )
}
