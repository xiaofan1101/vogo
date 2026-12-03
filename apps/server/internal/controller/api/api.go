package api

import (
	attachmentController "vogo/internal/controller/api/attachment"
	captchaController "vogo/internal/controller/api/captcha"
	configController "vogo/internal/controller/api/config"
	contentController "vogo/internal/controller/api/content/v1"
	docsController "vogo/internal/controller/api/docs"
	healthController "vogo/internal/controller/api/health"
	jobController "vogo/internal/controller/api/job"
	memberController "vogo/internal/controller/api/member"
)

var (
	Portal     = contentController.Portal
	Attachment = attachmentController.Attachment
	Captcha    = captchaController.Captcha
	Config     = configController.Config
	Docs       = docsController.Docs
	Health     = healthController.Health
	Job        = jobController.Job
	Member     = memberController.Member
)
