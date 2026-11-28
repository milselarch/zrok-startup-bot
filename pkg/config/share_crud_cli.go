package config

import (
	"fmt"
	"log"
	"os"

	"github.com/milselarch/zrok-startup-bot/pkg/constants"
	"github.com/openziti/zrok/v2/sdk/golang/sdk"
	"github.com/spf13/cobra"
	"gopkg.in/yaml.v2"
)

// SaveConfig writes the in-memory config back to ConfigPath.
func SaveConfig(config EditableConfig) error {
	data, err := yaml.Marshal(config)
	if err != nil {
		return err
	}
	return os.WriteFile(constants.ConfigPath, data, 0644)
}

func findShareIndex(config EditableConfig, name string) int {
	for i, sr := range config.ShareRequests {
		if sr.UniqueName == name {
			return i
		}
	}
	return -1
}

func main() {
	root := &cobra.Command{
		Use:   "zrokctl",
		Short: "Manage zrok managed share configs",
	}

	root.AddCommand(listCmd(), showCmd(), addCmd(), removeCmd(), runOnStartCmd(), noRunOnStartCmd())

	if err := root.Execute(); err != nil {
		log.Fatal(err)
	}
}

func listCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "List all share requests",
		Run: func(cmd *cobra.Command, args []string) {
			config := InitializeConfig()
			if len(config.ShareRequests) == 0 {
				fmt.Println("No share requests configured.")
				return
			}
			for _, sr := range config.ShareRequests {
				status := "no"
				if sr.IsRunOnStart() {
					status = "yes"
				}
				fmt.Printf("- %-20s [run_on_start=%-3s] backend=%-10s share=%-8s target=%s\n",
					sr.UniqueName, status, sr.BackendMode, sr.ShareMode, sr.Target)
			}
		},
	}
}

func showCmd() *cobra.Command {
	var name string
	cmd := &cobra.Command{
		Use:   "show",
		Short: "Show details of a single share request",
		Run: func(cmd *cobra.Command, args []string) {
			config := InitializeConfig()
			idx := findShareIndex(config, name)
			if idx == -1 {
				log.Fatalf("no share request named %q found", name)
			}
			data, _ := yaml.Marshal(config.ShareRequests[idx])
			fmt.Println(string(data))
		},
	}
	cmd.Flags().StringVarP(&name, "name", "n", "", "unique name of the share request (required)")
	_ = cmd.MarkFlagRequired("name")
	return cmd
}

func addCmd() *cobra.Command {
	var name, target, backendMode, shareMode string
	var runOnStart bool

	cmd := &cobra.Command{
		Use:   "add",
		Short: "Add a new share request",
		Run: func(cmd *cobra.Command, args []string) {
			config := InitializeConfig()
			if idx := findShareIndex(config, name); idx != -1 {
				log.Fatalf("a share request named %q already exists", name)
			}

			newShare := ManagedShareRequestConfig{
				UniqueName:  name,
				BackendMode: sdk.BackendMode(backendMode),
				ShareMode:   sdk.ShareMode(shareMode),
				Target:      target,
				RunOnStart:  new(runOnStart),
			}
			config.ShareRequests = append(config.ShareRequests, newShare)

			if err := SaveConfig(config); err != nil {
				log.Fatal(err)
			}
			fmt.Printf("added share request %q\n", name)
		},
	}
	cmd.Flags().StringVarP(&name, "name", "n", "", "unique name (required)")
	cmd.Flags().StringVarP(&target, "target", "t", "", "target address, e.g. localhost:8080 (required)")
	cmd.Flags().StringVarP(&backendMode, "backend-mode", "b", string(sdk.ProxyBackendMode), "backend mode (proxy, web, tcpTunnel, udpTunnel, caddy)")
	cmd.Flags().StringVarP(&shareMode, "share-mode", "s", string(sdk.PublicShareMode), "share mode (public, private)")
	cmd.Flags().BoolVarP(&runOnStart, "run-on-start", "e", true, "start the share when the bot starts")
	_ = cmd.MarkFlagRequired("name")
	_ = cmd.MarkFlagRequired("target")
	return cmd
}

func removeCmd() *cobra.Command {
	var name string
	cmd := &cobra.Command{
		Use:   "remove",
		Short: "Remove a share request",
		Run: func(cmd *cobra.Command, args []string) {
			config := InitializeConfig()
			idx := findShareIndex(config, name)
			if idx == -1 {
				log.Fatalf("no share request named %q found", name)
			}
			config.ShareRequests = append(config.ShareRequests[:idx], config.ShareRequests[idx+1:]...)

			if err := SaveConfig(config); err != nil {
				log.Fatal(err)
			}
			fmt.Printf("removed share request %q\n", name)
		},
	}
	cmd.Flags().StringVarP(&name, "name", "n", "", "unique name of the share request (required)")
	_ = cmd.MarkFlagRequired("name")
	return cmd
}

func runOnStartCmd() *cobra.Command   { return toggleCmd("run-on-start", true) }
func noRunOnStartCmd() *cobra.Command { return toggleCmd("no-run-on-start", false) }

func toggleCmd(use string, runOnStart bool) *cobra.Command {
	var name string
	cmd := &cobra.Command{
		Use:   use,
		Short: fmt.Sprintf("%s a share request", use),
		Run: func(cmd *cobra.Command, args []string) {
			config := InitializeConfig()
			idx := findShareIndex(config, name)
			if idx == -1 {
				log.Fatalf("no share request named %q found", name)
			}
			config.ShareRequests[idx].RunOnStart = new(runOnStart)

			if err := SaveConfig(config); err != nil {
				log.Fatal(err)
			}
			fmt.Printf("set run_on_start=%v for share request %q\n", runOnStart, name)
		},
	}
	cmd.Flags().StringVarP(&name, "name", "n", "", "unique name of the share request (required)")
	_ = cmd.MarkFlagRequired("name")
	return cmd
}
