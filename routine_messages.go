package main

import "time"

type ShareRoutineMessage struct {
	runAttempt uint
	error      error
	message    string
	timestamp  uint
}

func NewShareRoutineMessageError(runAttempt uint, err error) ShareRoutineMessage {
	return ShareRoutineMessage{
		runAttempt: runAttempt,
		error:      err,
		timestamp:  uint(time.Now().Unix()),
	}
}

func NewShareRoutineMessageSuccess(runAttempt uint, message string) ShareRoutineMessage {
	return ShareRoutineMessage{
		runAttempt: runAttempt,
		message:    message,
		timestamp:  uint(time.Now().Unix()),
	}
}

type RunAttemptMessageFactory struct {
	runAttempt uint
}

func (f RunAttemptMessageFactory) NewError(err error) ShareRoutineMessage {
	return NewShareRoutineMessageError(f.runAttempt, err)
}

func (f RunAttemptMessageFactory) NewSuccess(message string) ShareRoutineMessage {
	return NewShareRoutineMessageSuccess(f.runAttempt, message)
}
