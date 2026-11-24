// Command enumgen generates validity-check helpers for enum-like string types.
//
// It type checks every configured package, collects each constant declared with
// one of that package's configured types, and writes a single deterministic,
// gofmt-formatted file containing, for each type:
//
//   - IsValid<Prefix>(value string) bool
//   - Valid<Plural>() []string
//
// Targets are declared in this file (projectConfig); the generation logic lives
// in generation.go. Targets can also be supplied or replaced on the command
// line without editing anything:
//
//	go run ./tools/enumgen \
//	  -target github.com/openziti/zrok/v2/sdk/golang/sdk=BackendMode,ShareMode \
//	  -target ./some/package=State,Kind \
//	  -out some/package/gen_valid.go -pkg some
//
// Run it with: go generate ./
package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
)

// projectConfig is the only project-specific part of enumgen: it says which
// packages to inspect, which enum-like types to generate helpers for, and where
// the generated file goes.
func projectConfig() config {
	return config{
		OutputFile: "zrok_validators/enums_valid.go",
		OutputPkg:  "zrok_validators",
		Packages: []packageTarget{
			{
				Path: "github.com/openziti/zrok/v2/sdk/golang/sdk",
				Types: []typeTarget{
					{TypeName: "BackendMode"},
					{TypeName: "ShareMode"},
				},
			},
			{
				Path: "./zrok_validators",
				Types: []typeTarget{
					{TypeName: "CommandName"},
					// auto-pluralizing would yield "ShareStateStatuss"
					{TypeName: "ShareStateStatus", Plural: "ShareStateStatuses"},
				},
			},
			{
				Path: "./",
				Types: []typeTarget{
					{TypeName: "CLISubCommandName"},
				},
			},
		},
	}
}

func main() {
	if err := run(projectConfig(), os.Args[1:]); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return
		}
		fmt.Fprintln(os.Stderr, "enumgen:", err)
		os.Exit(1)
	}
}
