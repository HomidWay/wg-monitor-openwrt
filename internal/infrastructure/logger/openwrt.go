package logger

import (
	"fmt"
	"net"
	"os"
	"strings"
	"sync"
	"time"
)

const (
	syslogSocket = "/dev/log"
	facilityUser = 1 << 3
	sevDebug     = 7
	sevInfo      = 6
	sevWarning   = 4
	sevError     = 3
)

type OpenwrtLogger struct {
	tag   string
	level LogLevel
	conn  net.Conn
	mu    sync.Mutex
}

func NewOpenwrtLogger(tag string, level LogLevel) (*OpenwrtLogger, error) {
	conn, err := net.Dial("unixgram", syslogSocket)
	if err != nil {
		return nil, fmt.Errorf("dial syslog: %w", err)
	}
	return &OpenwrtLogger{tag: tag, level: level, conn: conn}, nil
}

func (o *OpenwrtLogger) Close() error {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.conn != nil {
		return o.conn.Close()
	}
	return nil
}

func (o *OpenwrtLogger) Debug(format string, args ...any) {
	if o.level <= LogLevelDebug {
		o.write(sevDebug, fmt.Sprintf(format, args...))
	}
}

func (o *OpenwrtLogger) Info(format string, args ...any) {
	if o.level <= LogLevelInfo {
		o.write(sevInfo, fmt.Sprintf(format, args...))
	}
}

func (o *OpenwrtLogger) Warning(format string, args ...any) {
	if o.level <= LogLevelWarning {
		o.write(sevWarning, fmt.Sprintf(format, args...))
	}
}

func (o *OpenwrtLogger) Error(format string, args ...any) {
	if o.level <= LogLevelError {
		o.write(sevError, fmt.Sprintf(format, args...))
	}
}

func (o *OpenwrtLogger) write(severity int, msg string) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.conn == nil {
		return
	}

	hostname, _ := os.Hostname()

	packet := fmt.Sprintf("<%d>%s %s %s: %s",
		byte(facilityUser|severity),
		time.Now().Format("Jan 2 15:04:05"),
		hostname, // ← missing in your current code
		o.tag,
		strings.TrimSpace(msg),
	)
	if _, err := o.conn.Write([]byte(packet)); err != nil {
		if o.conn != nil {
			_, _ = o.conn.Write([]byte(packet))
		}
	}
}
