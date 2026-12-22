package core

import "github.com/castrowithcee/qatlas-kit/output"

// Error is a request that the machine or the relay does not allow, with what the person can do about it.
type Error struct {
	Code     output.Code `json:"code"`
	Message  string      `json:"message"`
	NextStep string      `json:"next_step"`
	// Reason tells the kind of a refusal apart where a surface words it itself.
	Reason string `json:"reason,omitempty"`
}

func (e *Error) Error() string { return e.Message }
