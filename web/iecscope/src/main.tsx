import { StrictMode, useLayoutEffect, useMemo } from 'react'
import { createRoot } from 'react-dom/client'
import { QueryClientProvider } from '@tanstack/react-query'
import { ConfigProvider } from 'antd'
import zhCN from 'antd/locale/zh_CN'
import dayjs from 'dayjs'
import 'dayjs/locale/zh-cn'
import App from './App'
import { ThemeProvider, useTheme } from './hooks/useTheme'
import { buildAntdTheme } from './lib/antdTheme'
import { queryClient } from './lib/queryClient'
import './styles.css'

// 统一中文语言环境：日期面板、分页、空状态等内置文案不再混用英文。
dayjs.locale('zh-cn')

function ThemedRoot() {
  const { theme } = useTheme()
  const antdTheme = useMemo(() => buildAntdTheme(theme), [theme])

  // 静态 message/notification/modal 不在 React 上下文中渲染，通过 holderRender 同步主题。
  useLayoutEffect(() => {
    ConfigProvider.config({
      holderRender: (children) => (
        <ConfigProvider locale={zhCN} theme={antdTheme}>
          {children}
        </ConfigProvider>
      ),
    })
  }, [antdTheme])

  return (
    <QueryClientProvider client={queryClient}>
      <ConfigProvider locale={zhCN} theme={antdTheme}>
        <App />
      </ConfigProvider>
    </QueryClientProvider>
  )
}

createRoot(document.getElementById('root')!).render(
  <StrictMode>
    <ThemeProvider>
      <ThemedRoot />
    </ThemeProvider>
  </StrictMode>,
)
