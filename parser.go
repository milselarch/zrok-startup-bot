package main

import (
	"flag"
	"fmt"
	"strings"

	"github.com/openziti/zrok/v2/sdk/golang/sdk"
)

func GetAvailableBackendModes() []sdk.BackendMode {
	return []sdk.BackendMode{
		sdk.ProxyBackendMode,
		sdk.WebBackendMode,
		sdk.TcpTunnelBackendMode,
		sdk.UdpTunnelBackendMode,
		sdk.CaddyBackendMode,
		sdk.DriveBackendMode,
		sdk.SocksBackendMode,
	}
}

type ParsedOptions struct {
	BackendMode string
	Name        string
	Enabled     bool
	Target      string
}

func parseOptions(raw string) (*ParsedOptions, error) {
	availableBackendModes := GetAvailableBackendModes()

	fs := flag.NewFlagSet("share-options", flag.ContinueOnError)
	backendMode := fs.String(
		"backend-mode", string(sdk.TcpTunnelBackendMode),
		"backend mode",
	)
	name := fs.String("name", "", "share name")
	enabled := fs.Bool("enabled", true, "whether share should run")
	target := fs.String("target", "", "share target")

	args := strings.Fields(raw)
	if err := fs.Parse(args); err != nil {
		return nil, err
	}

}
