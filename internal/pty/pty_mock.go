package pty

import (
	"net"
	"sync"
)

// MockSession is a net.Pipe-backed Session for deterministic testing & synctest.
type MockSession struct {
	Client   net.Conn
	Server   net.Conn
	ExitCode int
	mu       sync.Mutex
	Cols     uint16
	Rows     uint16
	closed   bool
}

// NewMockSession creates a paired net.Pipe-backed MockSession.
func NewMockSession(cols, rows uint16) *MockSession {
	c, s := net.Pipe()
	cols, rows = ClampSize(cols, rows)
	return &MockSession{
		Client: c,
		Server: s,
		Cols:   cols,
		Rows:   rows,
	}
}

func (m *MockSession) Read(p []byte) (int, error)  { return m.Client.Read(p) }
func (m *MockSession) Write(p []byte) (int, error) { return m.Client.Write(p) }

func (m *MockSession) Resize(cols, rows uint16) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.Cols, m.Rows = ClampSize(cols, rows)
	return nil
}

func (m *MockSession) Wait() (int, error) {
	return m.ExitCode, nil
}

func (m *MockSession) Close() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return nil
	}
	m.closed = true
	_ = m.Client.Close()
	return m.Server.Close()
}
