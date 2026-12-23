import type { CSSProperties } from 'react'
import { formatPortText, formatResourceValue, RESOURCE_LABELS } from '../lib/pod'
import type { MountItem, PortBinding } from '../lib/pod'

// 容器/镜像详情里的信息块：统一处理空值与等宽字体展示，避免各页面重复实现。

const blockStyle: CSSProperties = {
  fontFamily: 'var(--mono)',
  fontSize: 12,
  lineHeight: 1.7,
}

export function PodKeyValues({ values }: { values?: Record<string, string> }) {
  const entries = Object.entries(values ?? {})
  if (entries.length === 0) return <>-</>
  return (
    <div style={{ ...blockStyle, maxHeight: 160, overflow: 'auto' }}>
      {entries.map(([key, value]) => (
        <div key={key}>
          <span style={{ color: 'var(--text-3)' }}>{key}=</span>
          <span>{value}</span>
        </div>
      ))}
    </div>
  )
}

export function PodStringList({ values }: { values?: string[] }) {
  if (!values || values.length === 0) return <>-</>
  return (
    <div style={{ ...blockStyle, wordBreak: 'break-all' }}>
      {values.map((value) => (
        <div key={value}>{value}</div>
      ))}
    </div>
  )
}

export function PodPortList({ ports }: { ports?: PortBinding[] }) {
  if (!ports || ports.length === 0) return <>-</>
  return (
    <div style={{ ...blockStyle, wordBreak: 'break-all' }}>
      {ports.map((port) => (
        <div key={`${port.hostIp}-${port.hostPort}-${port.containerPort}-${port.protocol}`}>{formatPortText(port)}</div>
      ))}
    </div>
  )
}

export function PodMountList({ mounts }: { mounts?: MountItem[] }) {
  if (!mounts || mounts.length === 0) return <>-</>
  return (
    <div style={{ ...blockStyle, wordBreak: 'break-all' }}>
      {mounts.map((mount) => (
        <div key={`${mount.source}-${mount.target}`}>
          {mount.type || 'bind'} {mount.source}:{mount.target}
          {mount.readOnly ? ':ro' : ':rw'}
        </div>
      ))}
    </div>
  )
}

export function PodResources({ values }: { values?: Record<string, string> }) {
  const entries = Object.entries(values ?? {})
  if (entries.length === 0) return <>-</>
  return (
    <div style={blockStyle}>
      {entries.map(([key, value]) => (
        <div key={key}>
          <span style={{ color: 'var(--text-3)' }}>{RESOURCE_LABELS[key] ?? key}：</span>
          <span>{formatResourceValue(key, value)}</span>
        </div>
      ))}
    </div>
  )
}
