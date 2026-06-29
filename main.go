package main

import (
	"fmt"
	"log"
	"os"
	"strings"

	"github.com/joho/godotenv"
	"github.com/openziti/zrok/v2/environment"
	"github.com/openziti/zrok/v2/sdk/golang/sdk"
	"gopkg.in/yaml.v2"
)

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

	configFile, err := os.ReadFile("config.yml")
	if err != nil {
		// TODO: create config / blank config if no exist?
		log.Panic(err)
	}
	var config EditableConfig
	if err := yaml.Unmarshal(configFile, &config); err != nil {
		log.Fatal(err)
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
