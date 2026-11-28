package main

type CLISubCommandName string

const (
	RunCLISubCommandName              CLISubCommandName = "run"
	InitCLISubCommandName             CLISubCommandName = "init"
	AccessPrivateCLISubCommandName    CLISubCommandName = "access-private"
	EncryptCLISubCommandName          CLISubCommandName = "encrypt"
	DecryptEncryptCLISubCommandName   CLISubCommandName = "decrypt"
	GenerateShareKeyCLISubCommandName CLISubCommandName = "gen-share-key"
	GetVersionCLISubCommandName       CLISubCommandName = "version"
)
