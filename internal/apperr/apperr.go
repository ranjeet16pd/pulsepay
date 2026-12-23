package apperr

import (
	"errors"
	"net/http"
)

type Error struct {
	Status int
	Code   string
	Msg    string
}

func (e *Error) Error() string { return e.Msg }

func New(status int, code, msg string) error {
	return &Error{Status: status, Code: code, Msg: msg}
}

func BadRequest(msg string) error {
	return New(http.StatusBadRequest, "bad_request", msg)
}

func NotFound(msg string) error {
	return New(http.StatusNotFound, "not_found", msg)
}

func Conflict(msg string) error {
	return New(http.StatusConflict, "conflict", msg)
}

func Status(err error) (int, string, string) {
	var e *Error
	if errors.As(err, &e) {
		return e.Status, e.Code, e.Msg
	}
	return http.StatusInternalServerError, "internal", "internal error"
}
