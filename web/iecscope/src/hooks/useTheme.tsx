import { createContext, useCallback, useContext, useEffect, useMemo, useState } from 'react'
import type { ReactNode } from 'react'

export type Theme = 'light' | 'dark' | 'dim'

const STORAGE_KEY = 'zero.iecscope.theme'

export interface ChartTheme {
  palette: string[]
  text: string
  text2: string
  text3: string
  axisLine: string
  splitLine: string
  tooltipBg: string
  tooltipBorder: string
  tooltipText: string
  legend: string
  axisPointer: string
  areaStart: string
  blue: string
  green: string
  amber: string
  purple: string
  cyan: string
  orange: string
  red: string
  accent: string
}

// ECharts 使用 Canvas 渲染，无法直接解析 CSS 变量，这里与 styles.css 保持同一套主题色值。
const CHART_THEMES: Record<Theme, ChartTheme> = {
  light: {
    palette: ['#1677ff', '#52c41a', '#faad14', '#eb2f96', '#722ed1', '#13c2c2', '#fa541c', '#2f54eb', '#a0d911', '#fadb14', '#d4380d', '#08979c'],
    text: '#0f2029',
    text2: '#3c5663',
    text3: '#637880',
    axisLine: '#dae4e7',
    splitLine: '#e8eef0',
    tooltipBg: '#ffffff',
    tooltipBorder: '#dae4e7',
    tooltipText: '#0f2029',
    legend: '#3c5663',
    axisPointer: '#b6dad8',
    areaStart: '#0b7c7b',
    blue: '#1677ff',
    green: '#52c41a',
    amber: '#faad14',
    purple: '#722ed1',
    cyan: '#13c2c2',
    orange: '#fa8c16',
    red: '#ff4d4f',
    accent: '#0b7c7b',
  },
  dark: {
    palette: ['#4f9cff', '#5fd08b', '#f2ba55', '#f06bb0', '#a47bff', '#3fd6d6', '#ff8a4c', '#6b8cff', '#b6e33a', '#ffd666', '#ff7a6b', '#36cfc9'],
    text: '#e6eff2',
    text2: '#b1c5cc',
    text3: '#8aa0a9',
    axisLine: '#1d323c',
    splitLine: '#162a33',
    tooltipBg: '#12232b',
    tooltipBorder: '#1d323c',
    tooltipText: '#e6eff2',
    legend: '#b1c5cc',
    axisPointer: '#2fb3ad',
    areaStart: '#2fb3ad',
    blue: '#4f9cff',
    green: '#5fd08b',
    amber: '#f2ba55',
    purple: '#a47bff',
    cyan: '#3fd6d6',
    orange: '#ff9c45',
    red: '#e0796f',
    accent: '#2fb3ad',
  },
  dim: {
    palette: ['#55a6ff', '#63d694', '#f4c266', '#f478b8', '#b08cff', '#4de0e0', '#ff9a5c', '#7896ff', '#bce84a', '#ffe07a', '#ff8677', '#45d8d3'],
    text: '#f1f5f9',
    text2: '#cbd5e1',
    text3: '#94a3b8',
    axisLine: '#2a4350',
    splitLine: '#1b343f',
    tooltipBg: '#1d3a44',
    tooltipBorder: '#2a4350',
    tooltipText: '#f1f5f9',
    legend: '#cbd5e1',
    axisPointer: '#38bfc6',
    areaStart: '#38bfc6',
    blue: '#55a6ff',
    green: '#63d694',
    amber: '#f4c266',
    purple: '#b08cff',
    cyan: '#4de0e0',
    orange: '#ffa25a',
    red: '#eb8d84',
    accent: '#38bfc6',
  },
}

function isTheme(value: unknown): value is Theme {
  return value === 'light' || value === 'dark' || value === 'dim'
}

function getInitialTheme(): Theme {
  try {
    const stored = localStorage.getItem(STORAGE_KEY)
    if (isTheme(stored)) return stored
  } catch {
    // localStorage 不可用时回退默认主题
  }
  return 'light' // 默认浅色主题，与工作台一致
}

function applyTheme(theme: Theme) {
  if (theme === 'light') {
    document.documentElement.removeAttribute('data-theme')
  } else {
    document.documentElement.setAttribute('data-theme', theme)
  }
  const meta = document.querySelector('meta[name="theme-color"]')
  if (meta) {
    meta.setAttribute('content', theme === 'light' ? '#edf1f3' : theme === 'dark' ? '#081216' : '#0f1c23')
  }
  try {
    localStorage.setItem(STORAGE_KEY, theme)
  } catch {
    // localStorage 不可用时不影响本次会话主题切换
  }
}

interface ThemeContextValue {
  theme: Theme
  setTheme: (theme: Theme) => void
  chartTheme: ChartTheme
}

const ThemeContext = createContext<ThemeContextValue | null>(null)

export function ThemeProvider({ children }: { children: ReactNode }) {
  const [theme, setThemeState] = useState<Theme>(getInitialTheme)

  const setTheme = useCallback((next: Theme) => {
    applyTheme(next)
    setThemeState(next)
  }, [])

  useEffect(() => {
    applyTheme(theme)
  }, [theme])

  // 多标签页之间同步主题切换
  useEffect(() => {
    function handleStorage(event: StorageEvent) {
      if (event.key !== STORAGE_KEY || !isTheme(event.newValue)) return
      applyTheme(event.newValue)
      setThemeState(event.newValue)
    }
    window.addEventListener('storage', handleStorage)
    return () => window.removeEventListener('storage', handleStorage)
  }, [])

  const value = useMemo<ThemeContextValue>(
    () => ({ theme, setTheme, chartTheme: CHART_THEMES[theme] }),
    [theme, setTheme],
  )

  return <ThemeContext.Provider value={value}>{children}</ThemeContext.Provider>
}

export function useTheme(): ThemeContextValue {
  const ctx = useContext(ThemeContext)
  if (!ctx) {
    throw new Error('useTheme 必须在 ThemeProvider 内使用')
  }
  return ctx
}

export function useChartTheme(): ChartTheme {
  return useTheme().chartTheme
}
