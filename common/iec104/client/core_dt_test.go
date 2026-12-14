package client

import (
	"context"
	"io"
	"net"
	"testing"
	"time"

	"zero-service/common/iec104/server"

	"github.com/wendy512/go-iecp5/asdu"
)

// noopCommandHandler 用于测试桩服务端，所有请求直接成功返回。
type noopCommandHandler struct{}

func (noopCommandHandler) OnInterrogation(asdu.Connect, *asdu.ASDU, asdu.QualifierOfInterrogation) error {
	return nil
}

func (noopCommandHandler) OnCounterInterrogation(asdu.Connect, *asdu.ASDU, asdu.QualifierCountCall) error {
	return nil
}

func (noopCommandHandler) OnRead(asdu.Connect, *asdu.ASDU, asdu.InfoObjAddr) error { return nil }

func (noopCommandHandler) OnClockSync(asdu.Connect, *asdu.ASDU, time.Time) error { return nil }

func (noopCommandHandler) OnResetProcess(asdu.Connect, *asdu.ASDU, asdu.QualifierOfResetProcessCmd) error {
	return nil
}

func (noopCommandHandler) OnDelayAcquisition(asdu.Connect, *asdu.ASDU, uint16) error { return nil }

func (noopCommandHandler) OnTestCommand(asdu.Connect, *asdu.ASDU) error { return nil }

func (noopCommandHandler) OnASDU(asdu.Connect, *asdu.ASDU) error { return nil }

func freeTCPPort(t *testing.T) int {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port
}

func waitFor(t *testing.T, timeout time.Duration, cond func() bool, msg string) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatal(msg)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// TestDataTransferGate 验证 running 仅在收到 START_DT_CONFIRM 后为真，且断链后回落。
func TestDataTransferGate(t *testing.T) {
	port := freeTCPPort(t)
	srv := server.NewServer(server.ServerConfig{Host: "127.0.0.1", Port: port, LogEnable: false}, noopCommandHandler{})
	go srv.Start()
	defer srv.Stop()
	time.Sleep(200 * time.Millisecond)

	cli, err := NewClient(ClientConfig{
		Host:              "127.0.0.1",
		Port:              port,
		Station:           "test",
		LinkKey:           "test-link",
		AutoConnect:       true,
		ReconnectInterval: 200 * time.Millisecond,
		LogEnable:         false,
	})
	if err != nil {
		t.Fatalf("new client: %v", err)
	}
	if err := cli.Connect(); err != nil {
		t.Fatalf("connect: %v", err)
	}
	defer cli.Close()

	if cli.IsRunning() {
		t.Fatal("running must be false before START_DT_CONFIRM")
	}
	waitFor(t, 5*time.Second, cli.IsRunning, "running did not become true after START_DT_CONFIRM")

	if err := cli.SendInterrogationCmd(1); err != nil {
		t.Fatalf("interrogation after DT active: %v", err)
	}

	srv.Stop()
	waitFor(t, 8*time.Second, func() bool { return !cli.IsConnected() }, "client still connected after server stop")
	if cli.IsRunning() {
		t.Fatal("running must fall back to false after disconnect")
	}
	// 连接丢失回调晚于连接状态翻转，需等待内部标记复位
	waitFor(t, 3*time.Second, func() bool { return !cli.running.Load() }, "running flag did not reset after connection lost")
	if err := cli.SendInterrogationCmd(1); err != NotConnected {
		t.Fatalf("want NotConnected after disconnect, got %v", err)
	}

	// 发送阶段失败时必须释放 ACK 占位，否则同一点位下次下发会被误判为重复命令（100142）。
	if _, err := cli.SendSingleCmd(context.Background(), 1, asdu.InfoObjAddr(1001), true, false, WithAck()); err != NotConnected {
		t.Fatalf("want NotConnected for single command after disconnect, got %v", err)
	}
	if cli.cmdReplyPool.Has(CommandKey(1, int(asdu.C_SC_NA_1), 1001)) {
		t.Fatal("pending command must be released after send failure")
	}
}

// TestDataTransferNotStarted 验证 TCP 已连接但未收到 START_DT_CONFIRM 时返回可重试错误。
func TestDataTransferNotStarted(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer l.Close()
	// 桩服务端只接受连接并丢弃报文，不回 START_DT_CONFIRM
	go func() {
		for {
			conn, err := l.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				_, _ = io.Copy(io.Discard, c)
			}(conn)
		}
	}()

	cli, err := NewClient(ClientConfig{
		Host:              "127.0.0.1",
		Port:              l.Addr().(*net.TCPAddr).Port,
		Station:           "test",
		LinkKey:           "test-link2",
		AutoConnect:       false,
		ReconnectInterval: 200 * time.Millisecond,
		LogEnable:         false,
	})
	if err != nil {
		t.Fatalf("new client: %v", err)
	}
	if err := cli.Connect(); err != nil {
		t.Fatalf("connect: %v", err)
	}
	defer cli.Close()

	waitFor(t, 3*time.Second, cli.IsConnected, "client did not connect")
	if cli.IsRunning() {
		t.Fatal("running must stay false without START_DT_CONFIRM")
	}
	if err := cli.SendInterrogationCmd(1); err != NotStarted {
		t.Fatalf("want NotStarted, got %v", err)
	}
}
