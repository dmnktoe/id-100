package templates

import (
	"id-100/internal/config"
	"id-100/internal/version"
)

func GetGlobalTemplateData() map[string]interface{} {
	return map[string]interface{}{
		"GeocodingURL":   config.GetGeocodingURL(),
		"MeiliKey":       config.GetMeiliSearchKey(),
		"SentryDSN":      config.GetSentryDSN(),
		"Environment":    config.GetEnvironment(),
		"UmamiScriptURL": config.GetUmamiScriptURL(),
		"UmamiWebsiteID": config.GetUmamiWebsiteID(),
		"AppVersion":     version.Version,
		"BaseURL":        config.GetBaseURL(),
		"AssetMainCSS":   GetAssetPath("main.css"),
		"AssetMainJS":    GetAssetPath("main.js"),
	}
}

func MergeTemplateData(data map[string]interface{}) map[string]interface{} {
	global := GetGlobalTemplateData()
	for k, v := range data {
		global[k] = v
	}
	return global
}
