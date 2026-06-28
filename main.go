package main

import (
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"strings"
	"sync"

	"github.com/joho/godotenv"
	"github.com/openziti/zrok/v2/environment"
	"github.com/openziti/zrok/v2/sdk/golang/sdk"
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

		// Signal EOF in this direction without killing the opposite direction.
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

func helloZrok(w http.ResponseWriter, r *http.Request) {
	io.WriteString(w, "Hello zrok!\n")
}

func main() {
	err := godotenv.Load()
	if err != nil {
		log.Fatal("Error loading .env file")
	}

	var telegramBotSecret = os.Getenv("TELEGRAM_BOT_SECRET")
	bot, err := NewTelegramBot(telegramBotSecret, true)
	if err != nil {
		log.Panic(err)
	}

	fmt.Println("Hello, World!")
	// bot.run()

	root, err := environment.LoadRoot()
	if err != nil {
		panic(err)
	}

	target := "localhost:22"
	shr, err := sdk.CreateShare(root, &sdk.ShareRequest{
		BackendMode:    sdk.TcpTunnelBackendMode,
		ShareMode:      sdk.PrivateShareMode,
		NameSelections: []sdk.NameSelection{{NamespaceToken: "private"}},
		Target:         target,
	})

	if err != nil {
		panic(err)
	}
	defer func() {
		if err := sdk.DeleteShare(root, shr); err != nil {
			panic(err)
		}
	}()

	conn, err := sdk.NewListener(shr.Token, root)
	if err != nil {
		panic(err)
	}
	defer conn.Close()

	fmt.Println(
		"Access server at the following endpoints: ",
		strings.Join(shr.FrontendEndpoints, "\n"),
	)

	go bot.run()

	// Accept zrok-side TCP sessions and proxy to local SSH.
	for {
		c, err := conn.Accept()
		if err != nil {
			log.Printf("listener accept failed: %v", err)
			continue
		}
		go proxyConn(c, target)
	}
	/*
		http.HandleFunc("/", helloZrok);
		if err := http.Serve(conn, nil); err != nil {
			panic(err)
		}
	*/
}
