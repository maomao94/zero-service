import { useEffect, useRef, useState } from 'react'
import { Alert, Button, Descriptions, InputNumber, Modal, Select, Space, message } from 'antd'
import { ExclamationCircleFilled } from '@ant-design/icons'
import { invoke } from '../lib/api'
import type { Settings } from '../lib/api'
import type { LinkItem } from '../types'

// ========================================
// 链路命令（不改变设备状态）
// ========================================

export type LinkCommandKey = 'test' | 'interrogation'

export interface LinkCommandDef {
  key: LinkCommandKey
  label: string
  /** 网关方法名，必须与 app/openapi/internal/dispatch/ieccaller.go 完全一致 */
  method: string
  asdu: string
  typeId: number
  cot: string
  qualifier: string
  /** 命令影响说明 */
  detail: string
}

export const LINK_COMMAND_DEFS: Record<LinkCommandKey, LinkCommandDef> = {
  test: {
    key: 'test',
    label: '测试命令',
    method: 'ieccaller.sendTestCmd',
    asdu: 'C_TS_TA_1',
    typeId: 107,
    cot: '6 激活',
    qualifier: '无（测试命令自带 CP56Time2a 时标）',
    detail: '校验链路与从站应用层是否可达，不改变设备状态；接口不等待回执，成功仅代表命令已写入链路。',
  },
  interrogation: {
    key: 'interrogation',
    label: '总召唤',
    method: 'ieccaller.sendInterrogationCmd',
    asdu: 'C_IC_NA_1',
    typeId: 100,
    cot: '6 激活',
    qualifier: 'QOI=20（站总召唤）',
    detail: '将请求从站上送全部点位当前值，短时间内可能产生较多报文。',
  },
}

function endpointText(link?: LinkItem): string {
  if (!link?.host) return '暂无从站地址'
  return `${link.host}:${link.port}`
}

interface Props {
  open: boolean
  settings: Settings
  def: LinkCommandDef
  /** 装置目录入口：目标装置固定，不再选择 */
  link?: LinkItem
  /** 场站入口：按场站加载装置供选择 */
  stationId?: string
  onClose: () => void
  onError: (message: string) => void
  /** 下发成功后的回调，用于清理页面级错误提示 */
  onSent?: () => void
}

const LINK_COMMAND_PAGE_SIZE = 20

/**
 * 链路命令弹窗：测试命令 / 总召唤。
 *
 * 装置目录直接传入 link；场站概览只传 stationId，弹窗内必须先选择装置。
 * 总召唤在同一次弹窗内进入第二步确认，避免叠加两层 Modal。
 */
export function LinkCommandModal(props: Props) {
  const [step, setStep] = useState<'config' | 'confirm'>('config')
  const [links, setLinks] = useState<LinkItem[]>([])
  const [linksLoading, setLinksLoading] = useState(false)
  const [linksTotal, setLinksTotal] = useState(0)
  const linksLoadingRef = useRef(false)
  const linksPageRef = useRef(1)
  const linksRequestSeq = useRef(0)
  const [linkId, setLinkId] = useState(props.link?.linkId ?? '')
  const [coa, setCoa] = useState<number | null>(1)
  const [sending, setSending] = useState(false)

  const selectedLink = props.link ?? links.find((link) => link.linkId === linkId)

  async function loadLinksPage(page: number, reset: boolean) {
    if (props.link || !props.stationId) return
    if (linksLoadingRef.current && !reset) return
    const seq = reset ? ++linksRequestSeq.current : linksRequestSeq.current
    linksLoadingRef.current = true
    setLinksLoading(true)
    try {
      const res = await invoke<{ items: LinkItem[]; total?: number }>(props.settings, 'iecscope.listLinks', {
        stationId: props.stationId,
        pageNum: page,
        pageSize: LINK_COMMAND_PAGE_SIZE,
      })
      if (seq !== linksRequestSeq.current) return
      const loaded = res.items ?? []
      const total = res.total ?? loaded.length
      linksPageRef.current = page
      setLinksTotal(total)
      setLinks((prev) => (reset ? loaded : [...prev, ...loaded]))
      // 单装置场站直接带出目标，省掉一次无意义的选择
      if (reset && total === 1 && loaded.length === 1) setLinkId(loaded[0].linkId)
    } catch (error) {
      if (seq !== linksRequestSeq.current) return
      const msg = error instanceof Error ? error.message : String(error)
      props.onError(msg)
      message.error(`加载装置失败：${msg}`)
    } finally {
      if (seq === linksRequestSeq.current) {
        linksLoadingRef.current = false
        setLinksLoading(false)
      }
    }
  }

  useEffect(() => {
    if (props.link || !props.stationId) return
    setLinkId('')
    setLinks([])
    setLinksTotal(0)
    linksPageRef.current = 1
    void loadLinksPage(1, true)
    // 只在场站入口初始化一次；场站与装置入口互斥
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [props.stationId, props.link, props.settings])

  function handlePopupScroll(event: React.UIEvent<HTMLDivElement>) {
    const target = event.currentTarget
    if (!props.stationId || linksLoadingRef.current || links.length >= linksTotal) return
    if (target.scrollHeight - target.scrollTop - target.clientHeight <= 32) {
      void loadLinksPage(linksPageRef.current + 1, false)
    }
  }

  function validate(): number | null {
    if (!selectedLink) {
      message.warning('请选择要下发命令的装置')
      return null
    }
    if (!selectedLink.host) {
      message.warning('该装置暂无可用从站地址，无法下发命令')
      return null
    }
    if (coa === null || coa < 1 || coa > 65535) {
      message.warning('公共地址 COA 必须在 1～65535 之间（0 为无效地址）')
      return null
    }
    return Number(coa)
  }

  async function send(link: LinkItem, coaValue: number) {
    setSending(true)
    try {
      await invoke<Record<string, unknown>>(props.settings, props.def.method, {
        host: link.host.trim(),
        port: Number(link.port),
        coa: coaValue,
      })
      message.success(`${props.def.label}下发成功：${link.linkKey} ${link.host}:${link.port} · COA=${coaValue}`)
      props.onSent?.()
      props.onClose()
    } catch (error) {
      const msg = error instanceof Error ? error.message : String(error)
      props.onError(msg)
      message.error(`${props.def.label}下发失败：${msg}`)
    } finally {
      setSending(false)
    }
  }

  function submit() {
    const coaValue = validate()
    if (coaValue === null || !selectedLink) return
    // 总召唤先进入确认步骤，由第二步的「确认下发」真正执行
    if (props.def.key === 'interrogation' && step === 'config') {
      setStep('confirm')
      return
    }
    void send(selectedLink, coaValue)
  }

  const confirmRows = selectedLink
    ? [
        { label: '场站', value: selectedLink.stationId },
        { label: '装置', value: selectedLink.linkKey },
        { label: '从站', value: `${endpointText(selectedLink)} · COA ${coa}` },
        { label: '报文', value: `${props.def.asdu} · TypeId ${props.def.typeId}` },
        { label: '限定词', value: props.def.qualifier },
      ]
    : []

  return (
    <Modal
      open={props.open}
      title={step === 'confirm' ? '确认下发总召唤' : `下发链路命令 · ${props.def.label}`}
      width={620}
      maskClosable={false}
      destroyOnHidden
      okText="确认下发"
      cancelText="取消"
      confirmLoading={sending}
      okButtonProps={{ disabled: step === 'config' && !selectedLink?.host }}
      onOk={submit}
      onCancel={() => {
        if (!sending) props.onClose()
      }}
      footer={
        step === 'confirm' ? (
          <Space>
            <Button onClick={() => setStep('config')} disabled={sending}>
              返回修改
            </Button>
            <Button onClick={props.onClose} disabled={sending}>
              取消
            </Button>
            <Button type="primary" loading={sending} onClick={submit}>
              确认下发
            </Button>
          </Space>
        ) : undefined
      }
    >
      {step === 'confirm' ? (
        <div>
          <div style={{ display: 'flex', gap: 12, marginBottom: 16 }}>
            <ExclamationCircleFilled style={{ color: 'var(--warn)', fontSize: 20, marginTop: 2 }} />
            <div>
              <div style={{ fontSize: 15, fontWeight: 600 }}>确认向该装置下发总召唤？</div>
              <div style={{ marginTop: 2, color: 'var(--text-3)', fontSize: 13 }}>{props.def.detail}</div>
            </div>
          </div>
          <div
            style={{
              padding: '0 16px',
              background: 'var(--panel-2)',
              border: '1px solid var(--border)',
              borderRadius: 8,
            }}
          >
            {confirmRows.map((row, index) => (
              <div
                key={row.label}
                style={{
                  display: 'flex',
                  gap: 16,
                  padding: `${index === 0 ? 14 : 11}px 0`,
                  borderBottom: index < confirmRows.length - 1 ? '1px solid var(--border)' : 'none',
                }}
              >
                <span style={{ width: 64, flexShrink: 0, color: 'var(--text-3)', fontSize: 13 }}>{row.label}</span>
                <span style={{ flex: 1, wordBreak: 'break-all' }}>{row.value}</span>
              </div>
            ))}
          </div>
        </div>
      ) : (
        <div>
          <Descriptions
            column={1}
            colon={false}
            labelStyle={{ width: 92, color: 'var(--text-3)' }}
            contentStyle={{ fontWeight: 500 }}
            items={[
              { key: 'station', label: '场站', children: selectedLink?.stationId ?? props.stationId ?? '-' },
              props.link
                ? { key: 'link', label: '装置', children: props.link.linkKey }
                : {
                    key: 'link',
                    label: '装置',
                    children: (
                      <Select
                        style={{ width: '100%' }}
                        placeholder="选择要下发命令的装置"
                        value={linkId || undefined}
                        loading={linksLoading}
                        showSearch={{
                          filterOption: (input, option) =>
                            String(option?.label ?? '')
                              .toLowerCase()
                              .includes(input.trim().toLowerCase()),
                        }}
                        onChange={(value: string) => setLinkId(value)}
                        onPopupScroll={handlePopupScroll}
                        notFoundContent={linksLoading ? '加载中…' : '该场站暂无装置'}
                        options={links.map((link) => ({
                          value: link.linkId,
                          label: `${link.linkKey} · ${endpointText(link)}`,
                        }))}
                      />
                    ),
                  },
              {
                key: 'target',
                label: '目标从站',
                children: selectedLink ? endpointText(selectedLink) : '请先选择装置',
              },
              {
                key: 'coa',
                label: '公共地址 COA',
                children: (
                  <InputNumber
                    min={1}
                    max={65535}
                    precision={0}
                    value={coa}
                    onChange={(value) => setCoa(typeof value === 'number' ? value : null)}
                    style={{ width: 160 }}
                    disabled={!selectedLink || sending}
                  />
                ),
              },
              {
                key: 'asdu',
                label: '报文',
                children: `${props.def.asdu} · TypeId=${props.def.typeId} · COT=${props.def.cot}`,
              },
              { key: 'qualifier', label: '限定词', children: props.def.qualifier },
            ]}
          />
          <Alert
            style={{ marginTop: 16 }}
            type="warning"
            showIcon
            message={props.def.key === 'interrogation' ? '总召唤需要二次确认' : '链路命令说明'}
            description={props.def.detail}
          />
        </div>
      )}
    </Modal>
  )
}
