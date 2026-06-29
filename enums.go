package main

type commandName string

const (
	StartCommandName  commandName = "start"
	EchoCommandName   commandName = "echo"
	HelpCommandName   commandName = "help"
	AddCommandName    commandName = "add"
	ListCommandName   commandName = "list"
	EditCommandName   commandName = "edit"
	DeleteCommandName commandName = "delete"
	ReloadCommandName commandName = "reload"
)

type shareState string

const (
	NotRunning shareState = "NOT_RUNNING"
	Starting   shareState = "STARTING"
	Running    shareState = "RUNNING"
	Error      shareState = "ERROR"
)
