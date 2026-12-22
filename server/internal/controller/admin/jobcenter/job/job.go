package job

import (
	jobv1 "vogo/api/admin/jobcenter/job/v1"
	jobmodel "vogo/internal/model/jobcenter"
)

func toAPIDependencies(items []jobmodel.JobDependencyInput) []jobv1.DependencyInput {
	result := make([]jobv1.DependencyInput, 0, len(items))
	for _, item := range items {
		result = append(result, jobv1.DependencyInput{JobId: item.JobId, Condition: item.Condition})
	}
	return result
}

func toModelDependencies(items []jobv1.DependencyInput) []jobmodel.JobDependencyInput {
	result := make([]jobmodel.JobDependencyInput, 0, len(items))
	for _, item := range items {
		result = append(result, jobmodel.JobDependencyInput{JobId: item.JobId, Condition: item.Condition})
	}
	return result
}

func toModelSecretParams(items []jobv1.SecretParamInput) []jobmodel.JobSecretParamInput {
	result := make([]jobmodel.JobSecretParamInput, 0, len(items))
	for _, item := range items {
		result = append(result, jobmodel.JobSecretParamInput{Name: item.Name, Value: item.Value})
	}
	return result
}
