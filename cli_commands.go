package main

type CLISubCommandName string

const (
	RunCLISubCommandName            CLISubCommandName = "run"
	AccessPrivateCLISubCommandName  CLISubCommandName = "access-private"
	EncryptCLISubCommandName        CLISubCommandName = "encrypt"
	DecryptEncryptCLISubCommandName CLISubCommandName = "decrypt"
)
