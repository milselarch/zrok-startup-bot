package zrok_validators

import (
	"fmt"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"strconv"

	"github.com/openziti/zrok/v2/sdk/golang/sdk"
)

// ValidateTarget checks that target is well-formed for the given backend mode.
// It only checks *shape* (and local existence for file/dir targets);
// network reachability is not checked at config load.
func ValidateTarget(mode sdk.BackendMode, target string) error {
	switch mode {
	case sdk.TcpTunnelBackendMode, sdk.UdpTunnelBackendMode:
		return validateHostPort(target)
	case sdk.ProxyBackendMode, sdk.WebBackendMode:
		return validateHTTPURL(target)
	case sdk.DriveBackendMode:
		return validateLocalDir(target)
	case sdk.CaddyBackendMode:
		if isHTTPURL(target) {
			return validateHTTPURL(target)
		}
		return validateLocalFile(target)
	case sdk.SocksBackendMode:
		return nil // target unused
	default:
		return fmt.Errorf("unsupported backend mode %q", mode)
	}
}

func validateHostPort(target string) error {
	host, portStr, err := net.SplitHostPort(target)
	if err != nil {
		return fmt.Errorf("expected host:port, got %q: %w", target, err)
	}
	if host == "" {
		return fmt.Errorf("empty host in target %q", target)
	}
	port, err := strconv.Atoi(portStr)
	if err != nil || port < 1 || port > 65535 {
		return fmt.Errorf("invalid port %q in target %q", portStr, target)
	}
	return nil
}

func validateHTTPURL(target string) error {
	u, err := url.Parse(target)
	if err != nil {
		return fmt.Errorf("not a valid URL %q: %w", target, err)
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return fmt.Errorf("target %q must use http or https scheme", target)
	}
	if u.Host == "" {
		return fmt.Errorf("target %q has no host", target)
	}
	return nil
}

func validateLocalDir(target string) error {
	info, err := os.Stat(filepath.Clean(target))
	if err != nil {
		return fmt.Errorf("directory target %q not accessible: %w", target, err)
	}
	if !info.IsDir() {
		return fmt.Errorf("target %q is not a directory", target)
	}
	return nil
}

func validateLocalFile(target string) error {
	info, err := os.Stat(filepath.Clean(target))
	if err != nil {
		return fmt.Errorf("file target %q not accessible: %w", target, err)
	}
	if info.IsDir() {
		return fmt.Errorf("target %q is a directory, expected a file", target)
	}
	return nil
}

func isHTTPURL(target string) bool {
	u, err := url.Parse(target)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != ""
}
