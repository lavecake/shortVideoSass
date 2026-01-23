package service

import "inspoflow/internal/auth"

type Services struct {
	Auth     *AuthService
	Users    *UserService
	Projects *ProjectService
	Episodes *EpisodeService
	Shots    *ShotService
	Models   *ModelService
}

type Repos struct {
	Users    UserRepo
	SMSCodes SMSCodeRepo
	Projects ProjectRepo
	Episodes EpisodeRepo
	Shots    ShotRepo
	Models   ModelRepo
}

func New(repos Repos, jwtSigner *auth.JWTSigner) *Services {
	return &Services{
		Auth:     NewAuthService(repos.Users, repos.SMSCodes, jwtSigner),
		Users:    NewUserService(repos.Users),
		Projects: NewProjectService(repos.Projects),
		Episodes: NewEpisodeService(repos.Episodes),
		Shots:    NewShotService(repos.Shots),
		Models:   NewModelService(repos.Models),
	}
}
