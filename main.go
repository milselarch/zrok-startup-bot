package main

import (
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"strings"

	"github.com/joho/godotenv"
	"github.com/openziti/zrok/v2/environment"
	"github.com/openziti/zrok/v2/sdk/golang/sdk"
)

func helloZrok(w http.ResponseWriter, r *http.Request) {
	io.WriteString(w, "Hello zrok!\n")
}

func main() {
	err := godotenv.Load()
	if err != nil {
		log.Fatal("Error loading .env file")
	}

	var telegramBotSecret = os.Getenv("TELEGRAM_BOT_SECRET")
	_, err = NewTelegramBot(telegramBotSecret, true)
	if err != nil {
		log.Panic(err)
	}

	fmt.Println("Hello, World!")
	// bot.run()

	root, err := environment.LoadRoot()
	if err != nil {
		panic(err)
	}

	shr, err := sdk.CreateShare(root, &sdk.ShareRequest{
		BackendMode:    sdk.TcpTunnelBackendMode,
		ShareMode:      sdk.PrivateShareMode,
		NameSelections: []sdk.NameSelection{{NamespaceToken: "private"}},
		Target:         "http-server",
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

	http.HandleFunc("/", helloZrok)

	if err := http.Serve(conn, nil); err != nil {
		panic(err)
	}
}
