import { useEffect, useState } from 'react'
import { Button, Card, Col, Descriptions, Modal, Row, Space, Statistic, message } from 'antd'
import { invoke } from '../lib/api'
import type { Settings } from '../lib/api'
import type { StationDetail } from '../types'

interface Props {
  open: boolean
  settings: Settings
  stationId: string
  onClose: () => void
  onError: (message: string) => void
  onOpenPoints?: (stationId: string) => void
  onOpenLinks?: (stationId: string) => void
  onOpenDevices?: (stationId: string) => void
}

export function StationDetailModal(props: Props) {
  const [loading, setLoading] = useState(false)
  const [detail, setDetail] = useState<StationDetail | null>(null)

  useEffect(() => {
    if (!props.open || !props.stationId) return
    let cancelled = false
    setLoading(true)
    setDetail(null)
    invoke<StationDetail>(props.settings, 'iecscope.getStationDetail', {
      stationId: props.stationId,
    })
      .then((res) => {
        if (!cancelled) setDetail(res)
      })
      .catch((error) => {
        if (cancelled) return
        const msg = error instanceof Error ? error.message : String(error)
        props.onError(msg)
        message.error(`加载站点详情失败：${msg}`)
      })
      .finally(() => {
        if (!cancelled) setLoading(false)
      })
    return () => {
      cancelled = true
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [props.open, props.stationId, props.settings])

  return (
    <Modal
      title={`站点详情 - ${props.stationId}`}
      open={props.open}
      onCancel={props.onClose}
      footer={
        <Space>
          {props.onOpenLinks && (
            <Button onClick={() => props.onOpenLinks?.(props.stationId)}>查看链路目录</Button>
          )}
          {props.onOpenPoints && (
            <Button type="primary" onClick={() => props.onOpenPoints?.(props.stationId)}>
              查看点位配置
            </Button>
          )}
          {props.onOpenDevices && (
            <Button onClick={() => props.onOpenDevices?.(props.stationId)}>查看设备配置</Button>
          )}
        </Space>
      }
      width={860}
    >
      {loading || !detail ? (
        <div style={{ padding: 40, textAlign: 'center' }}>加载中...</div>
      ) : (
        <>
          <Row gutter={[12, 12]} style={{ marginBottom: 16 }}>
            <Col xs={12} md={8}>
              <Card size="small">
                <Statistic title="链路数" value={detail.linkCount} suffix="个" />
              </Card>
            </Col>
            <Col xs={12} md={8}>
              <Card size="small">
                <Statistic title="点位总数" value={detail.pointCount} valueStyle={{ color: 'var(--warn)' }} />
              </Card>
            </Col>
            <Col xs={12} md={8}>
              <Card size="small">
                <Statistic title="设备总数" value={detail.deviceCount} valueStyle={{ color: 'var(--chart-4)' }} />
              </Card>
            </Col>
            <Col xs={12} md={8}>
              <Card size="small">
                <Statistic title="已绑定点位" value={detail.boundPointCount} valueStyle={{ color: 'var(--ok)' }} />
              </Card>
            </Col>
            <Col xs={12} md={8}>
              <Card size="small">
                <Statistic title="已绑定设备" value={detail.boundDeviceCount} valueStyle={{ color: 'var(--ok)' }} />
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
                  title={<span style={{ color: 'var(--danger)' }}>未绑定设备数</span>}
                  value={detail.unboundDeviceCount}
                  valueStyle={{ color: 'var(--danger)' }}
                />
              </Card>
            </Col>
            <Col xs={12} md={8}>
              <Card size="small">
                <Statistic
                  title={<span style={{ color: 'var(--danger)' }}>未绑定点位数</span>}
                  value={detail.unboundPointCount}
                  valueStyle={{ color: 'var(--danger)' }}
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
            <Descriptions.Item label="统计口径">关系库元数据（点位表 / 设备表）</Descriptions.Item>
          </Descriptions>
        </>
      )}
    </Modal>
  )
}
