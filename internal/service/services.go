package service

import "inspoflow/internal/auth"

type Services struct {
	Auth     *AuthService
	Users    *UserService
	Projects *ProjectService
	Models   *ModelService
}

type Repos struct {
	Users    UserRepo
	SMSCodes SMSCodeRepo
	Projects ProjectRepo
	Models   ModelRepo
}

func New(repos Repos, jwtSigner *auth.JWTSigner) *Services {
	return &Services{
		Auth:     NewAuthService(repos.Users, repos.SMSCodes, jwtSigner),
		Users:    NewUserService(repos.Users),
		Projects: NewProjectService(repos.Projects),
		Models:   NewModelService(repos.Models),
	}
}
