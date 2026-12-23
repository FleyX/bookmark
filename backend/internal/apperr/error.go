// Package apperr classifies failures without assigning HTTP or client codes.
// Only explicitly public errors may supply a message to the client.
package apperr

import "errors"

type Kind int

const (
	System Kind = iota
	Parameter
	Business
	Authentication
	Permission
)

type public struct {
	kind    Kind
	message string
}

func (e public) Error() string { return e.message }

func Invalid(message string) error { return public{Parameter, message} }

// Rule is comparable so domain rules can also declare named constants.
type Rule string

func (e Rule) Error() string { return string(e) }

var (
	Unauthenticated error = public{Authentication, "您尚未登录"}
	Forbidden       error = public{Permission, "无权限访问"}
)

// Classify keeps diagnostic context from wrapped errors out of public messages.
func Classify(err error) (Kind, string) {
	var p public
	if errors.As(err, &p) {
		return p.kind, p.message
	}
	var rule Rule
	if errors.As(err, &rule) {
		return Business, rule.Error()
	}
	return System, ""
}
