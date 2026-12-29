package models

import "errors"

// Sentinel errors describe domain outcomes. Lower layers return them and the
// HTTP layer translates them into status codes, so no business code needs to
// know about HTTP.
var (
	ErrNotFound           = errors.New("not found")
	ErrEmailTaken         = errors.New("email already registered")
	ErrInvalidCredentials = errors.New("invalid email or password")
	ErrPollClosed         = errors.New("poll is closed")
	ErrAlreadyVoted       = errors.New("already voted")
	ErrOptionsLocked      = errors.New("options cannot change after voting has started")
	ErrLoginRequired      = errors.New("this poll requires a signed-in voter")
	ErrVoterRequired      = errors.New("missing or invalid voter token")
	ErrSlugTaken          = errors.New("slug already exists")
)

// ValidationError carries one message per invalid field.
type ValidationError struct {
	Fields map[string]string
}

func (e *ValidationError) Error() string { return "validation failed" }

// Add records a message for a field, keeping the first one reported.
func (e *ValidationError) Add(field, message string) {
	if e.Fields == nil {
		e.Fields = make(map[string]string)
	}
	if _, exists := e.Fields[field]; !exists {
		e.Fields[field] = message
	}
}

// OrNil returns nil when no field failed. It returns the error interface so
// that callers do not hit the "non-nil interface holding a nil pointer" trap.
func (e *ValidationError) OrNil() error {
	if len(e.Fields) == 0 {
		return nil
	}
	return e
}

// ErrorResponse is the JSON body of every failed request. Clients switch on
// Code and show Message.
type ErrorResponse struct {
	Error ErrorBody `json:"error"`
}

type ErrorBody struct {
	Code    string            `json:"code"`
	Message string            `json:"message"`
	Fields  map[string]string `json:"fields,omitempty"`
}

func NewErrorResponse(code, message string) ErrorResponse {
	return ErrorResponse{Error: ErrorBody{Code: code, Message: message}}
}
