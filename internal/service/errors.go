package service

import "errors"

var (
	ErrNotAllowed = errors.New("not allowed")
	ErrDeleteAdoptedShotVideoNotAllowed = errors.New("adopted video cannot be deleted")
	ErrDeleteSelectedSettingImageNotAllowed = errors.New("selected image cannot be deleted")
)
