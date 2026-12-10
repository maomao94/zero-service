package dbx

import (
	"encoding/base64"
	"errors"
	"strconv"
	"strings"
)

// ErrInvalidCursor 表示分页游标不是合法的 base64 或前缀不匹配。
var ErrInvalidCursor = errors.New("invalid cursor")

// EncodeCursor 把内部游标值编码为不透明 pageToken。
func EncodeCursor(value string) string {
	return base64.RawURLEncoding.EncodeToString([]byte(value))
}

// DecodeCursor 解析不透明 pageToken，空 token 返回空串。
func DecodeCursor(token string) (string, error) {
	token = strings.TrimSpace(token)
	if token == "" {
		return "", nil
	}
	raw, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil {
		return "", ErrInvalidCursor
	}
	return string(raw), nil
}

// EncodePrefixedCursor 编码带业务前缀的游标，用于区分不同接口的 token。
func EncodePrefixedCursor(prefix, value string) string {
	return EncodeCursor(prefix + value)
}

// DecodePrefixedCursor 解析带业务前缀的游标，前缀不匹配返回 ErrInvalidCursor。
func DecodePrefixedCursor(token, prefix string) (string, error) {
	raw, err := DecodeCursor(token)
	if err != nil {
		return "", err
	}
	if raw == "" {
		return "", nil
	}
	if !strings.HasPrefix(raw, prefix) {
		return "", ErrInvalidCursor
	}
	return strings.TrimPrefix(raw, prefix), nil
}

// EncodeIntCursor 把整数游标编码为不透明 pageToken。
func EncodeIntCursor(value int64) string {
	return EncodeCursor(strconv.FormatInt(value, 10))
}

// DecodeIntCursor 解析整数游标，空 token 返回 0。
func DecodeIntCursor(token string) (int64, error) {
	raw, err := DecodeCursor(token)
	if err != nil {
		return 0, err
	}
	if raw == "" {
		return 0, nil
	}
	value, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || value < 0 {
		return 0, ErrInvalidCursor
	}
	return value, nil
}
