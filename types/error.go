package types

type ErrorHandler interface {
	HandleError(err error, metadata map[string]interface{}) error
}
