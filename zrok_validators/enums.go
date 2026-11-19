package zrok_validators

type CommandName string

const (
	StartCommandName       CommandName = "start"
	EchoCommandName        CommandName = "echo"
	HelpCommandName        CommandName = "help"
	ChatDetailsCommandName CommandName = "chat_details"

	AddCommandName     CommandName = "add"
	ListCommandName    CommandName = "list"
	StopCommandName    CommandName = "stop"
	RestartCommandName CommandName = "restart"
)

type ShareStateStatus string

const (
	NotRunningStatus ShareStateStatus = "NOT_RUNNING"
	StartingStatus   ShareStateStatus = "STARTING"
	RunningStatus    ShareStateStatus = "RUNNING"
	ErrorStatus      ShareStateStatus = "ERROR"
)
