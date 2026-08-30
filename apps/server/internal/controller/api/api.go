package api

import (
	attachmentController "vogo/internal/controller/api/attachment"
	configController "vogo/internal/controller/api/config"
	healthController "vogo/internal/controller/api/health"
	jobController "vogo/internal/controller/api/job"
)

var (
	Attachment = attachmentController.Attachment
	Config     = configController.Config
	Health     = healthController.Health
	Job        = jobController.Job
)
