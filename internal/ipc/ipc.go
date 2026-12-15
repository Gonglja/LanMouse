// Package ipc implements the newline-delimited local IPC protocol.
package ipc

import (
	"bufio"
	"fmt"
	"net"
	"strings"
	"sync"
	"time"
)

// Handler receives commands from GUI clients.
type Handler func(command, args string) string

// Server is a line-oriented local IPC server.
type Server struct {
	Name    string
	handler Handler
	mu      sync.Mutex
	writeMu sync.Mutex
	clients map[net.Conn]bool
	pending []string
	ln      net.Listener
}

// NewServer creates an IPC server with the standard socket name.
func NewServer(name string, handler Handler) *Server {
	return &Server{Name: name, handler: handler, clients: map[net.Conn]bool{}}
}

// Listen starts accepting local clients.
func (s *Server) Listen() error {
	ln, err := listenLocal(s.Name)
	if err != nil {
		return err
	}
	s.ln = ln
	go s.acceptLoop()
	return nil
}

// Close stops the server and disconnects clients.
func (s *Server) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for c := range s.clients {
		_ = c.Close()
		delete(s.clients, c)
	}
	if s.ln != nil {
		err := s.ln.Close()
		s.ln = nil
		return err
	}
	return nil
}

func (s *Server) acceptLoop() {
	for {
		c, err := s.ln.Accept()
		if err != nil {
			return
		}
		s.mu.Lock()
		s.clients[c] = true
		s.mu.Unlock()
		go s.serve(c)
	}
}

func (s *Server) serve(c net.Conn) {
	defer func() { s.mu.Lock(); delete(s.clients, c); s.mu.Unlock(); _ = c.Close() }()
	sc := bufio.NewScanner(c)
	sc.Buffer(make([]byte, 4096), 1024*1024)
	for sc.Scan() {
		parts := strings.SplitN(sc.Text(), "=", 2)
		cmd := parts[0]
		args := ""
		if len(parts) > 1 {
			args = parts[1]
		}
		if cmd == "hello" {
			s.write(c, "hello="+args)
			s.mu.Lock()
			pending := append([]string(nil), s.pending...)
			s.pending = nil
			s.mu.Unlock()
			for _, p := range pending {
				s.write(c, p)
			}
			continue
		}
		if cmd == "noop" {
			s.write(c, "ok")
			continue
		}
		resp := "ok"
		if s.handler != nil {
			resp = s.handler(cmd, args)
		}
		if resp != "" {
			s.write(c, resp)
		}
	}
}

func (s *Server) write(c net.Conn, msg string) {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	_ = c.SetWriteDeadline(time.Now().Add(2 * time.Second))
	_, _ = fmt.Fprintln(c, msg)
}

// Broadcast sends a line to all connected clients or queues it.
func (s *Server) Broadcast(command, args string) {
	msg := command
	if args != "" {
		msg += "=" + args
	}
	s.mu.Lock()
	if len(s.clients) == 0 {
		const maxPending = 64
		s.pending = append(s.pending, msg)
		if len(s.pending) > maxPending {
			s.pending = s.pending[len(s.pending)-maxPending:]
		}
		s.mu.Unlock()
		return
	}
	clients := make([]net.Conn, 0, len(s.clients))
	for c := range s.clients {
		clients = append(clients, c)
	}
	s.mu.Unlock()
	for _, c := range clients {
		s.write(c, msg)
	}
}

// Client is a local IPC client used by the command line and GUI.
type Client struct {
	Conn   net.Conn
	Reader *bufio.Reader
}

// Dial connects to an IPC endpoint.
func Dial(name, version string) (*Client, error) {
	c, err := dialLocal(name)
	if err != nil {
		return nil, err
	}
	cl := &Client{Conn: c, Reader: bufio.NewReader(c)}
	if version != "" {
		_ = c.SetDeadline(time.Now().Add(3 * time.Second))
		_, _ = fmt.Fprintf(c, "hello=%s\n", version)
		if _, err := cl.Reader.ReadString('\n'); err != nil {
			_ = c.Close()
			return nil, err
		}
		_ = c.SetDeadline(time.Time{})
	}
	return cl, nil
}

// Send sends one command and reads one response line with a timeout.
func (c *Client) Send(command string) (string, error) {
	_ = c.Conn.SetDeadline(time.Now().Add(10 * time.Second))
	defer c.Conn.SetDeadline(time.Time{})
	if _, err := fmt.Fprintln(c.Conn, command); err != nil {
		return "", err
	}
	line, err := c.Reader.ReadString('\n')
	return strings.TrimSpace(line), err
}

// Read reads the next asynchronous message with a timeout.
func (c *Client) Read() (string, error) {
	_ = c.Conn.SetReadDeadline(time.Now().Add(10 * time.Second))
	defer c.Conn.SetReadDeadline(time.Time{})
	line, err := c.Reader.ReadString('\n')
	return strings.TrimSpace(line), err
}

// Close closes the IPC connection.
func (c *Client) Close() error { return c.Conn.Close() }
