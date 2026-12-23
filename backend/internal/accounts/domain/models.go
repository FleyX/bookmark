package domain

import "time"

type User struct {
	ID    int64
	Admin bool
}

type Profile struct {
	ID         int64
	GitHubID   int64
	Username   string
	Email      string
	NewEmail   string
	Icon       string
	NoPassword bool
	Created    int64
	LastLogin  int64
	Version    int
	Status     int
	Active     time.Time
	Admin      bool
}

// Keep the management projection separate from Profile. It must never include
// credentials, even as placeholders.
type ManagedUser struct {
	ID        int64
	Username  string
	Email     string
	Icon      string
	Created   int64
	LastLogin int64
	Status    int
	Admin     bool
}

type UserPage struct {
	Total int64
	List  []ManagedUser
}

type UserDetail struct {
	ManagedUser
	Bookmarks int64
}

type Announcement struct {
	ID      int64
	Title   string
	Content *string
	Read    int64
}

type Identity struct {
	ID           int64
	Login, Email string
}

type Login struct {
	ID      int64
	Hash    string
	Enabled bool
}

type NewAccount struct {
	Name, Email, Hash string
	Admin             bool
	GitHubID          int64
}
