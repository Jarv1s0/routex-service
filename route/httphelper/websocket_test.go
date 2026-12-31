package httphelper

import (
	"bufio"
	"encoding/binary"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func buildMaskedClientFrame(opcode byte, payload []byte) []byte {
	mask := [4]byte{0x12, 0x34, 0x56, 0x78}
	frame := []byte{0x80 | opcode}
	switch {
	case len(payload) <= 125:
		frame = append(frame, 0x80|byte(len(payload)))
	default:
		frame = append(frame, 0x80|126, byte(len(payload)>>8), byte(len(payload)))
	}
	frame = append(frame, mask[:]...)
	for i, b := range payload {
		frame = append(frame, b^mask[i%4])
	}
	return frame
}

func readServerFrame(r io.Reader) (byte, []byte, error) {
	var header [2]byte
	if _, err := io.ReadFull(r, header[:]); err != nil {
		return 0, nil, err
	}
	opcode := header[0] & 0x0f
	payloadLen := uint64(header[1] & 0x7f)
	if payloadLen == 126 {
		var buf [2]byte
		if _, err := io.ReadFull(r, buf[:]); err != nil {
			return 0, nil, err
		}
		payloadLen = uint64(binary.BigEndian.Uint16(buf[:]))
	}
	payload := make([]byte, payloadLen)
	if _, err := io.ReadFull(r, payload); err != nil {
		return 0, nil, err
	}
	return opcode, payload, nil
}

func TestServeWebSocketEventsHandlesPipelinedClientFrames(t *testing.T) {
	events := make(chan map[string]string, 2)
	events <- map[string]string{"type": "ready"}

	unsubscribed := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ServeWebSocketEvents(w, r, events, func() {
			close(unsubscribed)
		})
	}))
	defer srv.Close()

	conn, err := net.DialTimeout("tcp", srv.Listener.Addr().String(), 2*time.Second)
	if err != nil {
		t.Fatalf("dial failed: %v", err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(3 * time.Second))

	// Send upgrade request immediately followed by a masked ping frame in the same write
	// to verify rw.Reader preserves buffered bytes after Hijack.
	upgradeReq := strings.Join([]string{
		"GET /events HTTP/1.1",
		"Host: localhost",
		"Upgrade: websocket",
		"Connection: Upgrade",
		"Sec-WebSocket-Version: 13",
		"Sec-WebSocket-Key: dGhlIHNhbXBsZSBub25jZQ==",
		"",
		"",
	}, "\r\n")
	pipelined := append([]byte(upgradeReq), buildMaskedClientFrame(WebSocketOpPing, []byte("hi"))...)
	if _, err := conn.Write(pipelined); err != nil {
		t.Fatalf("write upgrade+ping failed: %v", err)
	}

	reader := bufio.NewReader(conn)
	statusLine, err := reader.ReadString('\n')
	if err != nil || !strings.Contains(statusLine, "101 Switching Protocols") {
		t.Fatalf("unexpected status line: %q, err=%v", statusLine, err)
	}
	for {
		line, err := reader.ReadString('\n')
		if err != nil {
			t.Fatalf("read header failed: %v", err)
		}
		if line == "\r\n" {
			break
		}
	}

	gotPong := false
	gotText := false
	for !gotPong || !gotText {
		op, payload, err := readServerFrame(reader)
		if err != nil {
			t.Fatalf("readServerFrame failed: %v", err)
		}
		switch op {
		case WebSocketOpPong:
			if string(payload) != "hi" {
				t.Fatalf("unexpected pong payload: %q", string(payload))
			}
			gotPong = true
		case WebSocketOpText:
			if !strings.Contains(string(payload), `"ready"`) {
				t.Fatalf("unexpected event payload: %q", string(payload))
			}
			gotText = true
		}
	}

	if _, err := conn.Write(buildMaskedClientFrame(WebSocketOpClose, nil)); err != nil {
		t.Fatalf("write close frame failed: %v", err)
	}

	select {
	case <-unsubscribed:
	case <-time.After(2 * time.Second):
		t.Fatal("expected unsubscribe to be called on close")
	}
}
