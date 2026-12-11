package logic

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"hash/fnv"
	"io"
	"strconv"
	"strings"
	"time"

	"zero-service/app/podengine/internal/svc"
	"zero-service/app/podengine/podengine"
	"zero-service/common/dbx"
	"zero-service/common/errx"
	"zero-service/third_party/extproto"

	"github.com/containerd/errdefs"
	"github.com/docker/docker/api/types/container"
	"github.com/zeromicro/go-zero/core/logx"
)

// maxPodLogBytes 限制单次日志响应大小，避免超大日志撑爆 gRPC 响应。
const (
	maxPodLogBytes   = 4 << 20
	maxLogFrameBytes = 32 << 20
	// incrementalLogTail 限制增量拉取的尾部窗口行数。
	// Docker 对 since + tail=all 会从头扫描日志文件，日志较大时单次查询可达数秒；
	// 只读取末尾窗口可以从文件尾部反向定位，保证增量轮询维持在毫秒级。
	incrementalLogTail = 2000
)

type GetPodLogsLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

func NewGetPodLogsLogic(ctx context.Context, svcCtx *svc.ServiceContext) *GetPodLogsLogic {
	return &GetPodLogsLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// GetPodLogs 查询容器日志快照，并支持基于游标的增量追加。
// 首次传 tail，后续把上一次返回的 nextCursor 原样作为 cursor 传回即可。
func (l *GetPodLogsLogic) GetPodLogs(in *podengine.GetPodLogsReq) (*podengine.GetPodLogsRes, error) {
	if err := in.Validate(); err != nil {
		return nil, err
	}
	dockerClient, ok := l.svcCtx.GetDockerClient(in.Node)
	if !ok {
		return nil, errx.NewErrorByPbCode(extproto.Code__1_00_RECORD_NOT_EXIST, "node: "+in.Node)
	}

	cursor, err := decodeLogCursor(in.Cursor)
	if err != nil {
		return nil, errx.NewErrorByPbCode(extproto.Code__1_00_PARAM_INVALID, "非法的日志游标")
	}

	containerInfo, err := dockerClient.ContainerInspect(l.ctx, in.Id)
	if err != nil {
		if errdefs.IsNotFound(err) {
			return nil, errx.NewErrorByPbCode(extproto.Code__1_00_RECORD_NOT_EXIST, "container: %s 不存在", in.Id)
		}
		return nil, errx.NewErrorByPbCodeWrap(extproto.Code__1_00_THIRD_PARTY, err, "failed to inspect container")
	}

	options := container.LogsOptions{
		Timestamps: true,
		Tail:       "200",
	}
	switch in.Stream {
	case podengine.LogStreamPb_LOG_STREAM_ALL:
		options.ShowStdout = true
		options.ShowStderr = true
	case podengine.LogStreamPb_LOG_STREAM_STDOUT:
		options.ShowStdout = true
	case podengine.LogStreamPb_LOG_STREAM_STDERR:
		options.ShowStderr = true
	default:
		return nil, errx.NewErrorByPbCode(extproto.Code__1_00_PARAM_INVALID, "不支持的日志来源: %d", in.Stream)
	}

	incremental := cursor.Timestamp != ""
	if incremental {
		// since 为包含边界，游标所属日志会再次返回，由 filterLogEntriesAfter 过滤掉。
		options.Since = cursor.Timestamp
		options.Tail = strconv.Itoa(incrementalLogTail)
	} else if in.Tail > 0 {
		options.Tail = strconv.Itoa(int(in.Tail))
	}

	reader, err := dockerClient.ContainerLogs(l.ctx, in.Id, options)
	if err != nil {
		if errdefs.IsNotFound(err) {
			return nil, errx.NewErrorByPbCode(extproto.Code__1_00_RECORD_NOT_EXIST, "container: %s 不存在", in.Id)
		}
		return nil, errx.NewErrorByPbCodeWrap(extproto.Code__1_00_THIRD_PARTY, err, "failed to get container logs")
	}
	defer reader.Close()

	var entries []*podengine.LogEntryPb
	truncated := false
	if containerInfo.Config != nil && containerInfo.Config.Tty {
		// TTY 容器没有多路复用帧，只能按行解析；保留最后 4 MiB。
		buffer := newTailBuffer(maxPodLogBytes)
		_, err = io.Copy(buffer, reader)
		if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) {
			return nil, errx.NewErrorByPbCodeWrap(extproto.Code__1_00_THIRD_PARTY, err, "failed to read container logs")
		}
		text := buffer.String()
		if buffer.Truncated() {
			// 丢弃被截断的首个不完整行。
			if index := strings.IndexByte(text, '\n'); index >= 0 {
				text = text[index+1:]
			}
		}
		entries = parseLogEntries(text)
		truncated = buffer.Truncated()
	} else {
		// 非 TTY 使用 Docker 多路复用帧，逐帧解析可以正确区分无换行的连续日志。
		entries, truncated, err = readFramedLogEntries(reader)
		if err != nil {
			return nil, errx.NewErrorByPbCodeWrap(extproto.Code__1_00_THIRD_PARTY, err, "failed to read container logs")
		}
	}

	entries = filterLogEntriesAfter(entries, cursor)
	nextCursor := in.Cursor
	if len(entries) > 0 {
		nextCursor = encodeLogCursor(logCursor{
			Timestamp: entries[len(entries)-1].Timestamp,
			Checksum:  logLineChecksum(entries[len(entries)-1].Line),
		})
	}
	return &podengine.GetPodLogsRes{
		Entries:    entries,
		NextCursor: nextCursor,
		Truncated:  truncated,
	}, nil
}

// readFramedLogEntries 解析 Docker 非 TTY 日志的多路复用帧。
// 每个帧载荷对应一条日志消息，即使消息内部没有换行也能正确切分。
func readFramedLogEntries(reader io.Reader) ([]*podengine.LogEntryPb, bool, error) {
	entries := make([]*podengine.LogEntryPb, 0, 256)
	start := 0
	total := 0
	truncated := false
	header := make([]byte, 8)
	for {
		if _, err := io.ReadFull(reader, header); err != nil {
			if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
				break
			}
			return nil, false, err
		}
		size := binary.BigEndian.Uint32(header[4:])
		if size == 0 {
			continue
		}
		if size > maxLogFrameBytes {
			return nil, false, fmt.Errorf("log frame too large: %d bytes", size)
		}
		payload := make([]byte, size)
		if _, err := io.ReadFull(reader, payload); err != nil {
			if errors.Is(err, io.ErrUnexpectedEOF) {
				break
			}
			return nil, false, err
		}

		timestamp, content, ok := splitLogTimestamp(string(payload))
		if ok {
			content = trimLogLineEnding(content)
			if len(content) > maxPodLogBytes {
				content = content[len(content)-maxPodLogBytes:]
				truncated = true
			}
			entries = append(entries, &podengine.LogEntryPb{Timestamp: timestamp, Line: content})
			total += len(content)
		} else if len(entries) > 0 {
			entries[len(entries)-1].Line += "\n" + string(payload)
			total += len(payload) + 1
		}

		for total > maxPodLogBytes && start < len(entries)-1 {
			total -= len(entries[start].Line)
			start++
			truncated = true
		}
	}
	return entries[start:], truncated, nil
}

// parseLogEntries 将带时间戳前缀的日志文本拆成结构化条目。
// Docker 的时间戳只加在消息首行，后续行作为同一日志的续行处理。
func parseLogEntries(text string) []*podengine.LogEntryPb {
	text = strings.TrimSuffix(text, "\n")
	if text == "" {
		return nil
	}
	lines := strings.Split(text, "\n")
	entries := make([]*podengine.LogEntryPb, 0, len(lines))
	for _, line := range lines {
		timestamp, content, ok := splitLogTimestamp(line)
		if ok {
			entries = append(entries, &podengine.LogEntryPb{
				Timestamp: timestamp,
				Line:      trimLogLineEnding(content),
			})
			continue
		}
		if len(entries) == 0 {
			// 截断后的首个半行，直接丢弃。
			continue
		}
		entries[len(entries)-1].Line += "\n" + line
	}
	return entries
}

// trimLogLineEnding 去掉单条日志末尾的一个换行符，避免前端按行拼接时产生空行。
func trimLogLineEnding(line string) string {
	line = strings.TrimSuffix(line, "\n")
	return strings.TrimSuffix(line, "\r")
}

// splitLogTimestamp 拆分 "2026-01-01T00:00:00.123456789Z message" 形式的首行。
func splitLogTimestamp(line string) (string, string, bool) {
	timestamp, content, found := strings.Cut(line, " ")
	if _, err := time.Parse(time.RFC3339Nano, timestamp); err != nil {
		return "", "", false
	}
	if !found {
		return timestamp, "", true
	}
	return timestamp, content, true
}

// logCursor 是增量拉取时定位最后一条已读日志的内部结构。
type logCursor struct {
	Timestamp string
	Checksum  string
}

// encodeLogCursor 将游标编码为对客户端不透明的字符串。
func encodeLogCursor(cursor logCursor) string {
	return dbx.EncodeCursor(cursor.Timestamp + "\n" + cursor.Checksum)
}

// decodeLogCursor 解析客户端回传的游标；空串表示首次拉取。
func decodeLogCursor(value string) (logCursor, error) {
	payload, err := dbx.DecodeCursor(value)
	if err != nil {
		return logCursor{}, err
	}
	if payload == "" {
		return logCursor{}, nil
	}
	timestamp, checksum, found := strings.Cut(payload, "\n")
	if !found || checksum == "" {
		return logCursor{}, fmt.Errorf("invalid cursor payload")
	}
	if _, err := time.Parse(time.RFC3339Nano, timestamp); err != nil {
		return logCursor{}, err
	}
	return logCursor{Timestamp: timestamp, Checksum: checksum}, nil
}

// filterLogEntriesAfter 丢弃游标及其之前的日志。
// since 查询是包含边界的，因此需要先定位游标，再返回其后内容。
func filterLogEntriesAfter(entries []*podengine.LogEntryPb, cursor logCursor) []*podengine.LogEntryPb {
	if cursor.Timestamp == "" {
		return entries
	}
	for index, entry := range entries {
		if entry.Timestamp == cursor.Timestamp && logLineChecksum(entry.Line) == cursor.Checksum {
			return entries[index+1:]
		}
	}

	// 游标已滑出保留窗口时，退化为按时间比较，避免重复返回窗口内旧日志。
	cursorTime, err := time.Parse(time.RFC3339Nano, cursor.Timestamp)
	if err != nil {
		return entries
	}
	filtered := entries[:0]
	for _, entry := range entries {
		entryTime, err := time.Parse(time.RFC3339Nano, entry.Timestamp)
		if err == nil && entryTime.After(cursorTime) {
			filtered = append(filtered, entry)
		}
	}
	return filtered
}

// logLineChecksum 用于同一时间戳下判断是否为同一条日志。
func logLineChecksum(line string) string {
	hash := fnv.New64a()
	_, _ = hash.Write([]byte(line))
	return strconv.FormatUint(hash.Sum64(), 16)
}

// tailBuffer 只保留写入内容末尾 max 字节，避免大日志占用过多内存。
type tailBuffer struct {
	data      []byte
	max       int
	truncated bool
}

func newTailBuffer(max int) *tailBuffer {
	return &tailBuffer{max: max}
}

func (b *tailBuffer) Write(p []byte) (int, error) {
	b.data = append(b.data, p...)
	if len(b.data) > b.max {
		copy(b.data, b.data[len(b.data)-b.max:])
		b.data = b.data[:b.max]
		b.truncated = true
	}
	return len(p), nil
}

func (b *tailBuffer) String() string {
	return string(b.data)
}

func (b *tailBuffer) Truncated() bool {
	return b.truncated
}
