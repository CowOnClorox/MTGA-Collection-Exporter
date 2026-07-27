package core

import (
	"fmt"
	"os"
	"sync"
	"time"
)

type Logger struct {
	path string
	mu   sync.Mutex
}

func NewLogger(path string) *Logger { return &Logger{path: path} }

func (l *Logger) Logf(format string, args ...any) {
	if l == nil || l.path == "" {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()

	f, err := os.OpenFile(l.path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0644)
	if err != nil {
		return
	}
	defer f.Close()
	_, _ = fmt.Fprintf(f, "[%s] ", time.Now().Format("15:04:05"))
	_, _ = fmt.Fprintf(f, format, args...)
	_, _ = f.WriteString("\r\n")
}
