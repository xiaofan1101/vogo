package v1

import (
	smsapi "vogo/api/admin/sms"
)

type Item struct {
	smsapi.AuditInfo
	Id                 int64  `json:"id,string"`
	Code               string `json:"code"`
	Name               string `json:"name"`
	Content            string `json:"content"`
	ProviderTemplateId string `json:"providerTemplateId"`
	Signature          string `json:"signature"`
	Status             int    `json:"status"`
	Remark             string `json:"remark"`
}

type Fields struct {
	Code               string `json:"code" v:"required|max-length:64#sms.template_code_required|sms.template_code_too_long"`
	Name               string `json:"name" v:"required|max-length:128#sms.template_name_required|sms.template_name_too_long"`
	Content            string `json:"content" v:"required|max-length:1000#sms.template_content_required|sms.template_content_too_long"`
	ProviderTemplateId string `json:"providerTemplateId" v:"max-length:128#sms.provider_template_id_too_long"`
	Signature          string `json:"signature" v:"max-length:64#sms.signature_too_long"`
	Status             int    `json:"status" d:"1" v:"in:1,2#sms.template_status_invalid"`
	Remark             string `json:"remark" v:"max-length:500#common.remark_too_long"`
}
