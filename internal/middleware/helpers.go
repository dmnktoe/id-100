package middleware

import "id-100/internal/templates"

func mergeTemplateData(data map[string]interface{}) map[string]interface{} {
	return templates.MergeTemplateData(data)
}
