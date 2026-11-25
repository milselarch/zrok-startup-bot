package main

import (
	"fmt"
	"strings"
	"time"
)

type ShareRoutineMessage struct {
	runAttempt uint
	error      error
	message    string
	timestamp  uint
}

func (m ShareRoutineMessage) String() string {
	parts := make([]string, 0, 2)
	if m.message != "" {
		parts = append(parts, m.message)
	}
	if m.error != nil {
		parts = append(parts, fmt.Sprintf("error: %v", m.error))
	}

	body := "<empty>"
	if len(parts) > 0 {
		body = strings.Join(parts, "; ")
	}

	return fmt.Sprintf(
		"[attempt=%d] %s",
		m.runAttempt, body,
	)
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
