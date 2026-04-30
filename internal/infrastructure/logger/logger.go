package logger

import "sync"

type Logger interface {
	Debug(format string, args ...any)
	Info(format string, args ...any)
	Warning(format string, args ...any)
	Error(format string, args ...any)
}

var (
	global Logger = &emptyLogger{}
	mu     sync.RWMutex
)

func Set(l Logger) {
	mu.Lock()
	defer mu.Unlock()
	global = l
}

func Get() Logger {
	mu.RLock()
	defer mu.RUnlock()
	return global
}

func Debug(format string, args ...any)   { Get().Debug(format, args...) }
func Info(format string, args ...any)    { Get().Info(format, args...) }
func Warning(format string, args ...any) { Get().Warning(format, args...) }
func Error(format string, args ...any)   { Get().Error(format, args...) }

type emptyLogger struct{}

func (n *emptyLogger) Debug(format string, args ...any)   {}
func (n *emptyLogger) Info(format string, args ...any)    {}
func (n *emptyLogger) Warning(format string, args ...any) {}
func (n *emptyLogger) Error(format string, args ...any)   {}
