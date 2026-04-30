package logger

import (
	"fmt"
	"log"
	"os"
)

type LogLevel int

const (
	LogLevelDebug LogLevel = iota
	LogLevelInfo
	LogLevelWarning
	LogLevelError
)

func (l LogLevel) String() string {
	switch l {
	case LogLevelDebug:
		return "DEBUG"
	case LogLevelInfo:
		return "INFO"
	case LogLevelWarning:
		return "WARNING"
	case LogLevelError:
		return "ERROR"
	default:
		return "UNKNOWN"
	}
}

type StdLogger struct {
	level  LogLevel
	logger *log.Logger
}

func NewStdLogger(level LogLevel) *StdLogger {
	return &StdLogger{
		level:  level,
		logger: log.New(os.Stderr, "", 0),
	}
}

func (s *StdLogger) Debug(format string, args ...any) {
	if s.level <= LogLevelDebug {
		s.logger.Println("[DEBUG] " + fmt.Sprintf(format, args...))
	}
}

func (s *StdLogger) Info(format string, args ...any) {
	if s.level <= LogLevelInfo {
		s.logger.Println("[INFO] " + fmt.Sprintf(format, args...))
	}
}

func (s *StdLogger) Warning(format string, args ...any) {
	if s.level <= LogLevelWarning {
		s.logger.Println("[WARNING] " + fmt.Sprintf(format, args...))
	}
}

func (s *StdLogger) Error(format string, args ...any) {
	if s.level <= LogLevelError {
		s.logger.Println("[ERROR] " + fmt.Sprintf(format, args...))
	}
}
