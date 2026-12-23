import { theme as antdTheme } from 'antd'
import type { ThemeConfig } from 'antd'
import type { Theme } from '../hooks/useTheme'

interface ThemeTokens {
  primary: string
  success: string
  warning: string
  error: string
  bgLayout: string
  bgContainer: string
  bgElevated: string
  bgHover: string
  bgSpotlight: string
  border: string
  borderSecondary: string
  text: string
  textSecondary: string
  textTertiary: string
  textQuaternary: string
  fillAlter: string
  fillSecondary: string
  fillTertiary: string
  fillQuaternary: string
  accentSoft: string
  accentLine: string
  shadow: string
  shadowSecondary: string
}

const TOKENS: Record<Theme, ThemeTokens> = {
  light: {
    primary: '#0b7c7b',
    success: '#12795a',
    warning: '#96621a',
    error: '#ab4038',
    bgLayout: '#edf1f3',
    bgContainer: '#ffffff',
    bgElevated: '#ffffff',
    bgHover: '#f5f8f9',
    bgSpotlight: '#0f2029',
    border: '#dae4e7',
    borderSecondary: '#e8eef0',
    text: '#0f2029',
    textSecondary: '#3c5663',
    textTertiary: '#637880',
    textQuaternary: '#87979d',
    fillAlter: '#f5f8f9',
    fillSecondary: '#edf2f4',
    fillTertiary: '#f3f7f8',
    fillQuaternary: '#f8fafb',
    accentSoft: '#e3f2f1',
    accentLine: '#b6dad8',
    shadow: '0 1px 2px rgba(15, 32, 41, 0.04), 0 8px 24px rgba(15, 32, 41, 0.08)',
    shadowSecondary: '0 6px 16px rgba(15, 32, 41, 0.12), 0 3px 6px rgba(15, 32, 41, 0.08)',
  },
  dark: {
    primary: '#2fb3ad',
    success: '#3fbb8b',
    warning: '#d9a34a',
    error: '#e0796f',
    bgLayout: '#081216',
    bgContainer: '#0e1c23',
    bgElevated: '#12232b',
    bgHover: '#12232b',
    bgSpotlight: '#e6eff2',
    border: '#1d323c',
    borderSecondary: '#172a33',
    text: '#e6eff2',
    textSecondary: '#b1c5cc',
    textTertiary: '#8aa0a9',
    textQuaternary: '#6d858f',
    fillAlter: '#12232b',
    fillSecondary: '#162b34',
    fillTertiary: '#0c1a20',
    fillQuaternary: '#0a161c',
    accentSoft: '#10302f',
    accentLine: '#1f4a48',
    shadow: '0 1px 2px rgba(0, 0, 0, 0.4), 0 12px 28px -20px rgba(0, 0, 0, 0.8)',
    shadowSecondary: '0 8px 24px rgba(0, 0, 0, 0.55), 0 2px 6px rgba(0, 0, 0, 0.35)',
  },
  dim: {
    primary: '#38bfc6',
    success: '#4ec98f',
    warning: '#e5b75f',
    error: '#eb8d84',
    bgLayout: '#0f1c23',
    bgContainer: '#162b34',
    bgElevated: '#1d3a44',
    bgHover: '#1d3a44',
    bgSpotlight: '#f1f5f9',
    border: '#2a4350',
    borderSecondary: '#223a46',
    text: '#f1f5f9',
    textSecondary: '#cbd5e1',
    textTertiary: '#94a3b8',
    textQuaternary: '#72879b',
    fillAlter: '#1d3a44',
    fillSecondary: '#203f4a',
    fillTertiary: '#13262e',
    fillQuaternary: '#112128',
    accentSoft: '#153a3c',
    accentLine: '#2a5a5d',
    shadow: '0 1px 2px rgba(0, 0, 0, 0.3), 0 8px 20px rgba(0, 0, 0, 0.5)',
    shadowSecondary: '0 8px 24px rgba(0, 0, 0, 0.5), 0 2px 6px rgba(0, 0, 0, 0.35)',
  },
}

export function buildAntdTheme(theme: Theme): ThemeConfig {
  const t = TOKENS[theme]
  const isDark = theme !== 'light'
  return {
    algorithm: isDark ? antdTheme.darkAlgorithm : antdTheme.defaultAlgorithm,
    token: {
      colorPrimary: t.primary,
      colorInfo: t.primary,
      colorLink: t.primary,
      colorSuccess: t.success,
      colorWarning: t.warning,
      colorError: t.error,
      colorBgLayout: t.bgLayout,
      colorBgContainer: t.bgContainer,
      colorBgElevated: t.bgElevated,
      colorBgSpotlight: t.bgSpotlight,
      colorBorder: t.border,
      colorBorderSecondary: t.borderSecondary,
      colorText: t.text,
      colorTextSecondary: t.textSecondary,
      colorTextTertiary: t.textTertiary,
      colorTextQuaternary: t.textQuaternary,
      colorFillAlter: t.fillAlter,
      colorFillSecondary: t.fillSecondary,
      colorFillTertiary: t.fillTertiary,
      colorFillQuaternary: t.fillQuaternary,
      controlItemBgHover: t.bgHover,
      controlItemBgActive: t.accentSoft,
      controlItemBgActiveHover: t.accentSoft,
      colorSplit: t.border,
      borderRadius: 8,
      borderRadiusLG: 10,
      borderRadiusSM: 6,
      wireframe: false,
      fontFamily: 'Inter, "PingFang SC", "Microsoft YaHei", -apple-system, BlinkMacSystemFont, sans-serif',
      boxShadow: t.shadow,
      boxShadowSecondary: t.shadowSecondary,
    },
    components: {
      Table: {
        headerBg: t.fillAlter,
        headerColor: t.textSecondary,
        headerSplitColor: 'transparent',
        borderColor: t.borderSecondary,
        rowHoverBg: t.bgHover,
        rowSelectedBg: t.accentSoft,
        rowSelectedHoverBg: t.accentSoft,
        fixedHeaderSortActiveBg: t.fillSecondary,
        cellPaddingBlock: 11,
        cellPaddingInline: 12,
      },
      Card: {
        headerBg: 'transparent',
        extraColor: t.textSecondary,
      },
      Modal: {
        contentBg: t.bgContainer,
        headerBg: t.bgContainer,
        titleColor: t.text,
      },
      Tabs: {
        itemColor: t.textSecondary,
        itemHoverColor: t.text,
        itemSelectedColor: t.primary,
        inkBarColor: t.primary,
      },
      Segmented: {
        trackBg: t.fillSecondary,
        itemColor: t.textSecondary,
        itemHoverColor: t.text,
        itemSelectedBg: t.bgContainer,
        itemSelectedColor: t.text,
      },
      Tooltip: {
        colorBgSpotlight: theme === 'light' ? '#0f2029' : '#1d3a44',
      },
      Alert: {
        withDescriptionPadding: '12px 16px',
      },
      Button: {
        primaryShadow: isDark ? 'none' : '0 1px 2px rgba(11, 124, 123, 0.18)',
        defaultShadow: 'none',
      },
    },
  }
}
