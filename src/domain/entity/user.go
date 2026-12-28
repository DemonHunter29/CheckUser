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
	// Inexistente: o login não existe ou não é de cliente. Responde como vencido.
	Inexistente bool
	// LinhaPropria: o login tem a própria linha no arquivo de limites.
	LinhaPropria bool
}

func (u *User) LimitReached(devices int) bool {
	return u.Limit <= devices
}
