package orchestrator

import (
	"bufio"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"
)

type pipeResponseWriter struct {
	header http.Header
	conn   net.Conn
	rw     *bufio.ReadWriter
}

func (w *pipeResponseWriter) Header() http.Header {
	return w.header
}

func (w *pipeResponseWriter) Write(payload []byte) (int, error) {
	return w.rw.Write(payload)
}

func (w *pipeResponseWriter) WriteHeader(status int) {
	_, _ = fmt.Fprintf(w.rw, "HTTP/1.1 %d Status\r\nContent-Length: 0\r\n\r\n", status)
	_ = w.rw.Flush()
}

func (w *pipeResponseWriter) Flush() {
	_ = w.rw.Flush()
}

func (w *pipeResponseWriter) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	return w.conn, w.rw, nil
}

func websocketPipe(t *testing.T, handler http.Handler) (*bufio.Reader, net.Conn, func()) {
	t.Helper()
	serverConn, clientConn := net.Pipe()
	serverReader := bufio.NewReader(serverConn)
	rw := bufio.NewReadWriter(serverReader, bufio.NewWriter(serverConn))
	writer := &pipeResponseWriter{
		header: http.Header{},
		conn:   serverConn,
		rw:     rw,
	}
	ready := make(chan struct{})
	errCh := make(chan error, 2)
	go func() {
		req, err := http.ReadRequest(serverReader)
		if err != nil {
			errCh <- err
			close(ready)
			return
		}
		close(ready)
		handler.ServeHTTP(writer, req)
	}()

	request := "GET /ws/terminal HTTP/1.1\r\nHost: localhost\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Key: dGhlIHNhbXBsZSBub25jZQ==\r\nSec-WebSocket-Version: 13\r\n\r\n"
	go func() {
		if _, err := clientConn.Write([]byte(request)); err != nil {
			errCh <- err
		}
	}()
	select {
	case <-ready:
	case err := <-errCh:
		_ = serverConn.Close()
		_ = clientConn.Close()
		t.Fatalf("read handshake request: %v", err)
	}

	reader := bufio.NewReader(clientConn)
	response, err := http.ReadResponse(reader, nil)
	if err != nil {
		_ = serverConn.Close()
		_ = clientConn.Close()
		t.Fatalf("read handshake response: %v", err)
	}
	if response.StatusCode != http.StatusSwitchingProtocols {
		_ = serverConn.Close()
		_ = clientConn.Close()
		t.Fatalf("expected 101, got %d", response.StatusCode)
	}
	return reader, clientConn, func() {
		_ = serverConn.Close()
		_ = clientConn.Close()
	}
}

func writeMaskedFrame(t *testing.T, conn net.Conn, opcode byte, payload []byte) {
	t.Helper()
	header := []byte{0x80 | opcode}
	switch {
	case len(payload) < 126:
		header = append(header, 0x80|byte(len(payload)))
	case len(payload) <= 0xffff:
		header = append(header, 0x80|126, byte(len(payload)>>8), byte(len(payload)))
	default:
		header = append(header, 0x80|127)
		var size [8]byte
		binary.BigEndian.PutUint64(size[:], uint64(len(payload)))
		header = append(header, size[:]...)
	}
	mask := [4]byte{0x11, 0x22, 0x33, 0x44}
	header = append(header, mask[:]...)
	masked := append([]byte(nil), payload...)
	for i := range masked {
		masked[i] ^= mask[i%4]
	}
	frame := append(header, masked...)
	if _, err := conn.Write(frame); err != nil {
		t.Fatalf("write frame: %v", err)
	}
}

func readFrame(t *testing.T, reader *bufio.Reader) (byte, []byte) {
	t.Helper()
	var header [2]byte
	if _, err := io.ReadFull(reader, header[:]); err != nil {
		t.Fatalf("read frame header: %v", err)
	}
	length := int(header[1] & 0x7f)
	payload := make([]byte, length)
	if _, err := io.ReadFull(reader, payload); err != nil {
		t.Fatalf("read frame payload: %v", err)
	}
	return header[0] & 0x0f, payload
}

func TestWebSocketRejectsInvalidToken(t *testing.T) {
	service := testService(nil)
	reader, conn, closePipe := websocketPipe(t, service.Handler())
	defer closePipe()
	auth := `{"type":"auth","token":"bad-token"}`
	writeMaskedFrame(t, conn, 1, []byte(auth))
	opcode, payload := readFrame(t, reader)
	if opcode != 8 {
		t.Fatalf("expected close frame, got opcode %d", opcode)
	}
	if len(payload) < 2 || binary.BigEndian.Uint16(payload[:2]) != 4001 {
		t.Fatalf("expected close code 4001, got %x", payload)
	}
}

func TestWebSocketRejectsUnknownLabSession(t *testing.T) {
	service := testService(nil)
	reader, conn, closePipe := websocketPipe(t, service.Handler())
	defer closePipe()
	auth := `{"type":"auth","token":"{\"kind\":\"lab\",\"session_id\":\"missing\",\"token\":\"local-dev-super-secret\"}"}`
	writeMaskedFrame(t, conn, 1, []byte(auth))
	opcode, payload := readFrame(t, reader)
	if opcode != 8 {
		t.Fatalf("expected close frame, got opcode %d", opcode)
	}
	if len(payload) < 2 || binary.BigEndian.Uint16(payload[:2]) != 4003 {
		t.Fatalf("expected close code 4003, got %x", payload)
	}
}

func TestResolveTerminalTargetDemoByLabels(t *testing.T) {
	inspect := `{
		"Id":"f3a51f2d0e48",
		"Name":"/labops-demo-11105979f2a7",
		"Created":"2026-12-01T02:06:00Z",
		"State":{"Running":true,"Status":"running"},
		"Config":{"Image":"labops-centos:latest","Labels":{"com.labops.user_id":"local-developer","com.labops.demo_id":"chapter-chapter-2"}},
		"NetworkSettings":{"IPAddress":"172.18.0.6","Networks":{"labops-net":{"IPAddress":"172.18.0.6"}}}
	}`
	service := testService(func(args ...string) (string, string, error) {
		joined := strings.Join(args, " ")
		if args[0] == "ps" {
			if strings.Contains(joined, "labops-demo") {
				return "labops-demo-11105979f2a7", "", nil
			}
			return "", "", nil
		}
		if args[0] == "container" && args[1] == "inspect" {
			if args[len(args)-1] == "labops-demo-11105979f2a7" {
				return inspect, "", nil
			}
			return "", "No such container", errors.New("exit status 1")
		}
		return "", "", nil
	})

	info, tmuxSession, code, reason := service.resolveTerminalTarget("demo", "", "chapter-chapter-2", "local-developer")
	if code != 0 {
		t.Fatalf("expected demo resolution to succeed, got code %d (%s)", code, reason)
	}
	if info.Name != "labops-demo-11105979f2a7" {
		t.Fatalf("expected container labops-demo-11105979f2a7, got %q", info.Name)
	}
	if tmuxSession != "demo" {
		t.Fatalf("expected tmux session demo, got %q", tmuxSession)
	}

	_, _, emptyCode, _ := service.resolveTerminalTarget("demo", "", "", "local-developer")
	if emptyCode != 4003 {
		t.Fatalf("expected empty demo_id to return 4003, got %d", emptyCode)
	}
}

func TestParseTerminalClaimsSiblingFields(t *testing.T) {
	claims, err := parseTerminalClaims([]byte(`{"type":"auth","token":"local-dev-super-secret","kind":"demo","demo_id":"chapter-chapter-2","user_id":"local-developer"}`))
	if err != nil {
		t.Fatalf("parseTerminalClaims: %v", err)
	}
	if claims["token"] != "local-dev-super-secret" || claims["kind"] != "demo" || claims["demo_id"] != "chapter-chapter-2" {
		t.Fatalf("unexpected claims: %#v", claims)
	}
}

func TestParseTerminalClaimsStringifiedFrontendToken(t *testing.T) {
	payload := []byte(`{"type":"auth","token":"{\"token\":\"local-dev-super-secret\",\"session_id\":\"abc123\",\"kind\":\"lab\"}"}`)
	claims, err := parseTerminalClaims(payload)
	if err != nil {
		t.Fatalf("parseTerminalClaims: %v", err)
	}
	if claims["token"] != "local-dev-super-secret" || claims["session_id"] != "abc123" || claims["kind"] != "lab" {
		t.Fatalf("unexpected claims: %#v", claims)
	}
}

func TestBuildAttachScriptUsesStudentTmuxSession(t *testing.T) {
	script := buildAttachScript("/tmp/.labops_attach_test.pid", "lab")
	for _, fragment := range []string{
		"sudo -H -u student bash -c '",
		"echo $$ > /tmp/.labops_attach_test.pid",
		"tmux has-session -t lab",
		"tmux new-session -d -s lab",
		"exec tmux attach-session -t lab",
	} {
		if !strings.Contains(script, fragment) {
			t.Fatalf("attach script missing %q: %s", fragment, script)
		}
	}
}

func TestResolveTerminalTargetRejectsStoppedLab(t *testing.T) {
	inspect := `{
		"Id":"f3a51f2d0e49",
		"Name":"/labops-lab-11105979f2a7",
		"Created":"2026-12-01T02:06:00Z",
		"State":{"Running":false,"Status":"exited"},
		"Config":{"Image":"labops-centos:latest","Labels":{}},
		"NetworkSettings":{"IPAddress":"","Networks":{}}
	}`
	service := testService(func(args ...string) (string, string, error) {
		if args[0] == "container" && args[1] == "inspect" {
			return inspect, "", nil
		}
		return "", "", nil
	})
	service.putSession(LabSession{SessionID: "abc123", ContainerName: "labops-lab-11105979f2a7"})

	_, _, code, reason := service.resolveTerminalTarget("lab", "abc123", "", "")
	if code != 4009 {
		t.Fatalf("expected close code 4009, got %d (%s)", code, reason)
	}
}

func TestIsWebSocketTimeout(t *testing.T) {
	serverConn, clientConn := net.Pipe()
	defer serverConn.Close()
	defer clientConn.Close()
	_ = serverConn.SetReadDeadline(time.Now().Add(-time.Second))
	_, err := serverConn.Read(make([]byte, 1))
	if err == nil {
		t.Fatal("expected read deadline error")
	}
	if !isWebSocketTimeout(err) {
		t.Fatalf("expected timeout error, got %T: %v", err, err)
	}
	if isWebSocketTimeout(errors.New("plain error")) {
		t.Fatal("plain error should not be reported as a timeout")
	}
}

func TestWebSocketWriteAfterCloseIsDropped(t *testing.T) {
	serverConn, clientConn := net.Pipe()
	defer serverConn.Close()
	defer clientConn.Close()
	ws := &wsConn{conn: serverConn, reader: bufio.NewReader(serverConn)}

	closeRead := make(chan struct{})
	go func() {
		defer close(closeRead)
		_ = clientConn.SetReadDeadline(time.Now().Add(time.Second))
		_, _ = clientConn.Read(make([]byte, 4))
	}()
	ws.closeWithCode(1000, "")
	<-closeRead

	if err := ws.writeFrame(2, []byte("late frame")); err == nil {
		t.Fatal("writeFrame after close should fail")
	}
	_ = clientConn.SetReadDeadline(time.Now().Add(100 * time.Millisecond))
	if _, err := clientConn.Read(make([]byte, 1)); err == nil {
		t.Fatal("unexpected frame received after close")
	}
}

func TestDemoAttachmentRefCounting(t *testing.T) {
	service := testService(nil)
	service.acquireDemoAttachment("labops-demo-1")
	service.acquireDemoAttachment("labops-demo-1")
	if rem := service.releaseDemoAttachment("labops-demo-1"); rem != 1 {
		t.Fatalf("expected 1 remaining attachment, got %d", rem)
	}
	if rem := service.releaseDemoAttachment("labops-demo-1"); rem != 0 {
		t.Fatalf("expected 0 remaining attachments, got %d", rem)
	}
}
