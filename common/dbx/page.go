package dbx

// TrimProbeRows 裁剪 LIMIT pageSize+1 探测查询的结果行。
//
// 分页查询统一多取 1 条记录探测是否还有下一页，多出的探测行不返回给调用方，
// 仅用于生成 next_page_token。该模式与数据库类型无关，适用于所有按
// ORDER BY + LIMIT pageSize+1（可选 OFFSET 或游标条件）下推分页的查询。
// 返回裁剪后的行与是否还有下一页。
func TrimProbeRows[T any](rows []T, pageSize int) ([]T, bool) {
	if len(rows) > pageSize {
		return rows[:pageSize], true
	}
	return rows, false
}

// NextOffsetToken 依据探测行裁剪结果生成下一页偏移量 pageToken。
// offset 为当前页起始偏移量；hasMore 为 false（无下一页）时返回空串。
// 解析侧对应 DecodeIntCursor，调用方负责把解析错误映射为业务错误码。
func NextOffsetToken(offset, pageSize int, hasMore bool) string {
	if !hasMore {
		return ""
	}
	return EncodeIntCursor(int64(offset + pageSize))
}
