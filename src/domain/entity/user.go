package entity

import "time"

type User struct {
	ID        int
	Username  string
	ExpiresAt time.Time
	Limit     int
	// Data exibida ao cliente (AAAA-MM-DD) e fuso, do SSHorizon; vazios se não vale.
	ExibeData string
	ExibeFuso string
}

func (u *User) LimitReached(devices int) bool {
	return u.Limit <= devices
}
