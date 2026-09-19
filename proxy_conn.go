package main

import (
	"io"
	"log"
	"net"
	"sync"
)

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
