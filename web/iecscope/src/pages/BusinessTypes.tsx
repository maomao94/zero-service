import { useState, useEffect } from 'react'
import { Card, Table, Button, Input, Space, Modal, Form, Switch, message } from 'antd'
import { PlusOutlined, ReloadOutlined } from '@ant-design/icons'
import type { ColumnsType } from 'antd/es/table'
import { invoke } from '../lib/api'
import type { Settings } from '../lib/api'

interface BusinessTypeItem {
  code: string
  name: string
  sort: number
  enabled: boolean
}

interface Props {
  settings: Settings
  onError: (message: string) => void
}

export function BusinessTypesPage(props: Props) {
  const [items, setItems] = useState<BusinessTypeItem[]>([])
  const [loading, setLoading] = useState(false)
  const [includeDisabled, setIncludeDisabled] = useState(false)
  const [modalVisible, setModalVisible] = useState(false)
  const [form] = Form.useForm()

  // 加载业务类型列表
  async function loadList() {
    setLoading(true)
    try {
      const res = await invoke<{ items: BusinessTypeItem[] }>(
        props.settings,
        'ieccaller.listBusinessTypes',
        { includeDisabled }
      )
      setItems(res.items ?? [])
      props.onError('')
    } catch (error) {
      const msg = error instanceof Error ? error.message : String(error)
      props.onError(msg)
      message.error(msg)
    } finally {
      setLoading(false)
    }
  }

  useEffect(() => {
    void loadList()
  }, [includeDisabled])

  // 切换业务类型启用状态
  async function toggleEnabled(code: string, enabled: boolean) {
    try {
      await invoke(props.settings, 'ieccaller.updateBusinessTypeStatus', {
        code,
        enabled,
      })
      message.success(enabled ? '已启用' : '已停用')
      void loadList()
    } catch (error) {
      const msg = error instanceof Error ? error.message : String(error)
      message.error(`操作失败: ${msg}`)
    }
  }

  // 创建业务类型
  async function createBusinessType(values: any) {
    try {
      await invoke(props.settings, 'ieccaller.createBusinessType', {
        code: values.code,
        name: values.name,
        sort: values.sort || 0,
      })
      message.success('创建成功')
      setModalVisible(false)
      form.resetFields()
      void loadList()
    } catch (error) {
      const msg = error instanceof Error ? error.message : String(error)
      message.error(`创建失败: ${msg}`)
    }
  }

  async function handleSubmit() {
    try {
      const values = await form.validateFields()
      await createBusinessType(values)
    } catch (error) {
      console.error('表单验证失败', error)
    }
  }

  const columns: ColumnsType<BusinessTypeItem> = [
    {
      title: '业务类型编码',
      dataIndex: 'code',
      key: 'code',
      width: 200,
      render: (text) => <code style={{ color: '#1890ff' }}>{text}</code>,
    },
    {
      title: '业务类型名称',
      dataIndex: 'name',
      key: 'name',
      width: 200,
    },
    {
      title: '排序',
      dataIndex: 'sort',
      key: 'sort',
      width: 100,
      align: 'right',
    },
    {
      title: '状态',
      dataIndex: 'enabled',
      key: 'enabled',
      width: 100,
      render: (enabled: boolean) => (
        <span style={{ color: enabled ? '#52c41a' : '#d9d9d9' }}>
          {enabled ? '启用' : '停用'}
        </span>
      ),
    },
    {
      title: '操作',
      key: 'action',
      width: 120,
      render: (_, record) => (
        <Button
          size="small"
          danger={record.enabled}
          onClick={() => toggleEnabled(record.code, !record.enabled)}
          disabled={record.code === '__unassigned__'}
        >
          {record.enabled ? '停用' : '启用'}
        </Button>
      ),
    },
  ]

  return (
    <div style={{ padding: '24px', backgroundColor: '#f0f2f5', minHeight: '100vh' }}>
      <div style={{ marginBottom: 24 }}>
        <h1 style={{ margin: 0, fontSize: 24, fontWeight: 600 }}>业务类型管理</h1>
        <p style={{ margin: '4px 0 0 0', color: '#666', fontSize: 14 }}>
          业务类型字典维护，支持新增，一旦创建不允许修改或删除
        </p>
      </div>

      <Card style={{ marginBottom: 16 }}>
        <Space>
          <Switch
            checkedChildren="显示停用"
            unCheckedChildren="仅启用"
            checked={includeDisabled}
            onChange={setIncludeDisabled}
          />
          <Button
            icon={<ReloadOutlined />}
            onClick={() => void loadList()}
            loading={loading}
          >
            刷新
          </Button>
          <Button
            type="primary"
            icon={<PlusOutlined />}
            onClick={() => { form.resetFields(); setModalVisible(true); }}
          >
            新增业务类型
          </Button>
        </Space>
      </Card>

      <Card title={`业务类型列表（${items.length}）`}>
        <Table
          columns={columns}
          dataSource={items}
          rowKey="code"
          loading={loading}
          pagination={false}
          locale={{ emptyText: '暂无业务类型' }}
        />
      </Card>

      {/* 新增对话框 */}
      <Modal
        title="新增业务类型"
        open={modalVisible}
        onOk={handleSubmit}
        onCancel={() => { setModalVisible(false); form.resetFields(); }}
        okText="确定"
        cancelText="取消"
        width={600}
      >
        <Form
          form={form}
          layout="vertical"
          autoComplete="off"
        >
          <Form.Item
            label="业务类型编码"
            name="code"
            rules={[
              { required: true, message: '请输入业务类型编码' },
              { max: 64, message: '编码长度不能超过64个字符' },
              { pattern: /^[a-zA-Z0-9_-]+$/, message: '编码只能包含字母、数字、下划线和短横线' },
            ]}
            extra="编码是唯一键，创建后不可修改"
          >
            <Input placeholder="例如: electric_power" />
          </Form.Item>
          <Form.Item
            label="业务类型名称"
            name="name"
            rules={[
              { required: true, message: '请输入业务类型名称' },
              { max: 64, message: '名称长度不能超过64个字符' },
            ]}
          >
            <Input placeholder="例如: 电力系统" />
          </Form.Item>
          <Form.Item
            label="排序"
            name="sort"
            initialValue={0}
            extra="数值越小越靠前"
          >
            <Input type="number" placeholder="0" />
          </Form.Item>
        </Form>
      </Modal>
    </div>
  )
}
