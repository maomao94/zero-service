import type { KeyboardEvent as ReactKeyboardEvent, MouseEvent as ReactMouseEvent, ReactNode } from 'react'
import { CopyOutlined } from '@ant-design/icons'
import { Tooltip, Typography } from 'antd'
import { copyText } from '../lib/clipboard'
import { CopyableText } from './CopyableText'

type BindingHashTone = 'default' | 'current' | 'history'

// 指纹固定 51 位，表格内只展示可辨识的前缀，完整值悬浮查看、点击复制。
const HASH_PREVIEW_LENGTH = 10

function shortHash(hash: string) {
  return hash.length > HASH_PREVIEW_LENGTH ? `${hash.slice(0, HASH_PREVIEW_LENGTH)}…` : hash
}

interface BindingHashChipProps {
  value?: string
  className?: string
  tone?: BindingHashTone
}

// BindingHashChip 以紧凑等宽标签展示绑定指纹；表格只显示短前缀，悬浮看全文，点击复制完整指纹。
export function BindingHashChip({ value, className, tone = 'default' }: BindingHashChipProps) {
  const hash = value?.trim()
  if (!hash) return null
  const toneLabel = tone === 'current' ? '当前指纹' : tone === 'history' ? '旧指纹（当前指纹已变更）' : '绑定指纹'
  const classNames = [
    'binding-hash-chip',
    tone === 'current' ? 'binding-hash-chip--current' : '',
    tone === 'history' ? 'binding-hash-chip--history' : '',
    className || '',
  ].filter(Boolean).join(' ')
  const copy = (event: ReactMouseEvent | ReactKeyboardEvent) => {
    event.stopPropagation()
    void copyText(hash, tone === 'history' ? '旧指纹' : tone === 'current' ? '当前指纹' : '绑定指纹')
  }
  return (
    <Tooltip
      title={
        <span style={{ wordBreak: 'break-all' }}>
          {toneLabel}：{hash}
          <br />
          点击复制
        </span>
      }
      mouseEnterDelay={0.3}
    >
      <code
        className={classNames}
        role="button"
        tabIndex={0}
        aria-label={`${toneLabel} ${hash}`}
        onClick={copy}
        onKeyDown={(event) => {
          if (event.key === 'Enter' || event.key === ' ') {
            event.preventDefault()
            copy(event)
          }
        }}
      >
        <span className="binding-hash-chip-text">{shortHash(hash)}</span>
        <CopyOutlined className="binding-hash-chip-icon" />
      </code>
    </Tooltip>
  )
}

interface BindingHashValueProps {
  value?: string
  label?: string
}

// BindingHashValue 详情字段统一展示完整绑定指纹（与其它字段同样采用「字段名：完整值」规则），支持点击复制。
export function BindingHashValue({ value, label = '绑定指纹' }: BindingHashValueProps) {
  const hash = value?.trim()
  if (!hash) return <>-</>
  return (
    <Typography.Text
      copyable={{ text: hash, tooltips: [`复制${label}`, '已复制'] }}
      style={{ fontFamily: 'var(--mono)', wordBreak: 'break-all' }}
    >
      {hash}
    </Typography.Text>
  )
}

interface PointIdentityProps {
  pointId?: string
  /** 单个绑定指纹（关系库列表、详情等场景）。 */
  bindingHash?: string
  /** 关系库当前映射指纹；与 tsdbBindingHash 不同时界面会标记历史版本。 */
  relationBindingHash?: string
  /** 时序库数据归属指纹；与 relationBindingHash 不同时按历史指纹展示。 */
  tsdbBindingHash?: string
  /** 点位 ID 前的附加标记（如地址校验标签）。 */
  leading?: ReactNode
  /** 自定义点位 ID 展示内容；不传时默认使用可复制文本。 */
  pointIdContent?: ReactNode
  pointIdLabel?: string
}

// PointIdentity 统一展示点位 ID 与紧邻的绑定指纹；
// 明确区分关系库当前指纹与时序库历史指纹，两者不同时分开展示并标记「当前 / 历史」。
export function PointIdentity({
  pointId,
  bindingHash,
  relationBindingHash,
  tsdbBindingHash,
  leading,
  pointIdContent,
  pointIdLabel = '点位ID',
}: PointIdentityProps) {
  const id = pointId?.trim()
  const single = bindingHash?.trim()
  const relation = relationBindingHash?.trim() || ''
  const tsdb = tsdbBindingHash?.trim() || ''
  const hasExplicitPair = relationBindingHash !== undefined || tsdbBindingHash !== undefined
  const differs = hasExplicitPair && relation !== '' && tsdb !== '' && relation !== tsdb
  if (!id && !pointIdContent && !single && !relation && !tsdb) return <>-</>
  return (
    <span className="point-identity">
      {leading || pointIdContent || id ? (
        <span className="point-identity-id">
          {leading}
          {pointIdContent ?? (id ? <CopyableText text={id} label={pointIdLabel} /> : null)}
        </span>
      ) : null}
      {differs ? (
        <span className="binding-hash-pair">
          <span className="binding-hash-pair-item">
            <span className="binding-hash-pair-label binding-hash-pair-label--current">当前</span>
            <BindingHashChip value={relation} tone="current" />
          </span>
          <span className="binding-hash-pair-item">
            <span className="binding-hash-pair-label binding-hash-pair-label--history">旧指纹</span>
            <BindingHashChip value={tsdb} tone="history" />
          </span>
        </span>
      ) : (
        (() => {
          const hash = relation || tsdb || single
          if (!hash) return null
          return <BindingHashChip value={hash} tone={relation && tsdb ? 'current' : tsdb && !relation ? 'history' : 'default'} />
        })()
      )}
    </span>
  )
}
