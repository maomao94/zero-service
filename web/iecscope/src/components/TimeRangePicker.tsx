import type { CSSProperties } from 'react'
import { Button, DatePicker, Tag, Tooltip, theme } from 'antd'
import { CalendarOutlined, CopyOutlined } from '@ant-design/icons'
import type { Dayjs } from 'dayjs'
import { copyText } from '../lib/clipboard'
import { formatSpan } from '../lib/timeWindow'
import { RangePresets, TIME_RANGE_PRESETS } from './RangePresets'

const { RangePicker } = DatePicker

// 与后端 parseTimeParam 约定一致：统一 yyyy-MM-dd HH:mm:ss。
export const REQUEST_TIME_FORMAT = 'YYYY-MM-DD HH:mm:ss'

export interface TimeRangePickerProps {
  start: Dayjs
  end: Dayjs
  onChange: (start: Dayjs, end: Dayjs) => void
  disabled?: boolean
  // showPresets 控制是否展示快捷档位按钮，默认展示。
  showPresets?: boolean
  // showRequestPreview 控制是否展示实际请求的时间参数，默认展示。
  showRequestPreview?: boolean
  style?: CSSProperties
  pickerStyle?: CSSProperties
}

// TimeRangePicker 统一时间范围控件：
// 1. 起止时间合并为一个区间选择器，明确标注“开始时间 ~ 结束时间”，不再出现两个孤立输入框；
// 2. 禁止清空（allowClear=false），时间范围必填，避免清空后静默回填上一次的值；
// 3. 直接展示本次请求实际发送的 startTime / endTime，参数所见即所发；
// 4. 起止时间倒置时立即标红提示，避免发起必然空结果的查询。
export function TimeRangePicker(props: TimeRangePickerProps) {
  const { token } = theme.useToken()
  const { start, end, onChange, disabled } = props

  const startText = start.format(REQUEST_TIME_FORMAT)
  const endText = end.format(REQUEST_TIME_FORMAT)
  const invalidOrder = !start.isBefore(end)
  const spanMs = Math.max(0, end.diff(start))

  return (
    <div style={{ display: 'flex', flexDirection: 'column', gap: 8, ...props.style }}>
      <div style={{ display: 'flex', flexWrap: 'wrap', alignItems: 'center', gap: 10 }}>
        <span
          style={{
            display: 'inline-flex',
            alignItems: 'center',
            gap: 6,
            fontSize: 13,
            fontWeight: 600,
            color: token.colorText,
          }}
        >
          <CalendarOutlined style={{ color: token.colorPrimary }} />
          时间范围
          <span style={{ color: token.colorError }}>*</span>
        </span>
        <RangePicker
          value={[start, end]}
          onChange={(values) => {
            if (!values || !values[0] || !values[1]) return
            onChange(values[0], values[1])
          }}
          allowClear={false}
          showTime
          format={REQUEST_TIME_FORMAT}
          separator={<span style={{ color: token.colorTextTertiary }}>~</span>}
          placeholder={['开始时间', '结束时间']}
          presets={TIME_RANGE_PRESETS.map((preset) => ({ label: preset.label, value: preset.range }))}
          status={invalidOrder ? 'error' : undefined}
          disabled={disabled}
          style={{ width: 380, ...props.pickerStyle }}
        />
        <Tag color={invalidOrder ? 'error' : 'processing'} style={{ marginInlineEnd: 0 }}>
          {invalidOrder ? '区间无效' : `跨度 ${formatSpan(spanMs)}`}
        </Tag>
      </div>

      {props.showPresets !== false && <RangePresets onChange={onChange} disabled={disabled} />}

      {props.showRequestPreview !== false && (
        <div
          style={{
            display: 'flex',
            flexWrap: 'wrap',
            alignItems: 'center',
            gap: 10,
            padding: '6px 10px',
            borderRadius: token.borderRadius,
            background: token.colorFillQuaternary,
            border: `1px dashed ${invalidOrder ? token.colorErrorBorder : token.colorBorderSecondary}`,
          }}
        >
          <span style={{ fontSize: 12, color: token.colorTextTertiary }}>实际请求</span>
          <code
            style={{
              fontSize: 12,
              fontFamily: token.fontFamilyCode,
              color: invalidOrder ? token.colorError : token.colorText,
            }}
          >
            startTime={startText}
          </code>
          <span style={{ fontSize: 12, color: token.colorTextQuaternary }}>~</span>
          <code
            style={{
              fontSize: 12,
              fontFamily: token.fontFamilyCode,
              color: invalidOrder ? token.colorError : token.colorText,
            }}
          >
            endTime={endText}
          </code>
          <Tooltip title="复制本次查询的时间参数">
            <Button
              size="small"
              type="text"
              icon={<CopyOutlined />}
              onClick={() =>
                void copyText(JSON.stringify({ startTime: startText, endTime: endText }), '时间参数')
              }
            />
          </Tooltip>
        </div>
      )}

      {invalidOrder && (
        <span style={{ fontSize: 12, color: token.colorError }}>
          开始时间必须早于结束时间，当前条件查询不到数据，请调整后再查询
        </span>
      )}
    </div>
  )
}
