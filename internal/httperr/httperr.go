package httperr

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type Code string

const (
	Unauthorized    Code = "UNAUTHORIZED"
	Forbidden       Code = "FORBIDDEN"
	NotFound        Code = "NOT_FOUND"
	ValidationError Code = "VALIDATION_ERROR"
	Conflict        Code = "CONFLICT"
	InternalError   Code = "INTERNAL_ERROR"
)

type FieldError struct {
	Field   string `json:"field"`
	Message string `json:"message"`
}

type APIError struct {
	Code    Code         `json:"code"`
	Message string       `json:"message"`
	Details []FieldError `json:"details,omitempty"`
}

func (e *APIError) Error() string {
	return string(e.Code) + ": " + e.Message
}

type envelope struct {
	Error struct {
		Code      Code         `json:"code"`
		Message   string       `json:"message"`
		Details   []FieldError `json:"details,omitempty"`
		RequestID string       `json:"requestId,omitempty"`
	} `json:"error"`
}

func Write(w http.ResponseWriter, status int, reqID string, err error) {
	var ae *APIError
	if errors.As(err, &ae) && ae != nil {
		writeJSON(w, status, reqID, *ae)
		return
	}
	if errors.Is(err, pgx.ErrNoRows) {
		writeJSON(w, http.StatusNotFound, reqID, APIError{Code: NotFound, Message: "Ресурс не найден"})
		return
	}
	writeJSON(w, http.StatusInternalServerError, reqID, APIError{Code: InternalError, Message: "Внутренняя ошибка сервера"})
}

func writeJSON(w http.ResponseWriter, status int, reqID string, ae APIError) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	var env envelope
	env.Error.Code = ae.Code
	env.Error.Message = ae.Message
	env.Error.Details = ae.Details
	if reqID != "" {
		env.Error.RequestID = reqID
	} else {
		env.Error.RequestID = uuid.NewString()
	}
	_ = json.NewEncoder(w).Encode(env)
}

func Validation(msg string, details ...FieldError) *APIError {
	return &APIError{Code: ValidationError, Message: msg, Details: details}
}

func ErrUnauthorized(msg string) *APIError {
	if msg == "" {
		msg = "Требуется авторизация"
	}
	return &APIError{Code: Unauthorized, Message: msg}
}

func ErrForbidden(msg string) *APIError {
	if msg == "" {
		msg = "Недостаточно прав"
	}
	return &APIError{Code: Forbidden, Message: msg}
}

func NotFoundMsg(msg string) *APIError {
	if msg == "" {
		msg = "Не найдено"
	}
	return &APIError{Code: NotFound, Message: msg}
}

func ConflictMsg(msg string) *APIError {
	return &APIError{Code: Conflict, Message: msg}
}

func Internal() *APIError {
	return &APIError{Code: InternalError, Message: "Внутренняя ошибка сервера"}
}
