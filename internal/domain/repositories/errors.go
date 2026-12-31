package repositories

import "errors"

var ErrDuplicateCause = errors.New("duplicate cause")

type ValidationError struct{ Code string }

func (e *ValidationError) Error() string { return e.Code }
