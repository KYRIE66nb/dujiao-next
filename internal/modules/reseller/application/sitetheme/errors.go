package sitetheme

import "errors"

// ErrNothingToRollback 表示还没有可回退的上一版风格。
var ErrNothingToRollback = errors.New("reseller theme has no previous version")

// ErrRevisionConflict 表示编辑页看到的内容已经过期，需要载入最新内容后再操作。
var ErrRevisionConflict = errors.New("reseller theme was changed elsewhere")

// ValidationError 携带 i18n key 与参数，由 HTTP 层翻译成具体提示。
type ValidationError struct {
	Key  string
	Args []interface{}
}

func (e *ValidationError) Error() string { return e.Key }

func invalid(key string, args ...interface{}) error {
	return &ValidationError{Key: key, Args: args}
}
