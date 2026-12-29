package core

import (
	"errors"
	"fmt"
)

// InputError é o único erro cuja mensagem chega ao agente.
type InputError struct{ Message string }

func (e InputError) Error() string { return e.Message }

func Invalid(format string, args ...any) error { return InputError{fmt.Sprintf(format, args...)} }

var ErrDenied = errors.New("ferramenta inexistente ou não permitida para este agente")
