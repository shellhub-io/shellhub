package services

import (
	"github.com/shellhub-io/shellhub/pkg/api/requests"
	"github.com/shellhub-io/shellhub/pkg/models"
)

func deviceInfoFromRequest(info *requests.DeviceInfo) *models.DeviceInfo {
	if info == nil {
		return nil
	}

	converted := models.DeviceInfo(*info)

	return &converted
}

func registeredInfoFromRequest(info *requests.DeviceInfo) *models.RegisteredDeviceInfo {
	if info == nil {
		return nil
	}

	return &models.RegisteredDeviceInfo{
		ID:         info.ID,
		PrettyName: info.PrettyName,
		Version:    info.Version,
		Arch:       info.Arch,
		Platform:   info.Platform,
	}
}
