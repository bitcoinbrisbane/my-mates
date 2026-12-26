// Package usererr marks errors whose text is safe to show to the person using the app.
package usererr

type Error string

func (e Error) Error() string { return string(e) }
