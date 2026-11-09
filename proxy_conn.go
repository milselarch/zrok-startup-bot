package main

import (
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strings"
	"sync"
	"time"
)

// parseHTTPTarget "http(s)://host:port/base".
func parseHTTPTarget(target string) (*url.URL, error) {
	t := strings.TrimSpace(target)
	if !strings.Contains(t, "://") {
		t = "http://" + t
	}
	u, err := url.Parse(t)
	if err != nil {
		return nil, fmt.Errorf("invalid http target %q: %w", target, err)
	}
	if u.Host == "" {
		return nil, fmt.Errorf("invalid http target %q: missing host", target)
	}
	return u, nil
}

// serveHTTPProxy serves HTTP requests arriving on the zrok listener and
// reverse-proxies them to target. It blocks until the listener is closed.
// Returns nil when the listener was closed normally.
func serveHTTPProxy(listener net.Listener, target string) error {
	targetURL, err := parseHTTPTarget(target)
	if err != nil {
		return err
	}

	proxy := &httputil.ReverseProxy{
		Rewrite: func(r *httputil.ProxyRequest) {
			r.SetURL(targetURL) // also rewrites Host to the target host
			r.SetXForwarded()
		},
		ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
			log.Printf("http proxy %s %s -> %s failed: %v",
				r.Method, r.URL.Path, targetURL, err)
			http.Error(w, "bad gateway", http.StatusBadGateway)
		},
	}

	server := &http.Server{
		Handler:           proxy,
		ReadHeaderTimeout: 30 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	err = server.Serve(listener)
	if errors.Is(err, net.ErrClosed) || errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}

// proxyConnTCP forwards bytes both ways until both copy loops finish.
// It uses half-close where possible so SSH can finish cleanly.
func proxyConnTCP(src net.Conn, target string) {
	dst, err := net.Dial("tcp", target)
	if err != nil {
		log.Printf("dial target %s failed: %v", target, err)
		_ = src.Close()
		return
	}

	var wg sync.WaitGroup
	wg.Add(2)

	pipe := func(from, to net.Conn, label string) {
		defer wg.Done()
		_, copyErr := io.Copy(to, from)
		if copyErr != nil {
			log.Printf("copy %s error: %v", label, copyErr)
		}

		// Signal EOF in this direction without killing opposite direction,
		// otherwise data being sent in the other direct would get dropped
		if tcpTo, ok := to.(*net.TCPConn); ok {
			_ = tcpTo.CloseWrite()
		} else {
			// Fallback for non-TCP connection types.
			_ = to.Close()
		}
	}

	go pipe(src, dst, "src->dst")
	go pipe(dst, src, "dst->src")

	wg.Wait()
	_ = src.Close()
	_ = dst.Close()
}

func proxyConnUDP(src net.Conn, target string) {
	dst, err := net.Dial("udp", target)
	if err != nil {
		log.Printf("dial UDP target %s failed: %v", target, err)
		_ = src.Close()
		return
	}

	var wg sync.WaitGroup
	wg.Add(2)

	pipe := func(from, to net.Conn, label string) {
		defer wg.Done()
		_, copyErr := io.Copy(to, from)
		if copyErr != nil {
			log.Printf("udp copy %s error: %v", label, copyErr)
		}
		// No CloseWrite for UDP; close fully on exit.
		_ = to.Close()
	}

	go pipe(src, dst, "src->udp")
	go pipe(dst, src, "udp->src")

	wg.Wait()
	_ = src.Close()
	_ = dst.Close()
}

type singleHTTPConnListener struct {
	net.Conn
	once sync.Once
}

func (l *singleHTTPConnListener) Accept() (net.Conn, error) {
	if l.Conn == nil {
		return nil, net.ErrClosed
	}
	c := l.Conn
	l.Conn = nil
	return c, nil
}

func (l *singleHTTPConnListener) Close() error {
	if l.Conn == nil {
		return nil
	}
	c := l.Conn
	l.Conn = nil
	return c.Close()
}

func (l *singleHTTPConnListener) Addr() net.Addr {
	if l.Conn == nil {
		return nil
	}
	return l.Conn.LocalAddr()
}
