import { useState, useEffect } from 'react'
import { Card, Button, Input, Space, Modal, Form, Tag, message, Radio, Tooltip } from 'antd'
import { PlusOutlined, ReloadOutlined, ExclamationCircleOutlined, LinkOutlined } from '@ant-design/icons'
import type { ColumnsType } from 'antd/es/table'
import { invoke } from '../lib/api'
import { UNASSIGNED_CODE } from '../lib/format'
import type { Settings } from '../lib/api'
import type { PointBindTarget } from '../lib/pointBinding'
import { PointBindingDrawer, ResizableTable } from '../components'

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
  const [filterStatus, setFilterStatus] = useState<'all' | 'enabled' | 'disabled'>('enabled')
  const [modalVisible, setModalVisible] = useState(false)
  const [form] = Form.useForm()
  // 关联点位抽屉：按业务类型绑定/解绑点位
  const [bindTarget, setBindTarget] = useState<PointBindTarget | null>(null)

  // 加载业务类型列表
  async function loadList() {
    setLoading(true)
    try {
      const res = await invoke<{ items: BusinessTypeItem[] }>(
        props.settings,
        'ieccaller.listBusinessTypes',
        { includeDisabled: filterStatus !== 'enabled' }
      )

      // 前端再做一次过滤，支持"仅停用"视图
      let filteredItems = res.items ?? []
      if (filterStatus === 'disabled') {
        filteredItems = filteredItems.filter(item => !item.enabled)
      }

      setItems(filteredItems)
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
  }, [filterStatus])

  // 停用时增加确认对话框
  function confirmToggleEnabled(record: BusinessTypeItem) {
    const willEnable = !record.enabled

    if (willEnable) {
      // 启用不需要确认
      void toggleEnabled(record.code, true)
      return
    }

    // 停用需要确认
    Modal.confirm({
      title: '确认停用业务类型',
      icon: <ExclamationCircleOutlined />,
      content: (
        <div>
          <p>即将停用业务类型：<code style={{ color: 'var(--accent)' }}>{record.code}</code> ({record.name})</p>
          <p style={{ color: 'var(--danger)', marginTop: 8 }}>
            停用前请先解绑该业务类型下的全部关联点位，否则无法停用；停用后新增点位时不可选择该业务类型。
          </p>
        </div>
      ),
      okText: '确认停用',
      okType: 'danger',
      cancelText: '取消',
      onOk: () => toggleEnabled(record.code, false),
    })
  }

  // 切换业务类型启用状态
  async function toggleEnabled(code: string, enabled: boolean) {
    try {
      await invoke(props.settings, 'ieccaller.updateBusinessTypeStatus', {
        code,
        enabled,
      })

      // 更明确的成功反馈
      if (enabled) {
        message.success('已启用')
      } else {
        message.success('已停用，可在"仅停用"或"全部"视图中查看')
        // 如果当前是"仅启用"视图，自动切换到"全部"视图
        if (filterStatus === 'enabled') {
          setFilterStatus('all')
        }
      }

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
      render: (text, record) => (
        <span>
          <code style={{ color: record.enabled ? 'var(--accent)' : 'var(--text-3)' }}>{text}</code>
          {!record.enabled && (
            <Tag color="default" style={{ marginLeft: 8 }}>已停用</Tag>
          )}
        </span>
      ),
    },
    {
      title: '业务类型名称',
      dataIndex: 'name',
      key: 'name',
      width: 200,
      render: (text, record) => (
        <span style={{ color: record.enabled ? undefined : 'var(--text-3)' }}>{text}</span>
      ),
    },
    {
      title: '排序',
      dataIndex: 'sort',
      key: 'sort',
      width: 100,
      align: 'right',
      render: (sort, record) => (
        <span style={{ color: record.enabled ? undefined : 'var(--text-3)' }}>{sort}</span>
      ),
    },
    {
      title: '状态',
      dataIndex: 'enabled',
      key: 'enabled',
      width: 120,
      render: (enabled: boolean) => (
        <Tag color={enabled ? 'success' : 'default'} style={{ minWidth: 48, textAlign: 'center' }}>
          {enabled ? '启用中' : '已停用'}
        </Tag>
      ),
    },
    {
      title: '操作',
      key: 'action',
      width: 220,
      render: (_, record) => {
        const isReserved = record.code === UNASSIGNED_CODE
        const button = (
          <Button
            size="small"
            type={record.enabled ? 'default' : 'primary'}
            danger={record.enabled}
            onClick={() => confirmToggleEnabled(record)}
            disabled={isReserved}
          >
            {record.enabled ? '停用' : '启用'}
          </Button>
        )

        if (isReserved) {
          return <Tooltip title="保留业务类型，不可修改状态">{button}</Tooltip>
        }
        return (
          <Space size={4}>
            {button}
            <Button
              size="small"
              type="link"
              icon={<LinkOutlined />}
              style={{ paddingInline: 4 }}
              onClick={() => setBindTarget({ type: 'businessType', code: record.code, name: record.name })}
            >
              关联点位
            </Button>
          </Space>
        )
      },
    },
  ]

  // 统计信息
  const enabledCount = items.filter(item => item.enabled).length
  const disabledCount = items.filter(item => !item.enabled).length
  const totalCount = items.length

  return (
    <div style={{ padding: '24px', backgroundColor: 'var(--bg-main)', minHeight: '100vh' }}>
      <div style={{ marginBottom: 24 }}>
        <h1 style={{ margin: 0, fontSize: 24, fontWeight: 600 }}>业务类型管理</h1>
        <p style={{ margin: '4px 0 0 0', color: 'var(--text-2)', fontSize: 14 }}>
          业务类型字典维护，支持新增，一旦创建不允许修改或删除
        </p>
      </div>

      <Card style={{ marginBottom: 16 }}>
        <Space size="large">
          <div>
            <span style={{ marginRight: 8, color: 'var(--text-2)' }}>显示：</span>
            <Radio.Group
              value={filterStatus}
              onChange={(e) => setFilterStatus(e.target.value)}
              optionType="button"
              buttonStyle="solid"
            >
              <Radio.Button value="enabled">
                仅启用 {filterStatus === 'enabled' && `(${enabledCount})`}
              </Radio.Button>
              <Radio.Button value="all">
                全部 {filterStatus === 'all' && `(${totalCount})`}
              </Radio.Button>
              <Radio.Button value="disabled">
                仅停用 {filterStatus === 'disabled' && `(${disabledCount})`}
              </Radio.Button>
            </Radio.Group>
          </div>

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

      <Card
        title={
          <span>
            业务类型列表
            <span style={{ marginLeft: 8, fontWeight: 400, color: 'var(--text-3)' }}>
              （共 {totalCount} 个，启用 {enabledCount} 个，停用 {disabledCount} 个）
            </span>
          </span>
        }
      >
        <ResizableTable
          columns={columns}
          dataSource={items}
          rowKey="code"
          loading={loading}
          pagination={false}
          locale={{ emptyText: '暂无业务类型' }}
          rowClassName={(record) => !record.enabled ? 'row-disabled' : ''}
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

      {/* 关联点位抽屉：按业务类型绑定/解绑点位 */}
      <PointBindingDrawer
        settings={props.settings}
        target={bindTarget}
        open={!!bindTarget}
        onClose={() => setBindTarget(null)}
        onChanged={() => void loadList()}
      />

      {/* 样式支持 */}
      <style>{`
        .row-disabled {
          background-color: var(--panel-2) !important;
        }
        .row-disabled:hover {
          background-color: var(--bg-hover) !important;
        }
      `}</style>
    </div>
  )
}
