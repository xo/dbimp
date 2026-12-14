package arrow

// Error is the type of the errors of the package. A constant of it is a
// sentinel that a caller compares with errors.Is (D6).
type Error string

// Error satisfies the error interface.
func (e Error) Error() string { return string(e) }

const (
	// ErrInvalid wraps every error for a stream that is not valid Arrow:
	// a message that is cut short, a length that does not fit, or an offset
	// that points outside its buffer.
	ErrInvalid Error = "invalid arrow stream"
	// ErrUnsupported wraps every error for valid Arrow that the package does
	// not read: a type that Databend does not send, a dictionary, or a body
	// that is compressed.
	ErrUnsupported Error = "unsupported arrow feature"
)
