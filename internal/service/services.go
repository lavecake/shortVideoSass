package service

import (
	"inspoflow/internal/auth"
	"inspoflow/internal/config"
)

type Services struct {
	Auth      *AuthService
	Users     *UserService
	Projects  *ProjectService
	Episodes  *EpisodeService
	Shots     *ShotService
	Settings  *SettingService
	Models    *ModelService
	Credits   *CreditPackageService
	Payments  *PaymentsService
	Polishing *PolishingService
}

type Repos struct {
	Users    UserRepo
	SMSCodes SMSCodeRepo
	Projects ProjectRepo
	Episodes EpisodeRepo
	Shots    ShotRepo
	Settings SettingRepo
	Models   ModelRepo
	Credits  CreditPackageRepo
	Payments PaymentRepo
}

func New(repos Repos, jwtSigner *auth.JWTSigner, cfg config.Config) *Services {
	return &Services{
		Auth:     NewAuthService(repos.Users, repos.SMSCodes, jwtSigner),
		Users:    NewUserService(repos.Users),
		Projects: NewProjectService(repos.Projects, repos.Settings, repos.Episodes, repos.Shots, cfg.ParseJobCreditsCost),
		Episodes: NewEpisodeService(repos.Episodes),
		Shots: NewShotService(repos.Shots, ShotCreditsConfig{
			ImageJobCreditsCost: cfg.ShotImageJobCreditsCost,
			VideoJobCreditsCost: cfg.ShotVideoJobCreditsCost,
		}),
		Settings: NewSettingService(repos.Settings, SettingCreditsConfig{
			GenerationJobCreditsCost: cfg.SettingGenerationJobCreditsCost,
		}),
		Models:  NewModelService(repos.Models),
		Credits: NewCreditPackageService(repos.Credits),
		Payments: NewPaymentsService(repos.Payments, AlipayConfig{
			AppID:             cfg.Alipay.AppID,
			PrivateKeyPEM:     cfg.Alipay.PrivateKeyPEM,
			PublicKeyPEM:      cfg.Alipay.PublicKeyPEM,
			GatewayURL:        cfg.Alipay.GatewayURL,
			NotifyURL:         cfg.Alipay.NotifyURL,
			ReturnURL:         cfg.Alipay.ReturnURL,
			ReconcileEnabled:  cfg.Alipay.ReconcileEnabled,
			ReconcileInterval: cfg.Alipay.ReconcileInterval,
			ReconcileLimit:    cfg.Alipay.ReconcileLimit,
		}),
		Polishing: NewPolishingService(cfg.AIGC.APIKey, cfg.AIGC.BaseURL, cfg.AIGC.Model),
	}
}
