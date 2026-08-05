package main

import (
	"errors"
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
	BackendMode sdk.BackendMode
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

	backendModeValue := sdk.BackendMode(*backendMode)
	if backendModeValue == "" {
		return nil, errors.New("backend mode is required")
	}
	if !contains(availableBackendModes, backendModeValue) {
		return nil, fmt.Errorf("invalid backend mode: %s", *backendMode)
	}

	shr := &ParsedOptions{
		BackendMode: backendModeValue,
		Name:        *name,
		Enabled:     *enabled,
		Target:      *target,
	}
	return shr, nil
}
