import { Moon, Cloud, Sun } from 'lucide-react'
import { useTheme } from '../hooks/useTheme'

const THEMES = [
  { value: 'dark' as const, label: '深色', Icon: Moon },
  { value: 'dim' as const, label: '暗淡', Icon: Cloud },
  { value: 'light' as const, label: '浅色', Icon: Sun },
]

export function ThemeToggle() {
  const { theme, setTheme } = useTheme()

  return (
    <div className="theme-switch" role="group" aria-label="界面主题">
      {THEMES.map((t) => {
        const active = theme === t.value
        return (
          <button
            key={t.value}
            type="button"
            className={`theme-switch-btn ${active ? 'active' : ''}`}
            aria-pressed={active}
            onClick={() => setTheme(t.value)}
            title={`切换到${t.label}主题`}
          >
            <t.Icon size={14} strokeWidth={2} />
            <span>{t.label}</span>
          </button>
        )
      })}
    </div>
  )
}
