package orchestrator

import (
	"bufio"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"net/http"
	"testing"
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
