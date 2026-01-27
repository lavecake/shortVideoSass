package postgres

import (
	"inspoflow/internal/service"

	"github.com/jackc/pgx/v5/pgxpool"
)

type Repos struct {
	Users    *UserRepo
	SMSCodes *SMSCodeRepo
	Projects *ProjectRepo
	Episodes *EpisodeRepo
	Shots    *ShotRepo
	Settings *SettingRepo
	Models   *ModelRepo
	Credits  *CreditPackageRepo
	Payments *PaymentRepo
}

func New(pool *pgxpool.Pool) service.Repos {
	users := &UserRepo{pool: pool}
	smsCodes := &SMSCodeRepo{pool: pool}
	projects := &ProjectRepo{pool: pool}
	episodes := &EpisodeRepo{pool: pool}
	shots := &ShotRepo{pool: pool}
	settings := &SettingRepo{pool: pool}
	models := &ModelRepo{pool: pool}
	credits := &CreditPackageRepo{pool: pool}
	payments := &PaymentRepo{pool: pool}

	return service.Repos{
		Users:    users,
		SMSCodes: smsCodes,
		Projects: projects,
		Episodes: episodes,
		Shots:    shots,
		Settings: settings,
		Models:   models,
		Credits:  credits,
		Payments: payments,
	}
}
