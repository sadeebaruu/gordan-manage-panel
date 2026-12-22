package main

import (
	"bufio"
	"errors"
	"net"
	"net/http"
	"sync"
	"time"
)

// A listener that tells TLS connections apart from plain HTTP ones, so that someone who
// types http:// on the HTTPS port is redirected to https:// instead of seeing a raw error.

type bufConn struct {
	net.Conn
	r *bufio.Reader
}

func (c *bufConn) Read(p []byte) (int, error) { return c.r.Read(p) }

type chanListener struct {
	ch   chan net.Conn
	done chan struct{}
	once sync.Once
	addr net.Addr
}

func newChanListener(a net.Addr) *chanListener {
	return &chanListener{ch: make(chan net.Conn), done: make(chan struct{}), addr: a}
}

func (l *chanListener) Accept() (net.Conn, error) {
	select {
	case c := <-l.ch:
		return c, nil
	case <-l.done:
		return nil, net.ErrClosed
	}
}
func (l *chanListener) Close() error   { l.once.Do(func() { close(l.done) }); return nil }
func (l *chanListener) Addr() net.Addr { return l.addr }

type sniffer struct{ tls, plain *chanListener }

func newSniffer(ln net.Listener) *sniffer {
	s := &sniffer{tls: newChanListener(ln.Addr()), plain: newChanListener(ln.Addr())}
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				if errors.Is(err, net.ErrClosed) {
					s.tls.Close()
					s.plain.Close()
					return
				}
				time.Sleep(50 * time.Millisecond)
				continue
			}
			go s.route(c)
		}
	}()
	return s
}

func (s *sniffer) route(c net.Conn) {
	c.SetReadDeadline(time.Now().Add(10 * time.Second))
	br := bufio.NewReader(c)
	b, err := br.Peek(1)
	if err != nil {
		c.Close()
		return
	}
	c.SetReadDeadline(time.Time{})
	dst := s.plain
	if b[0] == 0x16 { // TLS handshake record
		dst = s.tls
	}
	select {
	case dst.ch <- &bufConn{c, br}:
	case <-dst.done:
		c.Close()
	case <-time.After(10 * time.Second):
		c.Close()
	}
}

func redirectToHTTPS(w http.ResponseWriter, r *http.Request) {
	// A reverse proxy (hosting panels, Cloudflare, nginx...) already terminates HTTPS and talks plain HTTP to us.
	// Redirecting would loop forever, so explain the fix instead.
	if r.Header.Get("X-Forwarded-Proto") != "" || r.Header.Get("X-Forwarded-For") != "" || r.Header.Get("Forwarded") != "" {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.WriteHeader(http.StatusBadGateway)
		w.Write([]byte("Gordan Manage Panel is in HTTPS mode, but a proxy in front of it is sending plain HTTP.\n" +
			"Fix: on the server run  gordan-manage  ->  5 (SSL)  ->  3 (Plain HTTP).\n" +
			"Your proxy already provides HTTPS to visitors.\n"))
		return
	}
	if r.Host == "" {
		http.Error(w, "Bad Request", http.StatusBadRequest)
		return
	}
	http.Redirect(w, r, "https://"+r.Host+r.URL.RequestURI(), http.StatusTemporaryRedirect)
}
