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
		"mode", string(sdk.TcpTunnelBackendMode),
		"mode",
	)

	name := fs.String("name", "", "share name")
	enabled := fs.Bool("enabled", true, "whether share should run")
	target := fs.String("target", "", "share target")

	args := strings.Fields(raw)
	if err := fs.Parse(args); err != nil {
		return nil, err
	}

	nameValue := *name
	shareTarget := *target
	backendModeValue := sdk.BackendMode(*backendMode)

	if nameValue == "" {
		return nil, errors.New("share name is required (use -name)")
	}
	if shareTarget == "" {
		return nil, errors.New("share target is required (use -target)")
	}
	if backendModeValue == "" {
		return nil, errors.New("backend mode is required  (use -mode)")
	}
	if !contains(availableBackendModes, backendModeValue) {
		return nil, fmt.Errorf("invalid backend mode: %s", *backendMode)
	}

	shr := &ParsedOptions{
		BackendMode: backendModeValue,
		Name:        nameValue,
		Enabled:     *enabled,
		Target:      shareTarget,
	}
	return shr, nil
}
