import { Moon, Cloud, Sun } from 'lucide-react'
import { useTheme } from '../hooks/useTheme'

export function ThemeToggle() {
  const { theme, setTheme } = useTheme()

  const themes = [
    { value: 'dark' as const, label: '深色', Icon: Moon },
    { value: 'dim' as const, label: '暗淡', Icon: Cloud },
    { value: 'light' as const, label: '浅色', Icon: Sun },
  ]

  return (
    <div className="theme-toggle">
      {themes.map((t) => (
        <button
          key={t.value}
          type="button"
          className={`theme-btn ${theme === t.value ? 'active' : ''}`}
          onClick={() => setTheme(t.value)}
          title={t.label}
        >
          <t.Icon size={16} />
        </button>
      ))}
    </div>
  )
}
