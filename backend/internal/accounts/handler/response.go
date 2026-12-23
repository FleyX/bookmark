package handler

import (
	"time"

	"github.com/FleyX/bookmark/internal/accounts/service"
)

type Profile struct {
	ID         int64  `json:"userId"`
	GitHubID   int64  `json:"githubId,string"`
	Username   string `json:"username"`
	Email      string `json:"email"`
	NewEmail   string `json:"newEmail"`
	Icon       string `json:"icon"`
	NoPassword bool   `json:"noPassword"`
	Password   string `json:"password"` // Compatibility key only. Never serialize credentials.
	Created    int64  `json:"createTime,string"`
	LastLogin  int64  `json:"lastLoginTime,string"`
	Version    int    `json:"version"`
	Status     int    `json:"status"`
	Active     string `json:"lastActiveTime"`
	Admin      bool   `json:"isAdmin"`
}

// Keep the management projection separate from Profile. It must never include
// credentials, even as placeholders.
type ManagedUser struct {
	ID        int64  `json:"userId"`
	Username  string `json:"username"`
	Email     string `json:"email"`
	Icon      string `json:"icon"`
	Created   int64  `json:"createTime,string"`
	LastLogin int64  `json:"lastLoginTime,string"`
	Status    int    `json:"status"`
	Admin     bool   `json:"isAdmin"`
}

type UserPage struct {
	Total int64         `json:"total,string"`
	List  []ManagedUser `json:"list"`
}

type UserDetail struct {
	ManagedUser
	Bookmarks int64 `json:"bookmarkCount,string"`
}

type Announcement struct {
	ID      int64   `json:"notifyAnnounceId"`
	Title   string  `json:"title"`
	Content *string `json:"content"`
	Read    int64   `json:"readDate,string"`
}

func profile(p service.Profile) Profile {
	return Profile{ID: p.ID, GitHubID: p.GitHubID, Username: p.Username, Email: p.Email, NewEmail: p.NewEmail, Icon: p.Icon,
		NoPassword: p.NoPassword, Created: p.Created, LastLogin: p.LastLogin, Version: p.Version, Status: p.Status, Active: p.Active.Format(time.DateTime), Admin: p.Admin}
}

func userPage(p service.UserPage) UserPage {
	list := make([]ManagedUser, len(p.List))
	for i, u := range p.List {
		list[i] = ManagedUser(u)
	}
	return UserPage{Total: p.Total, List: list}
}

func announcements(items []service.Announcement) []Announcement {
	list := make([]Announcement, len(items))
	for i, item := range items {
		list[i] = Announcement(item)
	}
	return list
}
