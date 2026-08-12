package api

import (
	configController "vogo/internal/controller/api/config"
	jobController "vogo/internal/controller/api/job"
)

var (
	Config = configController.Config
	Job    = jobController.Job
)
