import { useEffect, useState } from 'react'
import type { ReactNode } from 'react'
import { Alert, Input, Modal, Typography } from 'antd'

interface Props {
  // 是否展示弹窗。
  open: boolean
  // 弹窗标题。
  title: ReactNode
  // 风险说明，展示在顶部告警框内。
  warning: ReactNode
  // 告警框类型，默认 error。
  alertType?: 'error' | 'warning'
  // 告警框标题，默认「不可恢复的高危操作」。
  alertMessage?: ReactNode
  // 确认按钮类型，默认 danger。
  okType?: 'primary' | 'danger'
  // 补充信息或操作项（例如目标超表选择器），展示在告警框下方。
  children?: ReactNode
  // 需要用户原样输入的确认文本。
  target: string
  // 确认文本的业务名称，例如「点位 ID」「超表名」。
  targetLabel: string
  // 确认按钮文案。
  okText: string
  // 除文本校验外的额外禁用条件（例如必填项未选择）。
  okDisabled?: boolean
  // 确认按钮 loading。
  loading?: boolean
  // 确认回调；仅在输入完全一致时可触发。
  onOk: () => void | Promise<void>
  // 取消/关闭回调。
  onCancel: () => void
}

/**
 * 敏感操作二次确认弹窗。
 *
 * 用户必须逐字输入 target 才能启用确认按钮，避免误点直接触发状态变更。
 */
export function DangerConfirmModal(props: Props) {
  const [text, setText] = useState('')

  useEffect(() => {
    if (props.open) setText('')
  }, [props.open, props.target])

  const matched = text === props.target

  return (
    <Modal
      open={props.open}
      title={props.title}
      okText={props.okText}
      okType={props.okType ?? 'danger'}
      cancelText="取消"
      width={560}
      maskClosable={false}
      destroyOnHidden
      confirmLoading={props.loading}
      okButtonProps={{ disabled: !matched || props.okDisabled }}
      onOk={props.onOk}
      onCancel={props.onCancel}
    >
      <Alert
        type={props.alertType ?? 'error'}
        showIcon
        message={props.alertMessage ?? '不可恢复的高危操作'}
        description={props.warning}
        style={{ marginBottom: 16 }}
      />
      {props.children}
      <div style={{ marginTop: 16 }}>
        <Typography.Text>
          请输入{props.targetLabel} <Typography.Text code>{props.target}</Typography.Text> 确认：
        </Typography.Text>
        <Input
          value={text}
          onChange={(event) => setText(event.target.value)}
          placeholder={`请输入 ${props.target}`}
          status={text && !matched ? 'error' : undefined}
          autoComplete="off"
          style={{ marginTop: 8 }}
        />
        {text && !matched && (
          <Typography.Text type="danger" style={{ fontSize: 12 }}>
            输入不一致，请完整输入 {props.target}
          </Typography.Text>
        )}
      </div>
    </Modal>
  )
}
