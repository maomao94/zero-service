import { useMemo, useState } from 'react'
import {
  Alert,
  Button,
  Card,
  Col,
  Collapse,
  Descriptions,
  Divider,
  Form,
  Input,
  InputNumber,
  Modal,
  Radio,
  Row,
  Segmented,
  Select,
  Space,
  Tag,
  Tooltip,
  Typography,
  message,
} from 'antd'
import type { ColumnsType } from 'antd/es/table'
import { CopyOutlined, ImportOutlined, ReloadOutlined, SendOutlined } from '@ant-design/icons'
import { ApiError, describeError, invoke } from '../lib/api'
import type { Settings } from '../lib/api'
import { LinkSelect, StationSelect, EllipsisText, ResizableTable } from '../components'
import { copyText } from '../lib/clipboard'
import type { LinkItem } from '../types'

interface Props {
  settings: Settings
  onError: (message: string) => void
}

// ========================================
// 命令定义：与 app/ieccaller/ieccaller.proto 一一对应
// ========================================

type CommandKey =
  | 'test'
  | 'interrogation'
  | 'counterInterrogation'
  | 'read'
  | 'single'
  | 'double'
  | 'step'
  | 'setpointNormalized'
  | 'setpointScaled'
  | 'setpointFloat'
  | 'bitstring'

type CommandGroup = 'link' | 'control'

interface CommandDef {
  key: CommandKey
  label: string
  group: CommandGroup
  /** 网关方法名，必须与 app/openapi/internal/dispatch/ieccaller.go 完全一致 */
  method: string
  asdu: string
  typeId: number
  /** withTime=true 时使用的 TypeId */
  typeIdWithTime?: number
  supportsTime: boolean
  needIoa: boolean
  needValue: boolean
  cot: string
  qualifier: string
  summary: string
  /** true 表示会直接操作现场设备 */
  danger: boolean
}

const COMMAND_DEFS: CommandDef[] = [
  {
    key: 'test',
    label: '测试命令',
    group: 'link',
    method: 'ieccaller.sendTestCmd',
    asdu: 'C_TS_TA_1',
    typeId: 107,
    supportsTime: false,
    needIoa: false,
    needValue: false,
    cot: '6 激活',
    qualifier: '无（测试命令自带 CP56Time2a 时标）',
    summary: '校验链路与从站应用层是否可达，不改变设备状态，接口不等待从站回执。',
    danger: false,
  },
  {
    key: 'interrogation',
    label: '总召唤',
    group: 'link',
    method: 'ieccaller.sendInterrogationCmd',
    asdu: 'C_IC_NA_1',
    typeId: 100,
    supportsTime: false,
    needIoa: false,
    needValue: false,
    cot: '6 激活',
    qualifier: 'QOI=20（站总召唤）',
    summary: '请求从站上送全部点位的当前值，接口不等待从站回执。',
    danger: false,
  },
  {
    key: 'counterInterrogation',
    label: '累计量召唤',
    group: 'link',
    method: 'ieccaller.sendCounterInterrogationCmd',
    asdu: 'C_CI_NA_1',
    typeId: 101,
    supportsTime: false,
    needIoa: false,
    needValue: false,
    cot: '6 激活',
    qualifier: 'QCC：RQT=5（总请求），FRZ=0（读，无冻结/复位）',
    summary: '请求从站上送累计量（电度等）数据，接口不等待从站回执。',
    danger: false,
  },
  {
    key: 'read',
    label: '读命令',
    group: 'link',
    method: 'ieccaller.sendReadCmd',
    asdu: 'C_RD_NA_1',
    typeId: 102,
    supportsTime: false,
    needIoa: true,
    needValue: false,
    cot: '5 请求',
    qualifier: '无',
    summary: '按信息对象地址读取单个点位的当前值，接口不等待从站回执。',
    danger: false,
  },
  {
    key: 'single',
    label: '单点命令',
    group: 'control',
    method: 'ieccaller.sendSingleCommand',
    asdu: 'C_SC_NA_1',
    typeId: 45,
    typeIdWithTime: 58,
    supportsTime: true,
    needIoa: true,
    needValue: true,
    cot: '6 激活',
    qualifier: 'QOC：QU=0（无附加定义），S/E=执行',
    summary: '控制单点对象（开关、接触器等）。SCS：0=分，1=合。',
    danger: true,
  },
  {
    key: 'double',
    label: '双点命令',
    group: 'control',
    method: 'ieccaller.sendDoubleCommand',
    asdu: 'C_DC_NA_1',
    typeId: 46,
    typeIdWithTime: 59,
    supportsTime: true,
    needIoa: true,
    needValue: true,
    cot: '6 激活',
    qualifier: 'QOC：QU=0（无附加定义），S/E=执行',
    summary: '控制双点对象。DCS：1=合（DCO_ON），2=分（DCO_OFF）。',
    danger: true,
  },
  {
    key: 'step',
    label: '档位调节命令',
    group: 'control',
    method: 'ieccaller.sendStepCommand',
    asdu: 'C_RC_NA_1',
    typeId: 47,
    typeIdWithTime: 60,
    supportsTime: true,
    needIoa: true,
    needValue: true,
    cot: '6 激活',
    qualifier: 'QOC：QU=0（无附加定义），S/E=执行',
    summary: '对可调档位对象执行升/降一步。RCS：1=降一步（SCO_DOWN），2=升一步（SCO_UP）。',
    danger: true,
  },
  {
    key: 'setpointNormalized',
    label: '归一化设点',
    group: 'control',
    method: 'ieccaller.sendSetpointNormalized',
    asdu: 'C_SE_NA_1',
    typeId: 48,
    typeIdWithTime: 61,
    supportsTime: true,
    needIoa: true,
    needValue: true,
    cot: '6 激活',
    qualifier: 'QOS：QL=0（默认），S/E=执行',
    summary: '写入归一化设定值。NVA：-32768～32767 对应 -1.0～1.0。',
    danger: true,
  },
  {
    key: 'setpointScaled',
    label: '标度化设点',
    group: 'control',
    method: 'ieccaller.sendSetpointScaled',
    asdu: 'C_SE_NB_1',
    typeId: 49,
    typeIdWithTime: 62,
    supportsTime: true,
    needIoa: true,
    needValue: true,
    cot: '6 激活',
    qualifier: 'QOS：QL=0（默认），S/E=执行',
    summary: '写入标度化设定值，取值 -32768～32767。',
    danger: true,
  },
  {
    key: 'setpointFloat',
    label: '浮点设点',
    group: 'control',
    method: 'ieccaller.sendSetpointFloat',
    asdu: 'C_SE_NC_1',
    typeId: 50,
    typeIdWithTime: 63,
    supportsTime: true,
    needIoa: true,
    needValue: true,
    cot: '6 激活',
    qualifier: 'QOS：QL=0（默认），S/E=执行',
    summary: '写入 IEEE 754 单精度短浮点设定值，有效数字不超过 7 位。proto 字段类型为 string。',
    danger: true,
  },
  {
    key: 'bitstring',
    label: '32 位位串命令',
    group: 'control',
    method: 'ieccaller.sendBitstringCommand',
    asdu: 'C_BO_NA_1',
    typeId: 51,
    typeIdWithTime: 64,
    supportsTime: true,
    needIoa: true,
    needValue: true,
    cot: '6 激活',
    qualifier: '无（位串命令不带限定词）',
    summary: '下发 32 位位串控制值，取值 0～4294967295。',
    danger: true,
  },
]

const COMMAND_MAP = new Map<CommandKey, CommandDef>(COMMAND_DEFS.map((def) => [def.key, def]))

const COMMAND_OPTIONS = [
  {
    label: '链路命令（不改变设备状态）',
    options: COMMAND_DEFS.filter((def) => def.group === 'link').map((def) => ({
      value: def.key,
      label: `${def.label} · ${def.asdu} (${def.typeId})`,
    })),
  },
  {
    label: '控制命令（直接操作现场设备）',
    options: COMMAND_DEFS.filter((def) => def.group === 'control').map((def) => ({
      value: def.key,
      label: `${def.label} · ${def.asdu} (${def.typeId})`,
    })),
  },
]

// ========================================
// 值与回执格式化
// ========================================

function typeIdOf(def: CommandDef, withTime: boolean): number {
  return withTime && def.typeIdWithTime ? def.typeIdWithTime : def.typeId
}

/** 与后端 common/tool.CountSignificantDigits 保持一致 */
function countSignificantDigits(text: string): number {
  let s = text.trim().replace(/^[+-]/, '')
  const exp = s.search(/[eE]/)
  if (exp >= 0) s = s.slice(0, exp)
  s = s.replace(/^0+/, '')
  s = s.replace('.', '')
  s = s.replace(/^0+/, '')
  return s.length
}

function isPlainNumber(text: string): boolean {
  return /^[+-]?(\d+\.?\d*|\.\d+)([eE][+-]?\d+)?$/.test(text.trim())
}

/** 回执里的枚举可能被 protojson 编码为名称或数字，两种都兼容 */
function ackText(key: CommandKey, response?: Record<string, unknown>): string {
  const value = response?.value
  switch (key) {
    case 'single':
      if (value === true) return '合/ON（SCS=1）'
      if (value === false) return '分/OFF（SCS=0）'
      return '-'
    case 'double':
      if (value === 'DCO_ON' || value === 1) return '合/ON（DCS=1）'
      if (value === 'DCO_OFF' || value === 2) return '分/OFF（DCS=2）'
      return String(value ?? '-')
    case 'step':
      if (value === 'SCO_UP' || value === 2) return '升一步（RCS=2）'
      if (value === 'SCO_DOWN' || value === 1) return '降一步（RCS=1）'
      return String(value ?? '-')
    case 'setpointNormalized':
    case 'setpointScaled':
    case 'setpointFloat':
    case 'bitstring':
      return value === undefined || value === null ? '-' : String(value)
    default:
      return '无回执字段'
  }
}

function targetText(payload: Record<string, unknown>): string {
  const host = String(payload.host ?? '-')
  const port = String(payload.port ?? '-')
  const coa = payload.coa === undefined ? '-' : String(payload.coa)
  const ioa = payload.ioa === undefined ? '-' : String(payload.ioa)
  return `${host}:${port} · COA=${coa} · IOA=${ioa}`
}

function explainError(code: number | undefined, raw: string): { title: string; advice: string } {
  switch (code) {
    case 100141:
      return {
        title: '从站拒绝了该命令（否定确认 isNegative=true）',
        advice:
          '常见原因：IOA/COA 在从站侧不存在、从站未配置该 ASDU 类型、设备处于就地/闭锁状态。请核对点位地址与从站支持的控制类型后重试。',
      }
    case 100003:
      return {
        title: '等待从站 ACK 超时',
        advice: '从站未在链路超时时间内返回激活确认。请检查链路是否在线、从站是否繁忙或拒绝响应。',
      }
    case 100142:
      return {
        title: '同一点位已有未完成命令',
        advice: '同一 COA+TypeId+IOA 存在未结束的控制流程，等待上一条命令结束后再下发。',
      }
    case 100180:
      return {
        title: '找不到对应的 IEC 客户端',
        advice:
          'host:port 必须与平台已配置的从站链路完全一致（否则 ClientManager 匹配不到）。建议使用「从装置选择」按装置号带出链路地址。',
      }
    case 100183:
      return {
        title: 'IEC 协议层或第三方异常',
        advice: '请查看服务端日志确认协议栈错误；若为设备拒绝，错误码通常是 100141。',
      }
    case 100020:
      return {
        title: '请求参数不符合接口契约',
        advice: '请检查字段名、字段类型与取值范围，页面下方「请求报文预览」展示的就是实际发送的 protojson。',
      }
    default:
      return {
        title: '命令下发失败',
        advice: raw ? '请根据下方原始错误信息排查。' : '请稍后重试。',
      }
  }
}

// ========================================
// 页面
// ========================================

interface SendRecord {
  id: string
  at: string
  kind: CommandKey
  label: string
  asdu: string
  typeId: number
  target: string
  ok: boolean
  message: string
  payload: Record<string, unknown>
}

interface SendResult {
  ok: boolean
  kind: CommandKey
  label: string
  asdu: string
  typeId: number
  target: string
  payload: Record<string, unknown>
  response: Record<string, unknown>
  valueLabel: string
  errorCode?: number
  errorMessage?: string
  elapsedMs: number
}

export function CommandsPage(props: Props) {
  const [kind, setKind] = useState<CommandKey>('test')
  const [loading, setLoading] = useState(false)
  const [result, setResult] = useState<SendResult | null>(null)
  const [records, setRecords] = useState<SendRecord[]>([])

  // 连接参数
  const [host, setHost] = useState('')
  const [port, setPort] = useState<number | null>(2404)
  const [coa, setCoa] = useState<number | null>(1)
  const [ioa, setIoa] = useState<number | null>(null)
  const [withTime, setWithTime] = useState(false)

  // 目标链路：装置身份以 linkId/linkKey 为准，host/port 只用于展示和下发
  const [pickMode, setPickMode] = useState<'manual' | 'link'>('link')
  const [stationId, setStationId] = useState('')
  const [linkId, setLinkId] = useState('')
  const [selectedLink, setSelectedLink] = useState<LinkItem | null>(null)

  // 命令值
  const [singleValue, setSingleValue] = useState(false)
  const [doubleValue, setDoubleValue] = useState(2)
  const [stepValue, setStepValue] = useState(1)
  const [intValue, setIntValue] = useState<number | null>(0)
  const [floatText, setFloatText] = useState('0')
  const [bitValue, setBitValue] = useState<number | null>(0)

  const def = COMMAND_MAP.get(kind) ?? COMMAND_DEFS[0]
  const effectiveTypeId = typeIdOf(def, withTime)

  const bitPreview = useMemo(() => {
    const value = Math.trunc(bitValue ?? 0)
    if (value < 0) return ''
    const bin = (value >>> 0).toString(2).padStart(32, '0')
    return `0x${value.toString(16).toUpperCase().padStart(8, '0')} · ${bin.match(/.{8}/g)?.join(' ') ?? bin}`
  }, [bitValue])

  function commandValue(): unknown {
    switch (kind) {
      case 'single':
        return singleValue
      case 'double':
        return doubleValue
      case 'step':
        return stepValue
      case 'setpointNormalized':
      case 'setpointScaled':
        return Math.trunc(intValue ?? 0)
      case 'setpointFloat':
        return floatText.trim()
      case 'bitstring':
        return Math.trunc(bitValue ?? 0)
      default:
        return undefined
    }
  }

  function buildPayload(): Record<string, unknown> {
    const payload: Record<string, unknown> = {
      host: host.trim(),
      port: Number(port ?? 0),
      coa: Number(coa ?? 0),
    }
    if (def.needIoa) payload.ioa = Number(ioa ?? 0)
    if (def.needValue) payload.value = commandValue()
    if (def.supportsTime) payload.withTime = withTime
    return payload
  }

  const payload = buildPayload()
  const payloadText = JSON.stringify(payload, null, 2)

  function valueText(): string {
    switch (kind) {
      case 'single':
        return singleValue ? '合/ON（SCS=1）' : '分/OFF（SCS=0）'
      case 'double':
        return doubleValue === 1 ? '合/ON（DCO_ON=1）' : '分/OFF（DCO_OFF=2）'
      case 'step':
        return stepValue === 2 ? '升一步（SCO_UP=2）' : '降一步（SCO_DOWN=1）'
      case 'setpointNormalized':
        return `${Math.trunc(intValue ?? 0)}（NVA）`
      case 'setpointScaled':
        return `${Math.trunc(intValue ?? 0)}（标度化值）`
      case 'setpointFloat':
        return `${floatText.trim()}（短浮点）`
      case 'bitstring':
        return `${Math.trunc(bitValue ?? 0)}（0x${Math.trunc(bitValue ?? 0).toString(16).toUpperCase()}）`
      default:
        return '无'
    }
  }

  function handleKindChange(next: CommandKey) {
    setKind(next)
    setResult(null)
    // 切换命令时重置该命令的命令值，避免把上一条命令的值带过去
    setSingleValue(false)
    setDoubleValue(2)
    setStepValue(1)
    setIntValue(0)
    setFloatText('0')
    setBitValue(0)
  }

  function handleStationChange(next: string) {
    setStationId(next)
    setLinkId('')
    setSelectedLink(null)
  }

  // 选中装置后只回填该链路当前展示的 IP/端口；COA/IOA 属于控制点表，必须由业务侧手动填写。
  function handleLinkChange(next?: string, link?: LinkItem) {
    setLinkId(next || '')
    setSelectedLink(link ?? null)
    if (!link) {
      if (pickMode === 'link') {
        setHost('')
        setPort(2404)
      }
      return
    }
    if (link.host) {
      setHost(link.host)
      setPort(link.port || 2404)
    } else {
      message.warning('该装置暂无可用的从站地址，请切换到手动填写')
    }
  }

  function validate(): string | null {
    if (pickMode === 'link' && !linkId) return '请选择装置（链路）'
    if (!host.trim()) return '请输入从站地址（Host）'
    if (host.trim().includes(':')) return '从站地址只填 IP 或域名，端口请填在 Port 字段'
    if (!port || port < 1 || port > 65535) return '端口必须在 1～65535 之间'
    if (coa === null || coa < 1 || coa > 65535) return '公共地址 COA 必须在 1～65535 之间（0 为无效地址）'
    if (def.needIoa) {
      if (ioa === null || ioa < 0 || ioa > 16777215) return '信息对象地址 IOA 必须在 0～16777215 之间'
    }
    if (kind === 'setpointNormalized' || kind === 'setpointScaled') {
      if (intValue === null || intValue < -32768 || intValue > 32767) {
        return '设点值必须在 -32768～32767 之间'
      }
    }
    if (kind === 'setpointFloat') {
      const text = floatText.trim()
      if (!text) return '请输入浮点设点值'
      if (!isPlainNumber(text)) return '浮点设点值必须是合法数字，例如 220.5'
      const digits = countSignificantDigits(text)
      if (digits === 0) return '浮点设点值不能为 0 位有效数字'
      if (digits > 7) return `浮点设点值有 ${digits} 位有效数字，超出 IEEE 754 单精度 7 位上限`
      const numeric = Number(text)
      if (!Number.isFinite(numeric) || Math.abs(numeric) > 3.4028235e38) {
        return '浮点设点值超出单精度浮点表示范围'
      }
    }
    if (kind === 'bitstring') {
      if (bitValue === null || bitValue < 0 || bitValue > 4294967295) {
        return '位串值必须在 0～4294967295 之间'
      }
      if (!Number.isInteger(bitValue)) return '位串值必须是整数'
    }
    return null
  }

  function pushRecord(record: SendRecord) {
    setRecords((prev) => [record, ...prev].slice(0, 20))
  }

  async function doSend() {
    const started = performance.now()
    const target = targetText(payload)
    const valueLabel = valueText()
    setLoading(true)
    setResult(null)
    try {
      const response = await invoke<Record<string, unknown>>(props.settings, def.method, payload)
      const elapsedMs = Math.round(performance.now() - started)
      setResult({
        ok: true,
        kind,
        label: def.label,
        asdu: def.asdu,
        typeId: effectiveTypeId,
        target,
        payload,
        response: response ?? {},
        valueLabel,
        elapsedMs,
      })
      pushRecord({
        id: `${Date.now()}-${Math.random().toString(36).slice(2, 7)}`,
        at: new Date().toLocaleTimeString('zh-CN', { hour12: false }),
        kind,
        label: def.label,
        asdu: def.asdu,
        typeId: effectiveTypeId,
        target,
        ok: true,
        message: '下发成功',
        payload,
      })
      message.success(`${def.label}下发成功`)
    } catch (error) {
      const elapsedMs = Math.round(performance.now() - started)
      const code = error instanceof ApiError ? error.code : undefined
      const errorMessage = describeError(error)
      setResult({
        ok: false,
        kind,
        label: def.label,
        asdu: def.asdu,
        typeId: effectiveTypeId,
        target,
        payload,
        response: {},
        valueLabel,
        errorCode: code,
        errorMessage,
        elapsedMs,
      })
      pushRecord({
        id: `${Date.now()}-${Math.random().toString(36).slice(2, 7)}`,
        at: new Date().toLocaleTimeString('zh-CN', { hour12: false }),
        kind,
        label: def.label,
        asdu: def.asdu,
        typeId: effectiveTypeId,
        target,
        ok: false,
        message: errorMessage,
        payload,
      })
      message.error(`${def.label}下发失败`)
    } finally {
      setLoading(false)
    }
  }

  function requestSend() {
    const invalid = validate()
    if (invalid) {
      message.warning(invalid)
      return
    }
    const warning = def.danger
      ? '该命令会直接操作现场设备，请确认目标点位与命令值无误。'
      : '该命令只请求数据或测试链路，不改变设备状态。'
    Modal.confirm({
      title: `确认发送${def.label}`,
      width: 680,
      okText: '确认下发',
      okType: def.danger ? 'danger' : 'primary',
      cancelText: '取消',
      content: (
        <div>
          <Descriptions
            size="small"
            column={1}
            bordered
            style={{ marginBottom: 12 }}
            items={[
              { key: 'target', label: '目标', children: targetText(payload) },
              { key: 'asdu', label: '报文', children: `${def.asdu} · TypeId=${effectiveTypeId} · COT=${def.cot}` },
              { key: 'value', label: '命令值', children: valueText() },
              { key: 'time', label: '时标', children: def.supportsTime ? (withTime ? 'CP56Time2a' : '不带时标') : '不涉及' },
              { key: 'qualifier', label: '限定词', children: def.qualifier },
            ]}
          />
          <div style={{ marginBottom: 8, color: 'var(--text-2)' }}>实际发送的 protojson 请求报文：</div>
          <pre
            style={{
              margin: 0,
              padding: 12,
              background: 'rgba(127,127,127,0.08)',
              borderRadius: 6,
              maxHeight: 220,
              overflow: 'auto',
              fontSize: 12,
            }}
          >
            {payloadText}
          </pre>
          <Alert
            style={{ marginTop: 12 }}
            type={def.danger ? 'error' : 'warning'}
            showIcon
            message={warning}
            description={
              def.supportsTime
                ? '平台会等待从站返回同类型 C_* 回执；gRPC 成功表示收到肯定确认，设备最终状态仍需以新的 M_* 监视数据为准。'
                : '该接口不等待从站回执，gRPC 成功仅表示命令已写入 IEC 链路，结果需通过后续监视数据或查询确认。'
            }
          />
        </div>
      ),
      onOk: doSend,
    })
  }

  function fillFromRecord(record: SendRecord) {
    setKind(record.kind)
    setHost(String(record.payload.host ?? ''))
    setPort(Number(record.payload.port) || null)
    setCoa(Number(record.payload.coa) || 1)
    setIoa(record.payload.ioa === undefined ? null : Number(record.payload.ioa))
    setWithTime(Boolean(record.payload.withTime))
    setLinkId('')
    setSelectedLink(null)
    setPickMode('manual')
    const value = record.payload.value
    switch (record.kind) {
      case 'single':
        setSingleValue(value === true)
        break
      case 'double':
        setDoubleValue(Number(value) === 1 ? 1 : 2)
        break
      case 'step':
        setStepValue(Number(value) === 2 ? 2 : 1)
        break
      case 'setpointNormalized':
      case 'setpointScaled':
        setIntValue(Number(value) || 0)
        break
      case 'setpointFloat':
        setFloatText(String(value ?? '0'))
        break
      case 'bitstring':
        setBitValue(Number(value) || 0)
        break
      default:
        break
    }
    setResult(null)
    message.success('已填入历史请求参数')
  }

  const historyColumns: ColumnsType<SendRecord> = [
    { title: '时间', dataIndex: 'at', width: 100 },
    {
      title: '命令',
      key: 'command',
      width: 190,
      render: (_, row) => (
        <Space size={4}>
          <span>{row.label}</span>
          <Tag style={{ margin: 0 }}>{row.asdu}</Tag>
          <Tag color="blue" style={{ margin: 0 }}>
            {row.typeId}
          </Tag>
        </Space>
      ),
    },
    {
      title: '目标',
      dataIndex: 'target',
      render: (value?: string) => (value ? <EllipsisText text={value} label="目标" /> : '-'),
    },
    {
      title: '结果',
      key: 'result',
      width: 90,
      render: (_, row) => (
        <Tooltip title={row.message}>
          <Tag color={row.ok ? 'success' : 'error'} style={{ margin: 0 }}>
            {row.ok ? '成功' : '失败'}
          </Tag>
        </Tooltip>
      ),
    },
    {
      title: '操作',
      key: 'actions',
      width: 96,
      render: (_, row) => (
        <Space size={4}>
          <Tooltip title="填入表单">
            <Button
              type="text"
              aria-label="填入"
              size="small"
              icon={<ImportOutlined />}
              onClick={() => fillFromRecord(row)}
            />
          </Tooltip>
          <Tooltip title="复制请求 JSON">
            <Button
              type="text"
              aria-label="复制请求 JSON"
              size="small"
              icon={<CopyOutlined />}
              onClick={() => void copyText(JSON.stringify(row.payload, null, 2), '请求 JSON')}
            />
          </Tooltip>
        </Space>
      ),
    },
  ]

  const errorHint = result && !result.ok ? explainError(result.errorCode, result.errorMessage ?? '') : null

  const stepBadge: React.CSSProperties = {
    display: 'inline-flex',
    alignItems: 'center',
    justifyContent: 'center',
    width: 22,
    height: 22,
    borderRadius: 6,
    background: 'var(--accent-soft)',
    color: 'var(--accent-strong)',
    fontSize: 12,
    fontWeight: 700,
  }

  const preStyle: React.CSSProperties = {
    margin: 0,
    padding: 12,
    background: 'rgba(127,127,127,0.08)',
    borderRadius: 6,
    maxHeight: 320,
    overflow: 'auto',
    fontSize: 12,
    lineHeight: 1.6,
  }

  return (
    <div className="page" style={{ padding: 24 }}>
      <div className="page-head">
        <div>
          <div className="eyebrow">IEC 60870-5-104</div>
          <h1>控制指令</h1>
          <p>按 ieccaller.proto 下发链路命令与控制命令，发送前核对实际报文。</p>
        </div>
        <Space size={8} wrap>
          <Tag color="red" style={{ margin: 0 }}>高危操作</Tag>
          <Tag style={{ margin: 0 }}>11 类命令</Tag>
        </Space>
      </div>

      <Alert
        type="warning"
        showIcon
        closable
        message="控制命令会直接操作现场设备"
        description="装置号（linkKey）是链路身份，IP/端口取自装置表 iec_link（由 IecServerConfig 同步）。控制点 COA/IOA 与监视点地址不能复用，请按从站控制点表手动填写。"
        style={{ marginBottom: 16 }}
      />

      <Row gutter={[16, 16]}>
        <Col xs={24} xl={14}>
          <Card
            title={
              <Space size={8}>
                <span style={stepBadge}>1</span>
                <span>命令与目标</span>
              </Space>
            }
            extra={<Tag color="blue" style={{ margin: 0 }}>{def.asdu} · TypeId {effectiveTypeId}</Tag>}
          >
            <Form layout="vertical" requiredMark={false}>
              <Form.Item label="命令类型" required style={{ marginBottom: 8 }}>
                <Select<CommandKey>
                  value={kind}
                  onChange={handleKindChange}
                  options={COMMAND_OPTIONS}
                  style={{ width: '100%' }}
                />
              </Form.Item>
              <Typography.Paragraph type="secondary" style={{ marginBottom: 0, fontSize: 13 }}>
                {def.summary}
              </Typography.Paragraph>

              <Divider style={{ margin: '16px 0' }} />

              <Form.Item label="目标链路" style={{ marginBottom: 12 }}>
                <Segmented
                  block
                  value={pickMode}
                  onChange={(value) => setPickMode(value as 'manual' | 'link')}
                  options={[
                    { label: '从装置选择', value: 'link' },
                    { label: '手动填写', value: 'manual' },
                  ]}
                />
              </Form.Item>

              {pickMode === 'link' && (
                <Row gutter={12} style={{ marginBottom: 12 }}>
                  <Col xs={24} sm={10}>
                    <Form.Item label="场站" style={{ marginBottom: 0 }}>
                      <StationSelect
                        settings={props.settings}
                        value={stationId}
                        onChange={(value) => handleStationChange(value || '')}
                        style={{ width: '100%' }}
                      />
                    </Form.Item>
                  </Col>
                  <Col xs={24} sm={14}>
                    <Form.Item label="装置" style={{ marginBottom: 0 }}>
                      <LinkSelect
                        settings={props.settings}
                        stationId={stationId}
                        value={linkId}
                        onChange={(value) => handleLinkChange(typeof value === 'string' ? value : '')}
                        onChangeLink={(link) => handleLinkChange(link?.linkId ?? '', link)}
                        style={{ width: '100%' }}
                      />
                    </Form.Item>
                  </Col>
                </Row>
              )}

              {pickMode === 'link' && selectedLink && (
                <div
                  style={{
                    display: 'flex',
                    flexWrap: 'wrap',
                    alignItems: 'center',
                    gap: 8,
                    padding: '8px 10px',
                    marginBottom: 12,
                    borderRadius: 6,
                    border: '1px solid var(--border)',
                    background: 'var(--bg-hover)',
                    fontSize: 12,
                  }}
                >
                  <Tag color="blue" style={{ margin: 0 }}>{selectedLink.linkKey}</Tag>
                  <code style={{ fontSize: 11 }}>{selectedLink.linkId}</code>
                  <Typography.Text type="secondary" style={{ fontSize: 12 }}>
                    {selectedLink.pointCount} 个点位
                  </Typography.Text>
                  <span style={{ marginLeft: 'auto', fontFamily: 'monospace' }}>
                    {selectedLink.host ? `${selectedLink.host}:${selectedLink.port}` : '暂无从站地址'}
                  </span>
                </div>
              )}

              <Row gutter={12}>
                <Col xs={24} sm={10}>
                  <Form.Item
                    label="从站地址"
                    required
                    style={{ marginBottom: 12 }}
                    extra={pickMode === 'link' ? '取自装置表 iec_link' : '已配置链路的从站地址'}
                  >
                    <Input
                      value={host}
                      onChange={(event) => setHost(event.target.value)}
                      placeholder="例如 10.10.11.25"
                      allowClear
                      disabled={pickMode === 'link' && !!selectedLink?.host}
                    />
                  </Form.Item>
                </Col>
                <Col xs={8} sm={5}>
                  <Form.Item label="端口" required style={{ marginBottom: 12 }}>
                    <InputNumber
                      value={port}
                      onChange={(value) => setPort(value)}
                      min={1}
                      max={65535}
                      disabled={pickMode === 'link' && !!selectedLink?.host}
                      style={{ width: '100%' }}
                    />
                  </Form.Item>
                </Col>
                <Col xs={8} sm={4}>
                  <Form.Item label="COA" required style={{ marginBottom: 12 }}>
                    <InputNumber
                      value={coa}
                      onChange={(value) => setCoa(value)}
                      min={1}
                      max={65535}
                      style={{ width: '100%' }}
                    />
                  </Form.Item>
                </Col>
                <Col xs={8} sm={5}>
                  <Form.Item
                    label="IOA"
                    required={def.needIoa}
                    style={{ marginBottom: 12 }}
                  >
                    <InputNumber
                      value={ioa}
                      onChange={(value) => setIoa(value)}
                      min={0}
                      max={16777215}
                      disabled={!def.needIoa}
                      placeholder={def.needIoa ? '控制点' : '不需要'}
                      style={{ width: '100%' }}
                    />
                  </Form.Item>
                </Col>
              </Row>
              <Typography.Text type="warning" style={{ display: 'block', fontSize: 12 }}>
                控制点 COA 从 1 开始，且与监视点地址不能复用，请按从站控制点表填写。
              </Typography.Text>

              <Divider style={{ margin: '16px 0' }} />

              <Row gutter={16}>
                <Col xs={24} md={def.supportsTime ? 14 : 24}>
                  <Form.Item
                    label={def.needValue ? '命令值' : '命令值（本命令不需要）'}
                    required={def.needValue}
                    style={{ marginBottom: 12 }}
                  >
                    {kind === 'single' && (
                      <Radio.Group
                        optionType="button"
                        buttonStyle="solid"
                        value={singleValue}
                        onChange={(event) => setSingleValue(event.target.value as boolean)}
                        options={[
                          { label: '分 / OFF', value: false },
                          { label: '合 / ON', value: true },
                        ]}
                      />
                    )}
                    {kind === 'double' && (
                      <Radio.Group
                        optionType="button"
                        buttonStyle="solid"
                        value={doubleValue}
                        onChange={(event) => setDoubleValue(event.target.value as number)}
                        options={[
                          { label: '分 / OFF', value: 2 },
                          { label: '合 / ON', value: 1 },
                        ]}
                      />
                    )}
                    {kind === 'step' && (
                      <Radio.Group
                        optionType="button"
                        buttonStyle="solid"
                        value={stepValue}
                        onChange={(event) => setStepValue(event.target.value as number)}
                        options={[
                          { label: '降一步', value: 1 },
                          { label: '升一步', value: 2 },
                        ]}
                      />
                    )}
                    {(kind === 'setpointNormalized' || kind === 'setpointScaled') && (
                      <InputNumber
                        value={intValue}
                        onChange={(value) => setIntValue(value)}
                        min={-32768}
                        max={32767}
                        precision={0}
                        style={{ width: '100%' }}
                      />
                    )}
                    {kind === 'setpointFloat' && (
                      <Input
                        value={floatText}
                        onChange={(event) => setFloatText(event.target.value)}
                        placeholder="例如 220.5"
                        inputMode="decimal"
                      />
                    )}
                    {kind === 'bitstring' && (
                      <InputNumber
                        value={bitValue}
                        onChange={(value) => setBitValue(value)}
                        min={0}
                        max={4294967295}
                        precision={0}
                        style={{ width: '100%' }}
                      />
                    )}
                    {!def.needValue && (
                      <Typography.Text type="secondary">该命令只做链路交互，不携带命令值</Typography.Text>
                    )}
                  </Form.Item>
                </Col>
                {def.supportsTime && (
                  <Col xs={24} md={10}>
                    <Form.Item label="CP56Time2a 时标" style={{ marginBottom: 12 }}>
                      <Segmented
                        block
                        value={withTime ? 'with' : 'without'}
                        onChange={(value) => setWithTime(value === 'with')}
                        options={[
                          { label: '不带时标', value: 'without' },
                          { label: '带时标', value: 'with' },
                        ]}
                      />
                    </Form.Item>
                  </Col>
                )}
              </Row>

              {kind === 'setpointNormalized' && (
                <Typography.Text type="secondary" style={{ display: 'block', fontSize: 12 }}>
                  NVA：-32768～32767 对应 -1.0～1.0
                </Typography.Text>
              )}
              {kind === 'setpointScaled' && (
                <Typography.Text type="secondary" style={{ display: 'block', fontSize: 12 }}>
                  标度化值：int16 原始值，范围 -32768～32767
                </Typography.Text>
              )}
              {kind === 'setpointFloat' && (
                <Typography.Text type="secondary" style={{ display: 'block', fontSize: 12 }}>
                  接口字段为 string，服务端转 IEEE 754 单精度，有效数字不超过 7 位
                  {floatText.trim() && isPlainNumber(floatText) ? `（当前 ${countSignificantDigits(floatText)} 位）` : ''}
                </Typography.Text>
              )}
              {kind === 'bitstring' && (
                <Typography.Text type="secondary" style={{ display: 'block', fontSize: 12, fontFamily: 'monospace' }}>
                  {bitPreview || '请输入 0～4294967295 的整数'}
                </Typography.Text>
              )}

              <div
                style={{
                  display: 'flex',
                  alignItems: 'center',
                  gap: 12,
                  marginTop: 20,
                  paddingTop: 16,
                  borderTop: '1px solid var(--border)',
                }}
              >
                <Button
                  type="primary"
                  danger={def.danger}
                  size="large"
                  icon={<SendOutlined />}
                  loading={loading}
                  onClick={requestSend}
                >
                  发送{def.label}
                </Button>
                <Button size="large" icon={<ReloadOutlined />} onClick={() => handleKindChange(kind)}>
                  重置
                </Button>
                <Typography.Text type="secondary" style={{ marginLeft: 'auto', fontSize: 12 }}>
                  {def.method}
                </Typography.Text>
              </div>
            </Form>
          </Card>
        </Col>

        <Col xs={24} xl={10}>
          <Card title={<Space size={8}><span style={stepBadge}>2</span><span>协议字段</span></Space>} style={{ marginBottom: 16 }}>
            <Descriptions
              size="small"
              column={2}
              colon={false}
              items={[
                { key: 'asdu', label: 'ASDU', children: <code>{def.asdu}</code> },
                {
                  key: 'typeId',
                  label: 'TypeId',
                  children: (
                    <Space size={6}>
                      <span>{effectiveTypeId}</span>
                      {def.supportsTime && withTime && <Tag color="gold" style={{ margin: 0 }}>带时标</Tag>}
                    </Space>
                  ),
                },
                { key: 'cot', label: 'COT', children: def.cot },
                {
                  key: 'time',
                  label: '时标',
                  children: def.supportsTime ? (withTime ? 'CP56Time2a' : '不带') : '不涉及',
                },
                { key: 'qualifier', label: '限定词', span: 2, children: def.qualifier },
                {
                  key: 'ioa',
                  label: 'IOA',
                  span: 2,
                  children: def.needIoa ? String(ioa ?? '-') : '不涉及',
                },
              ]}
            />
          </Card>

          <Card
            title={<Space size={8}><span style={stepBadge}>3</span><span>请求报文</span></Space>}
            extra={
              <Button
                type="text"
                size="small"
                icon={<CopyOutlined />}
                onClick={() => void copyText(payloadText, '请求 JSON')}
              >
                复制
              </Button>
            }
          >
            <pre style={preStyle}>{payloadText}</pre>
            <Typography.Text type="secondary" style={{ display: 'block', marginTop: 8, fontSize: 12 }}>
              实际发送的 protojson 请求体，字段名与 ieccaller.proto 一致。
            </Typography.Text>
          </Card>
        </Col>
      </Row>

      {result && (
        <Card
          style={{ marginTop: 16 }}
          title={
            <Space>
              <span style={stepBadge}>4</span>
              <span>执行结果</span>
              <Tag color={result.ok ? 'success' : 'error'} style={{ margin: 0 }}>
                {result.ok ? '成功' : '失败'}
              </Tag>
              {result.errorCode !== undefined && <Tag style={{ margin: 0 }}>错误码 {result.errorCode}</Tag>}
            </Space>
          }
          extra={
            <Space>
              <Button
                size="small"
                icon={<CopyOutlined />}
                onClick={() => void copyText(JSON.stringify(result.payload, null, 2), '请求 JSON')}
              >
                复制请求
              </Button>
              <Button
                size="small"
                icon={<CopyOutlined />}
                onClick={() =>
                  void copyText(
                    JSON.stringify(result.ok ? result.response : { error: result.errorMessage }, null, 2),
                    result.ok ? '响应 JSON' : '错误信息'
                  )
                }
              >
                复制{result.ok ? '响应' : '错误'}
              </Button>
            </Space>
          }
        >
          <Alert
            type={result.ok ? 'success' : 'error'}
            showIcon
            message={result.ok ? `${result.label}已下发` : (errorHint?.title ?? '命令下发失败')}
            description={
              result.ok
                ? (defOf(result.kind).supportsTime
                  ? '已收到从站同类型 C_* 肯定确认（ACK）。设备最终状态请以随后上送的 M_* 监视数据为准；若长时间没有状态更新，应按业务超时处理。'
                  : '接口不等待从站回执，成功仅表示命令已写入 IEC 链路。结果请通过监视数据或后续查询确认。')
                : (
                  <div>
                    <div>{errorHint?.advice}</div>
                    <div style={{ marginTop: 8, fontFamily: 'monospace', fontSize: 12, wordBreak: 'break-all' }}>
                      {result.errorMessage}
                    </div>
                  </div>
                )
            }
          />

          <Descriptions
            style={{ marginTop: 16 }}
            size="small"
            column={2}
            items={[
              { key: 'command', label: '命令', children: `${result.label} · ${result.asdu} (${result.typeId})` },
              { key: 'target', label: '目标', children: result.target },
              { key: 'value', label: '命令值', children: result.valueLabel },
              { key: 'elapsed', label: '耗时', children: `${result.elapsedMs} ms` },
              { key: 'ack', label: '回执值', children: result.ok ? ackText(result.kind, result.response) : '-' },
              { key: 'type', label: '类型', children: defOf(result.kind).danger ? '控制命令' : '链路命令' },
            ]}
          />

          <Divider style={{ margin: '12px 0' }} />
          <pre style={preStyle}>
            {JSON.stringify(result.ok ? result.response : { code: result.errorCode, message: result.errorMessage }, null, 2)}
          </pre>
        </Card>
      )}

      <Card title="本次会话下发记录" style={{ marginTop: 16 }}>
        <ResizableTable<SendRecord>
          size="small"
          rowKey="id"
          columns={historyColumns}
          dataSource={records}
          pagination={false}
          locale={{ emptyText: '本次会话尚未下发命令' }}
          scroll={{ x: 900 }}
        />
      </Card>

      <Collapse
        style={{ marginTop: 16 }}
        items={[
          {
            key: 'contract',
            label: '接口契约与协议说明',
            children: (
              <div style={{ lineHeight: 1.8 }}>
                <p style={{ marginTop: 0 }}>
                  <strong>请求字段：</strong>与 <code>app/ieccaller/ieccaller.proto</code> 对齐，
                  仅发送 <code>host</code>、<code>port</code>、<code>coa</code>、
                  <code>ioa</code>（按需）、<code>value</code>（按需）、
                  <code>withTime</code>（仅 7 个带类型命令）。
                </p>
                <p>
                  <strong>字段类型：</strong>单点 <code>value</code> 为 bool；双点/档位为枚举
                  （1/2）；归一化/标度化为 int32；浮点设点为 string；位串为 uint64。
                  TypeId 由 <code>withTime</code> 决定：45/58、46/59、47/60、48/61、49/62、50/63、51/64。
                </p>
                <p>
                  <strong>限定词 QU / QOS：</strong>当前 proto 未开放限定词字段，服务端固定
                  QOC <code>QU=0</code>（无附加定义）、QOS <code>QL=0</code>（默认）、
                  <code>S/E=执行</code>。QU 在 IEC 104 中的标准取值为：0 无附加定义、
                  1 短脉冲、2 长脉冲、3 持续输出、4～8 标准保留、9～15 预定义功能、16～31 专用；
                  QOS 的 QL 只有 0 有标准定义。若需要页面可选，必须先扩展 proto 与客户端实现。
                </p>
                <p>
                  <strong>回执语义：</strong>7 个带类型命令会等待从站同类型 <code>C_*</code> 回执；
                  测试/总召唤/累计量召唤/读命令不等待回执，调用成功仅代表已写入链路。
                </p>
                <p style={{ marginBottom: 0 }}>
                  <strong>常见错误码：</strong>100141 设备拒绝、100003 ACK 超时、100142 重复下发、
                  100180 找不到 IEC 客户端、100183 协议层异常、100020 参数不符合契约。
                </p>
              </div>
            ),
          },
        ]}
      />
    </div>
  )
}

function defOf(key: CommandKey): CommandDef {
  return COMMAND_MAP.get(key) ?? COMMAND_DEFS[0]
}
