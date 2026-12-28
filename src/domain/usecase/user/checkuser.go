package user_use_case

import (
	"context"
	"time"

	"github.com/DemonHunter29/CheckUser/src/domain/contract"
	"github.com/DemonHunter29/CheckUser/src/domain/entity"
)

type CheckUserOutput struct {
	ID          int    `json:"id"`
	Username    string `json:"username"`
	ExpiresAt   string `json:"expiration_date"`
	ExpiresDays int    `json:"expiration_days"`
	Limit       int    `json:"limit_connections"`
	Connections int    `json:"count_connections"`
}

type CheckUserUseCase struct {
	userRepository   contract.UserRepository
	deviceRepository contract.DeviceRepository
	countConnection  contract.CountConnection
}

func NewCheckUserUseCase(
	userRepository contract.UserRepository,
	deviceRepository contract.DeviceRepository,
	countConnection contract.CountConnection,
) *CheckUserUseCase {
	return &CheckUserUseCase{
		userRepository:   userRepository,
		deviceRepository: deviceRepository,
		countConnection:  countConnection,
	}
}

func (c *CheckUserUseCase) Execute(ctx context.Context, username, deviceID string) (*CheckUserOutput, error) {
	user, err := c.userRepository.FindByUsername(ctx, username)
	if err != nil {
		return nil, err
	}

	if user.Inexistente {
		data, dias := validadeInexistente(time.Now())
		return &CheckUserOutput{
			ID:          user.ID,
			Username:    user.Username,
			ExpiresAt:   data,
			ExpiresDays: dias,
			Limit:       user.Limit,
		}, nil
	}

	device := &entity.Device{
		ID:       deviceID,
		Username: username,
	}

	// Sessões ativas (SSH + DTProto + HCP + Xray) → base do bloqueio.
	// O checkuser é chamado pós-conexão, então a sessão atual já aparece no
	// contador. Por isso usamos > (acima do limite), não >= (no limite):
	// connections == limit significa só a sessão atual → deve ser permitida.
	connections, _ := c.countConnection.ByUsername(ctx, username)

	deviceExists := c.deviceRepository.Exists(ctx, device)

	limitReached := user.Limit > 0 && connections > user.Limit && !deviceExists

	// Registra apenas o PRIMEIRO device do usuário (quando nenhum ainda está salvo).
	// Conexões subsequentes com outros device IDs não sobrescrevem o device do dono.
	deviceCount, _ := c.deviceRepository.CountByUsername(ctx, username)
	if !deviceExists && !limitReached && user.Limit > 0 && deviceCount < user.Limit {
		if err := c.deviceRepository.Save(ctx, device); err != nil {
			return nil, err
		}
	}

	if limitReached {
		// Device não registrado acima do limite: sinaliza bloqueio no app.
		connections = user.Limit + 1
	} else if deviceExists && connections > user.Limit {
		// Device registrado acima do limite: exibe 02/01 para indicar que havia
		// conflito. As sessões só são encerradas se o login tem linha própria no
		// arquivo de limites e o device é dele.
		if user.LinhaPropria && c.deviceRepository.BelongsTo(ctx, device) {
			c.countConnection.Kill(ctx, username)
		}
		connections = user.Limit + 1
	}

	data, dias := Validade(user, time.Now())

	return &CheckUserOutput{
		ID:          user.ID,
		Username:    user.Username,
		ExpiresAt:   data,
		ExpiresDays: dias,
		Limit:       user.Limit,
		Connections: connections,
	}, nil
}
