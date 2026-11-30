package orchestrator

import (
	"bufio"
	"crypto/rand"
	"crypto/sha1"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os/exec"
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
	_ = c.writeFrame(8, payload)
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

	var info containerInfo
	var tmuxSession string
	if kind == "demo" {
		info, err = s.inspectContainer(demoID)
		if err != nil {
			info, _ = s.resolveDemo(demoID, userID)
		}
		tmuxSession = "demo"
	} else {
		session, ok := s.getSession(sessionID)
		if !ok {
			ws.closeWithCode(4003, "lab session no longer exists")
			return
		}
		info, err = s.inspectContainer(session.ContainerName)
		tmuxSession = "lab"
	}
	if err != nil || !info.Running {
		ws.closeWithCode(4009, "container not running")
		return
	}

	pidBytes := make([]byte, 8)
	_, _ = rand.Read(pidBytes)
	pidfile := "/tmp/.labops_attach_" + hex.EncodeToString(pidBytes) + ".pid"
	attachScript := fmt.Sprintf(
		"echo $$ > %s; for p in /dev/pts/*; do if [ -L $p ]; then echo $$ > $p; fi; done; SOCK=/tmp/tmux-$(id -u student)/default; sudo -H -u student tmux -S $SOCK has-session -t %s 2>/dev/null || sudo -H -u student tmux -S $SOCK new-session -d -s %s bash -l; exec sudo -H -u student tmux -S $SOCK attach-session -t %s",
		pidfile, tmuxSession, tmuxSession, tmuxSession,
	)
	cmd, stdin, stdout, err := s.startAttach(info.Name, attachScript)
	if err != nil {
		ws.closeWithCode(1011, "failed to start terminal")
		return
	}
	waitDone := make(chan struct{})
	go func() {
		_ = cmd.Wait()
		close(waitDone)
	}()
	defer func() {
		s.killAttachClient(info.Name, pidfile)
		_ = stdin.Close()
		_ = cmd.Process.Kill()
		select {
		case <-waitDone:
		case <-time.After(2 * time.Second):
		}
		_ = stdout.Close()
	}()

	ended := make(chan struct{})
	go func() {
		buf := make([]byte, 8192)
		for {
			n, readErr := stdout.Read(buf)
			if n > 0 {
				chunk := append([]byte(nil), buf[:n]...)
				if writeErr := ws.writeFrame(2, chunk); writeErr != nil {
					close(ended)
					return
				}
			}
			if readErr != nil {
				ws.closeWithCode(1011, "terminal session ended")
				close(ended)
				return
			}
		}
	}()

	for {
		select {
		case <-ended:
			return
		default:
		}
		_ = ws.conn.SetReadDeadline(time.Now().Add(60 * time.Second))
		opcode, payload, err := ws.readFrame()
		if err != nil {
			return
		}
		switch opcode {
		case 8:
			ws.closeWithCode(1000, "")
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
				s.resizeTmux(info.Name, tmuxSession, control.Cols, control.Rows)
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

func parseTerminalClaims(payload []byte) (map[string]any, error) {
	var raw string
	if err := json.Unmarshal(payload, &raw); err == nil {
		payload = []byte(raw)
	}
	var envelope struct {
		Token json.RawMessage `json:"token"`
	}
	if err := json.Unmarshal(payload, &envelope); err != nil {
		return nil, err
	}
	if len(envelope.Token) == 0 {
		return nil, fmt.Errorf("missing token")
	}
	var tokenString string
	if err := json.Unmarshal(envelope.Token, &tokenString); err == nil {
		claims := map[string]any{}
		if err := json.Unmarshal([]byte(tokenString), &claims); err != nil {
			claims["token"] = tokenString
		}
		return claims, nil
	}
	var claims map[string]any
	if err := json.Unmarshal(envelope.Token, &claims); err == nil {
		return claims, nil
	}
	var tokenValue any
	if err := json.Unmarshal(envelope.Token, &tokenValue); err == nil {
		return map[string]any{"token": tokenValue}, nil
	}
	return nil, fmt.Errorf("invalid token")
}

func (s *Service) startAttach(container, script string) (*exec.Cmd, io.WriteCloser, io.ReadCloser, error) {
	args := []string{"exec", "-it", container, "bash", "-c", script}
	var cmd *exec.Cmd
	if s.cfg.WSLDistro != "" && s.cfg.WSLDistro != "native" {
		fullArgs := append([]string{"-d", s.cfg.WSLDistro, "docker"}, args...)
		cmd = exec.Command("wsl.exe", fullArgs...)
	} else {
		cmd = exec.Command("docker", args...)
	}
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, nil, nil, err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		_ = stdin.Close()
		return nil, nil, nil, err
	}
	cmd.Stderr = io.Discard
	if err := cmd.Start(); err != nil {
		_ = stdin.Close()
		_ = stdout.Close()
		return nil, nil, nil, err
	}
	return cmd, stdin, stdout, nil
}

func (s *Service) killAttachClient(container, pidfile string) {
	script := fmt.Sprintf("if [ -f %s ]; then kill -9 $(cat %s) 2>/dev/null || true; rm -f %s; fi", pidfile, pidfile, pidfile)
	_, _, _ = s.cliRunner("exec", container, "bash", "-c", script)
}

func (s *Service) resizeTmux(container, session string, cols, rows int) {
	if cols < 1 || cols > 500 || rows < 1 || rows > 500 {
		return
	}
	script := fmt.Sprintf("tmux resize-window -t %s -x %s -y %s 2>/dev/null || true", session, strconv.Itoa(cols), strconv.Itoa(rows))
	_, _, _ = s.cliRunner("exec", container, "bash", "-c", script)
}
