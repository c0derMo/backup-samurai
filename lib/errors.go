package lib

type HandledHandlerError struct {
	Message string
}

func (e *HandledHandlerError) Error() string {
	return e.Message
}
