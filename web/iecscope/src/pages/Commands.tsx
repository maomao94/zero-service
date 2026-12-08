import { useState } from 'react'
import { Card, Form, Button, Space, Radio, InputNumber, message, Tabs, Alert, Input, Modal } from 'antd'
import { ThunderboltOutlined, SendOutlined } from '@ant-design/icons'
import { invoke } from '../lib/api'
import type { Settings } from '../lib/api'

interface Props {
  settings: Settings
  onError: (message: string) => void
}

export function CommandsPage(props: Props) {
  const [loading, setLoading] = useState(false)
  const [result, setResult] = useState('')

  // 发送测试命令
  async function sendTestCmd(values: any) {
    Modal.confirm({
      title: '⚠️ 确认发送测试命令',
      content: (
        <div>
          <p>即将向以下装置发送测试命令：</p>
          <p><strong>从站地址：</strong>{values.host}:{values.port}</p>
          <p><strong>公共地址：</strong>{values.coa}</p>
          <p style={{ marginTop: 16, color: '#faad14' }}>
            该操作将测试链路连接状态，是否继续？
          </p>
        </div>
      ),
      okText: '确认发送',
      cancelText: '取消',
      onOk: async () => {
        setLoading(true)
        setResult('')
        try {
          const res = await invoke<any>(props.settings, 'ieccaller.sendTestCmd', {
            host: values.host,
            port: values.port,
            coa: values.coa,
          })
          setResult(JSON.stringify(res, null, 2))
          message.success('测试命令发送成功')
        } catch (error) {
          const msg = error instanceof Error ? error.message : String(error)
          setResult(`错误: ${msg}`)
          message.error(msg)
        } finally {
          setLoading(false)
        }
      },
    })
  }

  // 发送总召唤
  async function sendInterrogation(values: any) {
    Modal.confirm({
      title: '⚠️ 确认发送总召唤命令',
      content: (
        <div>
          <p>即将向以下装置发送总召唤命令：</p>
          <p><strong>从站地址：</strong>{values.host}:{values.port}</p>
          <p><strong>公共地址：</strong>{values.coa}</p>
          <p style={{ marginTop: 16, color: '#faad14' }}>
            该操作将请求装置上报所有数据点的当前值，是否继续？
          </p>
        </div>
      ),
      okText: '确认发送',
      cancelText: '取消',
      onOk: async () => {
        setLoading(true)
        setResult('')
        try {
          const res = await invoke<any>(props.settings, 'ieccaller.sendInterrogationCmd', {
            host: values.host,
            port: values.port,
            coa: values.coa,
          })
          setResult(JSON.stringify(res, null, 2))
          message.success('总召唤命令发送成功')
        } catch (error) {
          const msg = error instanceof Error ? error.message : String(error)
          setResult(`错误: ${msg}`)
          message.error(msg)
        } finally {
          setLoading(false)
        }
      },
    })
  }

  // 发送单点命令
  async function sendSingleCommand(values: any) {
    Modal.confirm({
      title: '⚠️ 确认发送单点命令',
      content: (
        <div>
          <p>即将向以下装置发送单点命令：</p>
          <p><strong>从站地址：</strong>{values.host}:{values.port}</p>
          <p><strong>公共地址：</strong>{values.coa}</p>
          <p><strong>信息对象地址：</strong>{values.ioa}</p>
          <p><strong>命令值：</strong>{values.value === 0 ? '分/OFF' : '合/ON'}</p>
          <p><strong>选择/执行：</strong>{values.se ? '选择' : '执行'}</p>
          <p style={{ marginTop: 16, color: '#ff4d4f' }}>
            <strong>该操作将直接控制现场设备，是否继续？</strong>
          </p>
        </div>
      ),
      okText: '确认发送',
      okType: 'danger',
      cancelText: '取消',
      onOk: async () => {
        setLoading(true)
        setResult('')
        try {
          const res = await invoke<any>(props.settings, 'ieccaller.sendSingleCommand', {
            host: values.host,
            port: values.port,
            coa: values.coa,
            ioa: values.ioa,
            value: values.value,
            qu: values.qu || 0,
            se: values.se !== undefined ? values.se : false,
          })
          setResult(JSON.stringify(res, null, 2))
          message.success('单点命令发送成功')
        } catch (error) {
          const msg = error instanceof Error ? error.message : String(error)
          setResult(`错误: ${msg}`)
          message.error(msg)
        } finally {
          setLoading(false)
        }
      },
    })
  }

  // 发送双点命令
  async function sendDoubleCommand(values: any) {
    Modal.confirm({
      title: '⚠️ 确认发送双点命令',
      content: (
        <div>
          <p>即将向以下装置发送双点命令：</p>
          <p><strong>从站地址：</strong>{values.host}:{values.port}</p>
          <p><strong>公共地址：</strong>{values.coa}</p>
          <p><strong>信息对象地址：</strong>{values.ioa}</p>
          <p><strong>命令值：</strong>{values.value === 1 ? '分' : values.value === 2 ? '合' : '未用'}</p>
          <p><strong>选择/执行：</strong>{values.se ? '选择' : '执行'}</p>
          <p style={{ marginTop: 16, color: '#ff4d4f' }}>
            <strong>该操作将直接控制现场设备，是否继续？</strong>
          </p>
        </div>
      ),
      okText: '确认发送',
      okType: 'danger',
      cancelText: '取消',
      onOk: async () => {
        setLoading(true)
        setResult('')
        try {
          const res = await invoke<any>(props.settings, 'ieccaller.sendDoubleCommand', {
            host: values.host,
            port: values.port,
            coa: values.coa,
            ioa: values.ioa,
            value: values.value,
            qu: values.qu || 0,
            se: values.se !== undefined ? values.se : false,
          })
          setResult(JSON.stringify(res, null, 2))
          message.success('双点命令发送成功')
        } catch (error) {
          const msg = error instanceof Error ? error.message : String(error)
          setResult(`错误: ${msg}`)
          message.error(msg)
        } finally {
          setLoading(false)
        }
      },
    })
  }

  // 发送设定值命令（浮点数）
  async function sendSetpointFloat(values: any) {
    Modal.confirm({
      title: '⚠️ 确认发送设定值命令',
      content: (
        <div>
          <p>即将向以下装置发送浮点数设定值命令：</p>
          <p><strong>从站地址：</strong>{values.host}:{values.port}</p>
          <p><strong>公共地址：</strong>{values.coa}</p>
          <p><strong>信息对象地址：</strong>{values.ioa}</p>
          <p><strong>设定值：</strong>{values.value}</p>
          <p><strong>选择/执行：</strong>{values.se ? '选择' : '执行'}</p>
          <p style={{ marginTop: 16, color: '#ff4d4f' }}>
            <strong>该操作将修改设备模拟量设定值，是否继续？</strong>
          </p>
        </div>
      ),
      okText: '确认发送',
      okType: 'danger',
      cancelText: '取消',
      onOk: async () => {
        setLoading(true)
        setResult('')
        try {
          const res = await invoke<any>(props.settings, 'ieccaller.sendSetpointFloat', {
            host: values.host,
            port: values.port,
            coa: values.coa,
            ioa: values.ioa,
            value: String(values.value),
            qos: values.qos || 0,
            se: values.se !== undefined ? values.se : false,
          })
          setResult(JSON.stringify(res, null, 2))
          message.success('设定值命令发送成功')
        } catch (error) {
          const msg = error instanceof Error ? error.message : String(error)
          setResult(`错误: ${msg}`)
          message.error(msg)
        } finally {
          setLoading(false)
        }
      },
    })
  }

  const tabItems = [
    {
      key: 'test',
      label: '测试命令',
      children: (
        <Card>
          <Form
            layout="vertical"
            onFinish={sendTestCmd}
            initialValues={{ port: 2404, coa: 1 }}
          >
            <Alert
              message="测试命令 (Test Command)"
              description="用于测试链路连接状态，不影响实际设备。需要提供从站地址（host:port）和公共地址（COA）。"
              type="info"
              showIcon
              style={{ marginBottom: 16 }}
            />
            <Form.Item
              label="从站地址 (Host)"
              name="host"
              rules={[{ required: true, message: '请输入从站地址' }]}
            >
              <Input placeholder="例如: 192.168.1.100" />
            </Form.Item>
            <Form.Item
              label="端口 (Port)"
              name="port"
              rules={[{ required: true, message: '请输入端口' }]}
            >
              <InputNumber min={1} max={65535} style={{ width: '100%' }} />
            </Form.Item>
            <Form.Item
              label="公共地址 (COA)"
              name="coa"
              rules={[{ required: true, message: '请输入 COA' }]}
            >
              <InputNumber min={0} max={65535} style={{ width: '100%' }} />
            </Form.Item>
            <Form.Item>
              <Button
                type="primary"
                htmlType="submit"
                icon={<SendOutlined />}
                loading={loading}
              >
                发送测试命令
              </Button>
            </Form.Item>
          </Form>
        </Card>
      ),
    },
    {
      key: 'interrogation',
      label: '总召唤',
      children: (
        <Card>
          <Form
            layout="vertical"
            onFinish={sendInterrogation}
            initialValues={{ port: 2404, coa: 1 }}
          >
            <Alert
              message="总召唤命令 (Interrogation Command)"
              description="请求装置上报所有数据点的当前值。"
              type="info"
              showIcon
              style={{ marginBottom: 16 }}
            />
            <Form.Item
              label="从站地址 (Host)"
              name="host"
              rules={[{ required: true, message: '请输入从站地址' }]}
            >
              <Input placeholder="例如: 192.168.1.100" />
            </Form.Item>
            <Form.Item
              label="端口 (Port)"
              name="port"
              rules={[{ required: true, message: '请输入端口' }]}
            >
              <InputNumber min={1} max={65535} style={{ width: '100%' }} />
            </Form.Item>
            <Form.Item
              label="公共地址 (COA)"
              name="coa"
              rules={[{ required: true, message: '请输入 COA' }]}
            >
              <InputNumber min={0} max={65535} style={{ width: '100%' }} />
            </Form.Item>
            <Form.Item>
              <Button
                type="primary"
                htmlType="submit"
                icon={<SendOutlined />}
                loading={loading}
              >
                发送总召唤
              </Button>
            </Form.Item>
          </Form>
        </Card>
      ),
    },
    {
      key: 'single',
      label: '单点命令',
      children: (
        <Card>
          <Form
            layout="vertical"
            onFinish={sendSingleCommand}
            initialValues={{ port: 2404, value: 0, qu: 0, se: false }}
          >
            <Alert
              message="单点命令 (C_SC_NA_1)"
              description="用于控制单点设备（如开关），value: 0=分/OFF, 1=合/ON"
              type="info"
              showIcon
              style={{ marginBottom: 16 }}
            />
            <Space style={{ width: '100%' }} size="large">
              <Form.Item
                label="从站地址 (Host)"
                name="host"
                rules={[{ required: true, message: '请输入从站地址' }]}
                style={{ marginBottom: 0, minWidth: 200 }}
              >
                <Input placeholder="192.168.1.100" />
              </Form.Item>
              <Form.Item
                label="端口 (Port)"
                name="port"
                rules={[{ required: true, message: '请输入端口' }]}
                style={{ marginBottom: 0 }}
              >
                <InputNumber min={1} max={65535} style={{ width: 120 }} />
              </Form.Item>
            </Space>
            <Space style={{ width: '100%' }} size="large">
              <Form.Item
                label="公共地址 (COA)"
                name="coa"
                rules={[{ required: true, message: '请输入 COA' }]}
                style={{ marginBottom: 0 }}
              >
                <InputNumber min={0} max={65535} style={{ width: 150 }} />
              </Form.Item>
              <Form.Item
                label="信息对象地址 (IOA)"
                name="ioa"
                rules={[{ required: true, message: '请输入 IOA' }]}
                style={{ marginBottom: 0 }}
              >
                <InputNumber min={0} max={16777215} style={{ width: 150 }} />
              </Form.Item>
            </Space>
            <Form.Item
              label="命令值"
              name="value"
              rules={[{ required: true, message: '请选择命令值' }]}
            >
              <Radio.Group>
                <Radio value={0}>分/OFF</Radio>
                <Radio value={1}>合/ON</Radio>
              </Radio.Group>
            </Form.Item>
            <Form.Item
              label="限定词 (QU)"
              name="qu"
            >
              <InputNumber min={0} max={31} style={{ width: '100%' }} />
            </Form.Item>
            <Form.Item
              label="选择/执行"
              name="se"
              valuePropName="checked"
            >
              <Radio.Group>
                <Radio value={false}>执行</Radio>
                <Radio value={true}>选择</Radio>
              </Radio.Group>
            </Form.Item>
            <Form.Item>
              <Button
                type="primary"
                htmlType="submit"
                icon={<SendOutlined />}
                loading={loading}
              >
                发送单点命令
              </Button>
            </Form.Item>
          </Form>
        </Card>
      ),
    },
    {
      key: 'double',
      label: '双点命令',
      children: (
        <Card>
          <Form
            layout="vertical"
            onFinish={sendDoubleCommand}
            initialValues={{ port: 2404, value: 1, qu: 0, se: false }}
          >
            <Alert
              message="双点命令 (C_DC_NA_1)"
              description="用于控制双点设备，value: 0=未用, 1=分, 2=合, 3=未用"
              type="info"
              showIcon
              style={{ marginBottom: 16 }}
            />
            <Space style={{ width: '100%' }} size="large">
              <Form.Item
                label="从站地址 (Host)"
                name="host"
                rules={[{ required: true, message: '请输入从站地址' }]}
                style={{ marginBottom: 0, minWidth: 200 }}
              >
                <Input placeholder="192.168.1.100" />
              </Form.Item>
              <Form.Item
                label="端口 (Port)"
                name="port"
                rules={[{ required: true, message: '请输入端口' }]}
                style={{ marginBottom: 0 }}
              >
                <InputNumber min={1} max={65535} style={{ width: 120 }} />
              </Form.Item>
            </Space>
            <Space style={{ width: '100%' }} size="large">
              <Form.Item
                label="公共地址 (COA)"
                name="coa"
                rules={[{ required: true, message: '请输入 COA' }]}
                style={{ marginBottom: 0 }}
              >
                <InputNumber min={0} max={65535} style={{ width: 150 }} />
              </Form.Item>
              <Form.Item
                label="信息对象地址 (IOA)"
                name="ioa"
                rules={[{ required: true, message: '请输入 IOA' }]}
                style={{ marginBottom: 0 }}
              >
                <InputNumber min={0} max={16777215} style={{ width: 150 }} />
              </Form.Item>
            </Space>
            <Form.Item
              label="命令值"
              name="value"
              rules={[{ required: true, message: '请选择命令值' }]}
            >
              <Radio.Group>
                <Radio value={1}>分</Radio>
                <Radio value={2}>合</Radio>
              </Radio.Group>
            </Form.Item>
            <Form.Item
              label="限定词 (QU)"
              name="qu"
            >
              <InputNumber min={0} max={31} style={{ width: '100%' }} />
            </Form.Item>
            <Form.Item
              label="选择/执行"
              name="se"
            >
              <Radio.Group>
                <Radio value={false}>执行</Radio>
                <Radio value={true}>选择</Radio>
              </Radio.Group>
            </Form.Item>
            <Form.Item>
              <Button
                type="primary"
                htmlType="submit"
                icon={<SendOutlined />}
                loading={loading}
              >
                发送双点命令
              </Button>
            </Form.Item>
          </Form>
        </Card>
      ),
    },
    {
      key: 'setpoint',
      label: '设定值命令',
      children: (
        <Card>
          <Form
            layout="vertical"
            onFinish={sendSetpointFloat}
            initialValues={{ port: 2404, qos: 0, se: false }}
          >
            <Alert
              message="浮点数设定值命令 (C_SE_NC_1)"
              description="用于设置模拟量设定值（如温度、压力等）"
              type="info"
              showIcon
              style={{ marginBottom: 16 }}
            />
            <Space style={{ width: '100%' }} size="large">
              <Form.Item
                label="从站地址 (Host)"
                name="host"
                rules={[{ required: true, message: '请输入从站地址' }]}
                style={{ marginBottom: 0, minWidth: 200 }}
              >
                <Input placeholder="192.168.1.100" />
              </Form.Item>
              <Form.Item
                label="端口 (Port)"
                name="port"
                rules={[{ required: true, message: '请输入端口' }]}
                style={{ marginBottom: 0 }}
              >
                <InputNumber min={1} max={65535} style={{ width: 120 }} />
              </Form.Item>
            </Space>
            <Space style={{ width: '100%' }} size="large">
              <Form.Item
                label="公共地址 (COA)"
                name="coa"
                rules={[{ required: true, message: '请输入 COA' }]}
                style={{ marginBottom: 0 }}
              >
                <InputNumber min={0} max={65535} style={{ width: 150 }} />
              </Form.Item>
              <Form.Item
                label="信息对象地址 (IOA)"
                name="ioa"
                rules={[{ required: true, message: '请输入 IOA' }]}
                style={{ marginBottom: 0 }}
              >
                <InputNumber min={0} max={16777215} style={{ width: 150 }} />
              </Form.Item>
            </Space>
            <Form.Item
              label="设定值"
              name="value"
              rules={[{ required: true, message: '请输入设定值' }]}
            >
              <InputNumber step={0.01} style={{ width: '100%' }} placeholder="浮点数值" />
            </Form.Item>
            <Form.Item
              label="品质描述 (QOS)"
              name="qos"
            >
              <InputNumber min={0} max={127} style={{ width: '100%' }} />
            </Form.Item>
            <Form.Item
              label="选择/执行"
              name="se"
            >
              <Radio.Group>
                <Radio value={false}>执行</Radio>
                <Radio value={true}>选择</Radio>
              </Radio.Group>
            </Form.Item>
            <Form.Item>
              <Button
                type="primary"
                htmlType="submit"
                icon={<SendOutlined />}
                loading={loading}
              >
                发送设定值命令
              </Button>
            </Form.Item>
          </Form>
        </Card>
      ),
    },
  ]

  return (
    <div style={{ padding: '24px', backgroundColor: '#f0f2f5', minHeight: '100vh' }}>
      <div style={{ marginBottom: 24 }}>
        <h1 style={{ margin: 0, fontSize: 24, fontWeight: 600 }}>
          <ThunderboltOutlined style={{ marginRight: 8, color: '#faad14' }} />
          IEC 104 控制指令
        </h1>
        <p style={{ margin: '4px 0 0 0', color: '#666', fontSize: 14 }}>
          发送 IEC 60870-5-104 控制命令到远端装置
        </p>
      </div>

      <Card style={{ marginBottom: 16 }}>
        <Alert
          message="⚠️ 警告"
          description="控制命令会直接操作现场设备，请谨慎使用！确保了解命令含义和设备响应。所有命令需要提供从站地址（Host:Port）、公共地址（COA）和信息对象地址（IOA）。"
          type="warning"
          showIcon
          closable
        />
      </Card>

      <Card>
        <Tabs items={tabItems} />
      </Card>

      {result && (
        <Card title="执行结果" style={{ marginTop: 16 }}>
          <pre style={{
            background: '#f5f5f5',
            padding: '16px',
            borderRadius: '4px',
            overflow: 'auto',
            maxHeight: '400px',
            fontSize: '12px',
          }}>
            {result}
          </pre>
        </Card>
      )}
    </div>
  )
}
