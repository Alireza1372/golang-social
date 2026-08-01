package mailer

import "embed"

const (
	FromName            = "GopherSocial"
	maxRetries          = 3
	UserWelcomeTemplate = "user_invitation.tmpl"
)

var FS embed.FS

type Client interface {
	Send(templateFile, username string, email string, data any, isSandbox bool) (int, error)
}
