package postgres

import (
	"inspoflow/internal/service"

	"github.com/jackc/pgx/v5/pgxpool"
)

type Repos struct {
	Users    *UserRepo
	SMSCodes *SMSCodeRepo
	Projects *ProjectRepo
	Models   *ModelRepo
}

func New(pool *pgxpool.Pool) service.Repos {
	users := &UserRepo{pool: pool}
	smsCodes := &SMSCodeRepo{pool: pool}
	projects := &ProjectRepo{pool: pool}
	models := &ModelRepo{pool: pool}

	return service.Repos{
		Users:    users,
		SMSCodes: smsCodes,
		Projects: projects,
		Models:   models,
	}
}
