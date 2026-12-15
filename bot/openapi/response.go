package openapi

import "fmt"

type Response interface {
	Unmarshal([]byte) error
}

type ErrorResponse struct {
	ErrCode int64  `json:"err_code"`
	Code    int64  `json:"code"`
	Message string `json:"message"`
	TraceID string `json:"trace_id"`
}

func (e *ErrorResponse) ErrorCode() int64 {
	if e.ErrCode != 0 {
		return e.ErrCode
	}
	return e.Code
}

func (e *ErrorResponse) Error() error {
	code := e.ErrorCode()
	if e.TraceID != "" {
		return &apiError{code: code, message: e.Message, traceID: e.TraceID}
	}
	return &apiError{code: code, message: e.Message}
}

type apiError struct {
	code    int64
	message string
	traceID string
}

func (e *apiError) Error() string {
	if e.traceID != "" {
		return fmt.Sprintf("%d %s (trace_id: %s)", e.code, e.message, e.traceID)
	}
	return fmt.Sprintf("%d %s", e.code, e.message)
}
