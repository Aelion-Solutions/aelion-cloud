package common

// ServiceError carries the TS ServiceResult { error, code } pair. Handlers map
// codes to HTTP statuses exactly like the TS handleServiceResult helpers.
type ServiceError struct {
	Code    string
	Message string
}

func (e *ServiceError) Error() string {
	if e == nil {
		return ""
	}
	return e.Message
}

// AsError converts a *ServiceError to the error interface without boxing a
// typed nil (which would make `err != nil` true while err.Error() panics).
func AsError(e *ServiceError) error {
	if e == nil {
		return nil
	}
	return e
}

// Err builds a ServiceError (ports serviceError(error, code)).
func Err(message, code string) *ServiceError {
	return &ServiceError{Code: code, Message: message}
}
