// Package errors defines structured, localization-neutral application error codes.
package errors

import (
	stderrors "errors"
	"fmt"
	"net/http"
)

// Canonical machine-readable error codes returned by the backend API.
const (
	// ErrValidation indicates request payload or query parameter validation failure.
	ErrValidation = "ERR_VALIDATION"
	// ErrUnauthorized indicates missing, expired, or invalid authentication credentials.
	ErrUnauthorized = "ERR_UNAUTHORIZED"
	// ErrForbidden indicates insufficient role or capability permissions.
	ErrForbidden = "ERR_FORBIDDEN"
	// ErrNotFound indicates the requested resource does not exist.
	ErrNotFound = "ERR_NOT_FOUND"
	// ErrConflict indicates a uniqueness or state conflict.
	ErrConflict = "ERR_CONFLICT"
	// ErrRateLimited indicates too many requests within the configured window.
	ErrRateLimited = "ERR_RATE_LIMITED"
	// ErrRegistrationDisabled indicates public registration is disabled by system policy.
	ErrRegistrationDisabled = "ERR_REGISTRATION_DISABLED"
	// ErrAccountPendingApproval indicates an account is awaiting admin approval.
	ErrAccountPendingApproval = "ERR_ACCOUNT_PENDING_APPROVAL"
	// ErrAccountDisabled indicates an account has been disabled by an administrator.
	ErrAccountDisabled = "ERR_ACCOUNT_DISABLED"
	// ErrGuestJoinDisabled indicates guest access is disabled by system policy.
	ErrGuestJoinDisabled = "ERR_GUEST_JOIN_DISABLED"
	// ErrAnonymousSoloDisabled indicates anonymous solo access is disabled by system policy.
	ErrAnonymousSoloDisabled = "ERR_ANONYMOUS_SOLO_DISABLED"
	// ErrCannotDemoteLastAdmin indicates an attempt to demote or disable the final active admin.
	ErrCannotDemoteLastAdmin = "ERR_CANNOT_DEMOTE_LAST_ADMIN"
	// ErrInvalidCredentials indicates an invalid username/email or password combination.
	ErrInvalidCredentials = "ERR_INVALID_CREDENTIALS"
	// ErrQuestionInvalid indicates an invalid question content, answer schema, or submission shape.
	ErrQuestionInvalid = "ERR_QUESTION_INVALID"
	// ErrQuizNotPublishable indicates a quiz cannot be published until it has at least one valid question.
	ErrQuizNotPublishable = "ERR_QUIZ_NOT_PUBLISHABLE"
	// ErrQuizCloneDisabled indicates duplicating a quiz is prohibited by its visibility or allow_clone policy.
	ErrQuizCloneDisabled = "ERR_QUIZ_CLONE_DISABLED"
	// ErrMediaTooLarge indicates an uploaded file exceeds the allowed byte limit.
	ErrMediaTooLarge = "ERR_MEDIA_TOO_LARGE"
	// ErrMediaUnsupportedType indicates an uploaded file uses a disallowed or mismatched MIME type.
	ErrMediaUnsupportedType = "ERR_MEDIA_UNSUPPORTED_TYPE"
	// ErrGameModeNotFound indicates an unknown or unsupported game mode identifier.
	ErrGameModeNotFound = "ERR_GAME_MODE_NOT_FOUND"
	// ErrSessionCompleted indicates an operation targeting a game session that has already finished.
	ErrSessionCompleted = "ERR_SESSION_COMPLETED"
	// ErrSessionPaused indicates a gameplay mutation attempted while the session is paused.
	ErrSessionPaused = "ERR_SESSION_PAUSED"
	// ErrSessionNotPaused indicates a resume request attempted on a session that is not paused.
	ErrSessionNotPaused = "ERR_SESSION_NOT_PAUSED"
	// ErrQuestionExpired indicates an answer submission for an expired or non-current question.
	ErrQuestionExpired = "ERR_QUESTION_EXPIRED"
	// ErrNoMatchingQuestions indicates no playable questions match the quiz or selected filter rules.
	ErrNoMatchingQuestions = "ERR_NO_MATCHING_QUESTIONS"
	// ErrPlayerEliminated indicates a survival or knockout participant with zero remaining lives attempted an action.
	ErrPlayerEliminated = "ERR_PLAYER_ELIMINATED"
	// ErrRoomNotFound indicates the requested multiplayer room does not exist.
	ErrRoomNotFound = "ERR_ROOM_NOT_FOUND"
	// ErrRoomLocked indicates the room host has locked joins for new participants.
	ErrRoomLocked = "ERR_ROOM_LOCKED"
	// ErrRoomFull indicates the room has reached its configured player capacity.
	ErrRoomFull = "ERR_ROOM_FULL"
	// ErrRoomPasscodeInvalid indicates the supplied room passcode does not match.
	ErrRoomPasscodeInvalid = "ERR_ROOM_PASSCODE_INVALID"
	// ErrLateJoinDisabled indicates joining an already running match is disallowed by room policy.
	ErrLateJoinDisabled = "ERR_LATE_JOIN_DISABLED"
	// ErrMemberKicked indicates the participant has been kicked from this room.
	ErrMemberKicked = "ERR_MEMBER_KICKED"
	// ErrRoomLANOnly indicates a room restricted to LAN clients was accessed from a non-private WAN IP.
	ErrRoomLANOnly = "ERR_ROOM_LAN_ONLY"
	// ErrRoomWANDisabled indicates WAN room hosting is currently disabled by system or admin policy.
	ErrRoomWANDisabled = "ERR_ROOM_WAN_DISABLED"
	// ErrRoomHasWANMembers indicates a public room cannot be switched to LAN-only while active WAN members remain inside.
	ErrRoomHasWANMembers = "ERR_ROOM_HAS_WAN_MEMBERS"
	// ErrInternal indicates an unexpected internal server failure.
	ErrInternal = "ERR_INTERNAL"
)

// AppError represents a structured domain or transport error suitable for i18n rendering.
type AppError struct {
	Code       string         `json:"code"`
	HTTPStatus int            `json:"-"`
	Params     map[string]any `json:"params,omitempty"`
	Err        error          `json:"-"`
}

// Error implements the standard error interface.
func (e *AppError) Error() string {
	if e == nil {
		return ""
	}
	if e.Err != nil {
		return fmt.Sprintf("%s: %v", e.Code, e.Err)
	}
	return e.Code
}

// Unwrap returns the wrapped underlying error if present.
func (e *AppError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Err
}

// New constructs a new AppError without an underlying error cause.
func New(code string, httpStatus int, params map[string]any) *AppError {
	return &AppError{
		Code:       code,
		HTTPStatus: httpStatus,
		Params:     params,
	}
}

// Wrap constructs an AppError wrapping an underlying error cause.
func Wrap(err error, code string, httpStatus int, params map[string]any) *AppError {
	return &AppError{
		Code:       code,
		HTTPStatus: httpStatus,
		Params:     params,
		Err:        err,
	}
}

// Validation creates a 400 Bad Request validation error with optional field parameters.
func Validation(params map[string]any) *AppError {
	return New(ErrValidation, http.StatusBadRequest, params)
}

// Unauthorized creates a 401 Unauthorized error with an optional specific error code.
func Unauthorized(code string) *AppError {
	if code == "" {
		code = ErrUnauthorized
	}
	return New(code, http.StatusUnauthorized, nil)
}

// Forbidden creates a 403 Forbidden error with an optional specific error code.
func Forbidden(code string, params map[string]any) *AppError {
	if code == "" {
		code = ErrForbidden
	}
	return New(code, http.StatusForbidden, params)
}

// NotFound creates a 404 Not Found error.
func NotFound(params map[string]any) *AppError {
	return New(ErrNotFound, http.StatusNotFound, params)
}

// Conflict creates a 409 Conflict error with an optional specific error code.
func Conflict(code string, params map[string]any) *AppError {
	if code == "" {
		code = ErrConflict
	}
	return New(code, http.StatusConflict, params)
}

// Internal wraps an unexpected error as a 500 Internal Server Error.
func Internal(err error) *AppError {
	return Wrap(err, ErrInternal, http.StatusInternalServerError, nil)
}

// FromError extracts an *AppError from err, returning an internal error fallback when err is unmapped.
func FromError(err error) *AppError {
	if err == nil {
		return nil
	}
	var appErr *AppError
	if stderrors.As(err, &appErr) && appErr != nil {
		if appErr.HTTPStatus == 0 {
			appErr.HTTPStatus = http.StatusInternalServerError
		}
		if appErr.Code == "" {
			appErr.Code = ErrInternal
		}
		return appErr
	}
	return Internal(err)
}

// As delegates to standard errors.As.
func As(err error, target any) bool {
	return stderrors.As(err, target)
}

// Is delegates to standard errors.Is.
func Is(err, target error) bool {
	return stderrors.Is(err, target)
}
