package zrok_validators

type CommandName string

const (
	StartCommandName       CommandName = "start"
	EchoCommandName        CommandName = "echo"
	HelpCommandName        CommandName = "help"
	ChatDetailsCommandName CommandName = "chat_details"

	AddCommandName    CommandName = "add"
	ListCommandName   CommandName = "list"
	EditCommandName   CommandName = "edit"
	DeleteCommandName CommandName = "delete"
	ReloadCommandName CommandName = "reload"
)

type ShareState string

const (
	NotRunning ShareState = "NOT_RUNNING"
	Starting   ShareState = "STARTING"
	Running    ShareState = "RUNNING"
	Error      ShareState = "ERROR"
)
