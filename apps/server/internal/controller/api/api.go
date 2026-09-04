package api

import (
	attachmentController "vogo/internal/controller/api/attachment"
	configController "vogo/internal/controller/api/config"
	docsController "vogo/internal/controller/api/docs"
	healthController "vogo/internal/controller/api/health"
	jobController "vogo/internal/controller/api/job"
	memberController "vogo/internal/controller/api/member"
)

var (
	Attachment = attachmentController.Attachment
	Config     = configController.Config
	Docs       = docsController.Docs
	Health     = healthController.Health
	Job        = jobController.Job
	Member     = memberController.Member
)
