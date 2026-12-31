import { useState } from 'react'
import type { CSSProperties } from 'react'
import { Button, DatePicker, Tag, Tooltip, theme } from 'antd'
import { CalendarOutlined, CopyOutlined } from '@ant-design/icons'
import type { Dayjs } from 'dayjs'
import { copyText } from '../lib/clipboard'
import { formatSpan } from '../lib/timeWindow'
import { FilterField } from './FilterField'
import { RangePresets, matchCalendarPresetKey } from './RangePresets'

const { RangePicker } = DatePicker

// 与后端 parseTimeParam / parseEndTimeParam 约定一致：统一 yyyy-MM-dd HH:mm:ss；
// endTime 按整秒闭区间由后端扩展到该秒 .999999，前端展示保持秒级。
export const REQUEST_TIME_FORMAT = 'YYYY-MM-DD HH:mm:ss'

export interface TimeRangePickerProps {
  start: Dayjs
  end: Dayjs
  onChange: (start: Dayjs, end: Dayjs) => void
  disabled?: boolean
  // showPresets 控制是否展示快捷范围选择，默认展示。
  showPresets?: boolean
  // showRequestPreview 控制是否展示实际请求的时间参数，默认展示。
  showRequestPreview?: boolean
  style?: CSSProperties
  pickerStyle?: CSSProperties
}

// TimeRangePicker 统一时间范围控件：
// 1. 采用 FilterField 标签布局，与页面其他筛选项对齐；
// 2. 起止时间合并为一个区间选择器，明确标注“开始时间 ~ 结束时间”，禁止清空；
// 3. 快捷档位按「最近 / 自然日」分组收进快捷范围下拉，与区间选择器、跨度 Tag 同行；
// 4. 起止时间倒置时立即标红提示，避免发起必然空结果的查询。
export function TimeRangePicker(props: TimeRangePickerProps) {
  const { token } = theme.useToken()
  const { start, end, onChange, disabled } = props
  const startText = start.format(REQUEST_TIME_FORMAT)
  const endText = end.format(REQUEST_TIME_FORMAT)
  const invalidOrder = !start.isBefore(end)
  const spanMs = Math.max(0, end.diff(start))
  // 记录快捷档位选中时的起止快照，用于识别当前区间是否仍来自该档位。
  const [picked, setPicked] = useState<{ key: string; startMs: number; endMs: number } | null>(null)
  const startMs = start.valueOf()
  const endMs = end.valueOf()
  const activePresetKey =
    picked && picked.startMs === startMs && picked.endMs === endMs
      ? picked.key
      : matchCalendarPresetKey(start, end)

  return (
    <div style={props.style}>
      <FilterField
        required
        label={
          <span className="time-range-label">
            <CalendarOutlined style={{ color: token.colorPrimary }} />
            时间范围
          </span>
        }
      >
        <div className="time-range-controls">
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
            status={invalidOrder ? 'error' : undefined}
            disabled={disabled}
            style={{ width: 380, maxWidth: '100%', ...props.pickerStyle }}
          />
          <Tag color={invalidOrder ? 'error' : 'processing'} style={{ marginInlineEnd: 0 }}>
            {invalidOrder ? '区间无效' : `跨度 ${formatSpan(spanMs)}`}
          </Tag>
          {props.showPresets !== false && (
            <RangePresets
              value={activePresetKey}
              disabled={disabled}
              onChange={(presetStart, presetEnd, key) => {
                setPicked({ key, startMs: presetStart.valueOf(), endMs: presetEnd.valueOf() })
                onChange(presetStart, presetEnd)
              }}
            />
          )}
        </div>

        {invalidOrder && (
          <span className="time-range-error">开始时间必须早于结束时间，当前条件查询不到数据，请调整后再查询</span>
        )}

        {props.showRequestPreview !== false && (
          <div className={`time-range-preview${invalidOrder ? ' time-range-preview-invalid' : ''}`}>
            <span className="time-range-preview-label">实际请求</span>
            <code className="time-range-preview-code">startTime={startText}</code>
            <span className="time-range-preview-sep">~</span>
            <code className="time-range-preview-code">endTime={endText}</code>
            <Tooltip title="复制本次查询的时间参数">
              <Button
                size="small"
                type="text"
                icon={<CopyOutlined />}
                aria-label="复制时间参数"
                onClick={() => void copyText(JSON.stringify({ startTime: startText, endTime: endText }), '时间参数')}
              />
            </Tooltip>
          </div>
        )}
      </FilterField>
    </div>
  )
}
