package lockscreen

import (
	lockscreenv1 "vogo/api/admin/system/lockscreen/v1"
	"vogo/internal/model"
)

func mapLockScreenSettings(settings model.LockScreenSettings) lockscreenv1.Settings {
	return lockscreenv1.Settings{
		Mode: settings.Mode, Color: settings.Color, PlayMode: settings.PlayMode,
		ImageId: settings.ImageId, IntervalSeconds: settings.IntervalSeconds,
	}
}

func mapLockScreenImages(images []model.LockScreenImage) []lockscreenv1.Image {
	items := make([]lockscreenv1.Image, 0, len(images))
	for _, image := range images {
		items = append(items, lockscreenv1.Image{Id: image.Id, Name: image.Name, Source: image.Source, Url: image.Url, ExpiresAt: image.ExpiresAt})
	}
	return items
}
