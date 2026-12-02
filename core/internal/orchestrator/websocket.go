package orchestrator

import (
	"bufio"
	"crypto/rand"
	"crypto/sha1"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

const websocketGUID = "258EAFA5-E914-47DA-95CA-C5AB0DC85B11"

type wsConn struct {
	conn interface {
		io.Reader
		io.Writer
		Close() error
		SetReadDeadline(time.Time) error
		SetWriteDeadline(time.Time) error
	}
	reader  *bufio.Reader
	writeMu sync.Mutex
	closed  bool
}

func upgradeWebSocket(w http.ResponseWriter, r *http.Request) (*wsConn, error) {
	if !strings.EqualFold(r.Header.Get("Upgrade"), "websocket") {
		return nil, fmt.Errorf("missing Upgrade: websocket header")
	}
	connection := strings.ToLower(r.Header.Get("Connection"))
	if !strings.Contains(connection, "upgrade") {
		return nil, fmt.Errorf("missing Connection: Upgrade header")
	}
	key := strings.TrimSpace(r.Header.Get("Sec-WebSocket-Key"))
	if key == "" {
		return nil, fmt.Errorf("missing Sec-WebSocket-Key header")
	}
	if version := r.Header.Get("Sec-WebSocket-Version"); version != "" && version != "13" {
		return nil, fmt.Errorf("unsupported Sec-WebSocket-Version %s", version)
	}
	hijacker, ok := w.(http.Hijacker)
	if !ok {
		return nil, fmt.Errorf("server does not support hijacking")
	}
	conn, rw, err := hijacker.Hijack()
	if err != nil {
		return nil, err
	}
	sum := sha1.Sum([]byte(key + websocketGUID))
	accept := base64.StdEncoding.EncodeToString(sum[:])
	var response strings.Builder
	response.WriteString("HTTP/1.1 101 Switching Protocols\r\n")
	response.WriteString("Upgrade: websocket\r\n")
	response.WriteString("Connection: Upgrade\r\n")
	response.WriteString("Sec-WebSocket-Accept: " + accept + "\r\n")
	response.WriteString("\r\n")
	if _, err := io.WriteString(rw, response.String()); err != nil {
		_ = conn.Close()
		return nil, err
	}
	if err := rw.Flush(); err != nil {
		_ = conn.Close()
		return nil, err
	}
	return &wsConn{conn: conn, reader: rw.Reader}, nil
}

func (c *wsConn) readFrame() (byte, []byte, error) {
	var header [2]byte
	if _, err := io.ReadFull(c.reader, header[:]); err != nil {
		return 0, nil, err
	}
	opcode := header[0] & 0x0f
	masked := header[1]&0x80 != 0
	length := int(header[1] & 0x7f)
	switch length {
	case 126:
		var buf [2]byte
		if _, err := io.ReadFull(c.reader, buf[:]); err != nil {
			return 0, nil, err
		}
		length = int(binary.BigEndian.Uint16(buf[:]))
	case 127:
		var buf [8]byte
		if _, err := io.ReadFull(c.reader, buf[:]); err != nil {
			return 0, nil, err
		}
		value := binary.BigEndian.Uint64(buf[:])
		if value > 32<<20 {
			return 0, nil, fmt.Errorf("websocket frame too large")
		}
		length = int(value)
	}
	if length > 32<<20 {
		return 0, nil, fmt.Errorf("websocket frame too large")
	}
	var mask [4]byte
	if masked {
		if _, err := io.ReadFull(c.reader, mask[:]); err != nil {
			return 0, nil, err
		}
	}
	payload := make([]byte, length)
	if _, err := io.ReadFull(c.reader, payload); err != nil {
		return 0, nil, err
	}
	if masked {
		for i := range payload {
			payload[i] ^= mask[i%4]
		}
	}
	return opcode, payload, nil
}

func (c *wsConn) writeFrame(opcode byte, payload []byte) error {
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	return c.writeFrameLocked(opcode, payload)
}

func (c *wsConn) writeFrameLocked(opcode byte, payload []byte) error {
	if c.closed {
		return fmt.Errorf("websocket closed")
	}
	_ = c.conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
	var header []byte
	switch {
	case len(payload) < 126:
		header = []byte{0x80 | opcode, byte(len(payload))}
	case len(payload) <= 0xffff:
		header = make([]byte, 4)
		header[0] = 0x80 | opcode
		header[1] = 126
		binary.BigEndian.PutUint16(header[2:], uint16(len(payload)))
	default:
		header = make([]byte, 10)
		header[0] = 0x80 | opcode
		header[1] = 127
		binary.BigEndian.PutUint64(header[2:], uint64(len(payload)))
	}
	if _, err := c.conn.Write(header); err != nil {
		return err
	}
	if len(payload) > 0 {
		if _, err := c.conn.Write(payload); err != nil {
			return err
		}
	}
	return nil
}

func (c *wsConn) closeWithCode(code int, reason string) {
	payload := make([]byte, 2+len(reason))
	binary.BigEndian.PutUint16(payload, uint16(code))
	copy(payload[2:], reason)
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	if c.closed {
		return
	}
	_ = c.writeFrameLocked(8, payload)
	c.closed = true
}

func isWebSocketTimeout(err error) bool {
	var netErr net.Error
	return errors.As(err, &netErr) && netErr.Timeout()
}

func (s *Service) handleTerminal(w http.ResponseWriter, r *http.Request) {
	ws, err := upgradeWebSocket(w, r)
	if err != nil {
		writeDetail(w, http.StatusBadRequest, err.Error())
		return
	}
	defer ws.conn.Close()

	_ = ws.conn.SetReadDeadline(time.Now().Add(10 * time.Second))
	opcode, payload, err := ws.readFrame()
	if err != nil || (opcode != 1 && opcode != 2) {
		ws.closeWithCode(4001, "auth required")
		return
	}
	claims, err := parseTerminalClaims(payload)
	if err != nil || !s.cfg.AllowedSecrets[fmt.Sprint(claims["token"])] {
		ws.closeWithCode(4001, "invalid token")
		return
	}

	kind := strings.ToLower(fmt.Sprint(claims["kind"]))
	sessionID := fmt.Sprint(claims["session_id"])
	demoID := fmt.Sprint(claims["demo_id"])
	userID := fmt.Sprint(claims["user_id"])
	if kind == "<nil>" {
		kind = ""
	}
	if sessionID == "<nil>" {
		sessionID = ""
	}
	if demoID == "<nil>" {
		demoID = ""
	}
	if userID == "<nil>" {
		userID = ""
	}

	info, tmuxSession, closeCode, closeReason := s.resolveTerminalTarget(kind, sessionID, demoID, userID)
	if closeCode != 0 {
		log.Printf("[ws/terminal] rejected attach (kind=%q, session_id=%q, demo_id=%q, code=%d): %s", kind, sessionID, demoID, closeCode, closeReason)
		ws.closeWithCode(closeCode, closeReason)
		return
	}

	pidBytes := make([]byte, 8)
	_, _ = rand.Read(pidBytes)
	pidfile := "/tmp/.labops_attach_" + hex.EncodeToString(pidBytes) + ".pid"
	attachScript := buildAttachScript(pidfile, tmuxSession)
	cmd, stdin, stdout, resizePTY, closePTY, err := s.startAttach(info.Name, attachScript)
	if err != nil {
		log.Printf("[ws/terminal] startAttach failed (container=%q): %v", info.Name, err)
		ws.closeWithCode(1011, "failed to start terminal")
		return
	}
	var releaseAttachment func() int
	if kind == "demo" {
		s.acquireDemoAttachment(info.Name)
		var releaseOnce sync.Once
		remaining := 1
		releaseAttachment = func() int {
			releaseOnce.Do(func() {
				remaining = s.releaseDemoAttachment(info.Name)
			})
			return remaining
		}
		defer releaseAttachment()
	}
	waitDone := make(chan struct{})
	go func() {
		_ = cmd.Wait()
		close(waitDone)
	}()
	defer func() {
		s.killAttachClient(info.Name, pidfile)
		_ = stdin.Close()
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
		}
		select {
		case <-waitDone:
		case <-time.After(2 * time.Second):
		}
		if closePTY != nil {
			closePTY()
		} else {
			_ = stdout.Close()
		}
	}()

	ended := make(chan struct{})
	stopOutput := make(chan struct{})
	var closeOnce sync.Once
	closeWS := func(code int, reason string) {
		closeOnce.Do(func() {
			close(stopOutput)
			ws.closeWithCode(code, reason)
			_ = ws.conn.Close()
		})
	}

	resizeCh := make(chan [2]int, 1)
	go func() {
		for {
			select {
			case <-stopOutput:
				return
			case dims := <-resizeCh:
				s.resizeTmux(info.Name, tmuxSession, dims[0], dims[1])
			}
		}
	}()

	go func() {
		defer close(ended)
		buf := make([]byte, 8192)
		for {
			select {
			case <-stopOutput:
				return
			default:
			}
			n, readErr := stdout.Read(buf)
			if n > 0 {
				chunk := append([]byte(nil), buf[:n]...)
				select {
				case <-stopOutput:
					return
				default:
				}
				if writeErr := ws.writeFrame(2, chunk); writeErr != nil {
					closeWS(1011, "terminal session ended")
					return
				}
			}
			if readErr != nil {
				closeWS(1011, "terminal session ended")
				return
			}
		}
	}()

	for {
		select {
		case <-ended:
			return
		case <-stopOutput:
			return
		default:
		}
		_ = ws.conn.SetReadDeadline(time.Now().Add(60 * time.Second))
		opcode, payload, err := ws.readFrame()
		if err != nil {
			if isWebSocketTimeout(err) {
				closeWS(1011, "terminal session idle timeout")
				if kind == "demo" && releaseAttachment() == 0 {
					log.Printf("[ws/terminal] destroying idle demo container %s", info.Name)
					if removeErr := s.removeContainer(info.Name); removeErr != nil {
						log.Printf("[ws/terminal] failed to destroy idle demo container %s: %v", info.Name, removeErr)
					}
				}
				return
			}
			closeWS(1011, "terminal session ended")
			return
		}
		switch opcode {
		case 8:
			closeWS(1000, "")
			return
		case 9:
			_ = ws.writeFrame(10, payload)
			continue
		case 10:
			continue
		}
		control := parseTerminalControl(payload)
		if control != nil {
			switch control.Type {
			case "ping":
				_ = ws.writeFrame(1, []byte(`{"type":"pong"}`))
				continue
			case "resize":
				if resizePTY != nil {
					resizePTY(control.Cols, control.Rows)
				}
				select {
				case resizeCh <- [2]int{control.Cols, control.Rows}:
				default:
					select {
					case <-resizeCh:
					default:
					}
					select {
					case resizeCh <- [2]int{control.Cols, control.Rows}:
					default:
					}
				}
				continue
			case "auth":
				continue
			}
		}
		if len(payload) > 0 {
			if _, err := stdin.Write(payload); err != nil {
				return
			}
		}
	}
}

type terminalControl struct {
	Type string `json:"type"`
	Cols int    `json:"cols"`
	Rows int    `json:"rows"`
}

func parseTerminalControl(payload []byte) *terminalControl {
	var control terminalControl
	if err := json.Unmarshal(payload, &control); err != nil {
		return nil
	}
	if control.Type == "" {
		return nil
	}
	return &control
}

func (s *Service) resolveTerminalTarget(kind, sessionID, demoID, userID string) (containerInfo, string, int, string) {
	if kind == "demo" {
		if demoID == "" {
			return containerInfo{}, "", 4003, "demo session no longer exists"
		}
		info, ok := s.resolveDemo(demoID, userID)
		if !ok || !info.Running {
			return containerInfo{}, "", 4009, "container not running"
		}
		return info, "demo", 0, ""
	}
	session, ok := s.getSession(sessionID)
	if !ok {
		return containerInfo{}, "", 4003, "lab session no longer exists"
	}
	info, err := s.inspectContainer(session.ContainerName)
	if err != nil || !info.Running {
		return containerInfo{}, "", 4009, "container not running"
	}
	return info, "lab", 0, ""
}

func parseTerminalClaims(payload []byte) (map[string]any, error) {
	var raw string
	if err := json.Unmarshal(payload, &raw); err == nil {
		payload = []byte(raw)
	}
	var top map[string]any
	if err := json.Unmarshal(payload, &top); err != nil {
		return nil, err
	}
	rawToken, hasToken := top["token"]
	if !hasToken || rawToken == nil {
		return nil, fmt.Errorf("missing token")
	}
	if tokenString, ok := rawToken.(string); ok {
		claims := map[string]any{}
		if err := json.Unmarshal([]byte(tokenString), &claims); err == nil {
			return claims, nil
		}
		return top, nil
	}
	if claims, ok := rawToken.(map[string]any); ok {
		return claims, nil
	}
	return map[string]any{"token": rawToken}, nil
}

func buildAttachScript(pidfile, session string) string {
	inner := fmt.Sprintf(
		"echo $$ > %s; "+
			"for i in $(seq 1 15); do "+
			"tmux has-session -t %s 2>/dev/null && break; "+
			"tmux new-session -d -s %s \"bash -l\" 2>/dev/null && break; "+
			"sleep 0.2; "+
			"done; "+
			"tmux set-option -g mouse on 2>/dev/null; "+
			"tmux set-option -g history-limit 5000 2>/dev/null; "+
			"tmux set-option -s set-clipboard on 2>/dev/null; "+
			"exec tmux attach-session -t %s 2>/dev/null || exec tmux new-session -A -s %s \"bash -l\"",
		pidfile, session, session, session, session,
	)
	escaped := strings.ReplaceAll(inner, "'", `'\''`)
	return fmt.Sprintf("sudo -H -u student bash -c '%s'", escaped)
}

func (s *Service) killAttachClient(container, pidfile string) {
	script := fmt.Sprintf(
		"pid=$(cat %s 2>/dev/null); if [ -n \"$pid\" ]; then c=$(tr '\\0' ' ' < \"/proc/$pid/cmdline\" 2>/dev/null); case \"$c\" in *'tmux attach-session'*) kill -9 \"$pid\" 2>/dev/null;; esac; fi; rm -f %s",
		pidfile, pidfile,
	)
	_, _, _ = s.cliRunner("exec", container, "bash", "-c", script)
}

func (s *Service) resizeTmux(container, session string, cols, rows int) {
	if cols < 1 || cols > 500 || rows < 1 || rows > 500 {
		return
	}
	script := fmt.Sprintf("sudo -H -u student tmux resize-window -t %s -x %s -y %s 2>/dev/null || true", session, strconv.Itoa(cols), strconv.Itoa(rows))
	_, _, _ = s.cliRunner("exec", container, "bash", "-c", script)
}
