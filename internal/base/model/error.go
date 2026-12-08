// Package model 은 licnt 의 도메인 타입과 오류 코드를 담는다.
package model

import "errors"

// Code 는 오류 코드이다. 03 의 "응답 코드" 표와 같다.
type Code string

// 오류 코드.
const (
	CodeBadRequest        Code = "BAD_REQUEST"
	CodeUnauthorized      Code = "UNAUTHORIZED"
	CodePermissionDenied  Code = "PERMISSION_DENIED"
	CodeSiteNotFound      Code = "SITE_NOT_FOUND"
	CodePayloadTooLarge   Code = "PAYLOAD_TOO_LARGE"
	CodeRateLimited       Code = "RATE_LIMITED"
	CodeNotWriter         Code = "NOT_WRITER"
	CodeReplicationFailed Code = "REPLICATION_FAILED"
	CodeStoreUnavailable  Code = "STORE_UNAVAILABLE"
	CodeInternal          Code = "INTERNAL_ERROR"
)

// Error 는 오류 코드를 가진 오류이다. Message 는 호출한 쪽에 보여도 되는 문구이고, Err 는 로그에만 남기는 원인이다.
type Error struct {
	Code    Code
	Message string
	Err     error
}

// NewError 는 코드, 문구, 원인(없으면 nil)으로 오류를 만든다.
func NewError(code Code, message string, cause error) *Error {
	return &Error{Code: code, Message: message, Err: cause}
}

func (e *Error) Error() string {
	if e.Err != nil {
		return string(e.Code) + ": " + e.Message + ": " + e.Err.Error()
	}
	return string(e.Code) + ": " + e.Message
}

// Unwrap 은 원인을 돌려준다.
func (e *Error) Unwrap() error { return e.Err }

// Is 는 코드가 같은 *Error 와 같다고 본다. errors.Is(err, model.ErrSiteNotFound) 처럼 쓴다.
func (e *Error) Is(target error) bool {
	t, ok := target.(*Error)
	return ok && t.Code == e.Code
}

// 비교에 쓰는 오류.
var (
	ErrSiteNotFound = &Error{Code: CodeSiteNotFound, Message: "site not found"}
	ErrNotWriter    = &Error{Code: CodeNotWriter, Message: "not the writer"}
)

// CodeOf 는 오류의 코드를 돌려준다. 코드가 없는 오류는 CodeInternal 이다. err 가 nil 이면 빈 값이다.
func CodeOf(err error) Code {
	if err == nil {
		return ""
	}
	if e, ok := errors.AsType[*Error](err); ok {
		return e.Code
	}
	return CodeInternal
}
