package model

// AdminAccount is a credential-safe account listing used by the CLI.
type AdminAccount struct {
	ID          int64
	Username    string
	TOTPEnabled bool
	CreatedAt   int64
}
