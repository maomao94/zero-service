import { useEffect, useState } from 'react'
import { Button, Card, Col, Descriptions, Modal, Row, Space, Statistic, message } from 'antd'
import { invoke } from '../lib/api'
import type { Settings } from '../lib/api'
import type { LinkDetail } from '../types'

interface Props {
  open: boolean
  settings: Settings
  stationId: string
  linkKey: string
  linkId: string
  onClose: () => void
  onError: (message: string) => void
  onOpenPoints?: (stationId: string, linkId: string) => void
  onOpenDevices?: (stationId: string, linkId: string) => void
}

export function LinkDetailModal(props: Props) {
  const [loading, setLoading] = useState(false)
  const [detail, setDetail] = useState<LinkDetail | null>(null)

  useEffect(() => {
    if (!props.open || !props.stationId || (!props.linkKey && !props.linkId)) return
    let cancelled = false
    setLoading(true)
    setDetail(null)
    invoke<LinkDetail>(props.settings, 'iecscope.getLinkDetail', {
      stationId: props.stationId,
      linkKey: props.linkKey || undefined,
      linkId: props.linkId || undefined,
    })
      .then((res) => {
        if (!cancelled) setDetail(res)
      })
      .catch((error) => {
        if (cancelled) return
        const msg = error instanceof Error ? error.message : String(error)
        props.onError(msg)
        message.error(`加载链路详情失败：${msg}`)
      })
      .finally(() => {
        if (!cancelled) setLoading(false)
      })
    return () => {
      cancelled = true
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [props.open, props.stationId, props.linkKey, props.linkId, props.settings])

  const resolvedLinkId = detail?.linkId || props.linkId

  return (
    <Modal
      title={`链路详情 - ${detail?.linkKey || props.linkKey || props.linkId}`}
      open={props.open}
      onCancel={props.onClose}
      footer={
        <Space>
          {props.onOpenPoints && (
            <Button
              type="primary"
              disabled={!resolvedLinkId}
              onClick={() => props.onOpenPoints?.(props.stationId, resolvedLinkId)}
            >
              查看点位配置
            </Button>
          )}
          {props.onOpenDevices && (
            <Button
              disabled={!resolvedLinkId}
              onClick={() => props.onOpenDevices?.(props.stationId, resolvedLinkId)}
            >
              查看设备配置
            </Button>
          )}
        </Space>
      }
      width={820}
    >
      {loading || !detail ? (
        <div style={{ padding: 40, textAlign: 'center' }}>加载中...</div>
      ) : (
        <>
          <Row gutter={[12, 12]} style={{ marginBottom: 16 }}>
            <Col xs={12} md={8}>
              <Card size="small">
                <Statistic title="点位总数" value={detail.pointCount} valueStyle={{ color: 'var(--warn)' }} />
              </Card>
            </Col>
            <Col xs={12} md={8}>
              <Card size="small">
                <Statistic title="已绑定点位" value={detail.boundPointCount} valueStyle={{ color: 'var(--ok)' }} />
              </Card>
            </Col>
            <Col xs={12} md={8}>
              <Card size="small">
                <Statistic
                  title={<span style={{ color: 'var(--danger)' }}>未绑定点位</span>}
                  value={detail.unboundPointCount}
                  valueStyle={{ color: 'var(--danger)' }}
                />
              </Card>
            </Col>
            <Col xs={12} md={8}>
              <Card size="small">
                <Statistic title="已绑定设备" value={detail.deviceCount} valueStyle={{ color: 'var(--chart-4)' }} />
              </Card>
            </Col>
            <Col xs={12} md={8}>
              <Card size="small">
                <Statistic
                  title="已绑定业务类型点位"
                  value={detail.businessTypeBoundPointCount}
                  valueStyle={{ color: 'var(--accent)' }}
                />
              </Card>
            </Col>
            <Col xs={12} md={8}>
              <Card size="small">
                <Statistic
                  title={<span style={{ color: 'var(--danger)' }}>未绑定业务类型点位</span>}
                  value={detail.businessTypeUnboundPointCount}
                  valueStyle={{ color: 'var(--danger)' }}
                />
              </Card>
            </Col>
          </Row>
          <Descriptions bordered size="small" column={2}>
            <Descriptions.Item label="站点标识">{detail.stationId}</Descriptions.Item>
            <Descriptions.Item label="链路业务键">{detail.linkKey || '-'}</Descriptions.Item>
            <Descriptions.Item label="技术标识">{detail.linkId || '-'}</Descriptions.Item>
            <Descriptions.Item label="从站地址">
              {detail.host ? `${detail.host}:${detail.port}` : '-'}
            </Descriptions.Item>
          </Descriptions>
        </>
      )}
    </Modal>
  )
}
