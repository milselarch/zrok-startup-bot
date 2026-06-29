package main

import (
	"io"
	"log"
	"net"
	"sync"
)

// proxyConn forwards bytes both ways until both copy loops finish.
// It uses half-close where possible so SSH can finish cleanly.
func proxyConn(src net.Conn, target string) {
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
			// Fallback for non-TCP conn types.
			_ = to.Close()
		}
	}

	go pipe(src, dst, "src->dst")
	go pipe(dst, src, "dst->src")

	wg.Wait()
	_ = src.Close()
	_ = dst.Close()
}
