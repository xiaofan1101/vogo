package system

type OpenAPIScope struct {
	JobId int64 `json:"jobId,string"`
}

type OpenAPIScopeInput struct {
	JobId int64 `json:"jobId" v:"min:0#openapi.job_id_invalid"`
}
