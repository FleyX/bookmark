// Package bookmark embeds the same release metadata used by the web client.
package bookmark

import (
	_ "embed"
	"encoding/json"
	"errors"
	"regexp"
	"strconv"
	"strings"
)

//go:embed bookmark_front/public/static/version.json
var versions []byte

type Release struct {
	AppVersion    string `json:"appVersion"`
	PluginVersion string `json:"pluginVersion"`
}

func ReleaseVersion() (Release, error) {
	var v Release
	if json.Unmarshal(versions, &v) != nil || v.AppVersion == "" || !validPluginVersion(v.PluginVersion) {
		return Release{}, errors.New("发布资源 version.json 无效")
	}
	return v, nil
}

var pluginPattern = regexp.MustCompile(`^(0|[1-9][0-9]{0,4})(\.(0|[1-9][0-9]{0,4})){0,3}$`)

func validPluginVersion(version string) bool {
	if !pluginPattern.MatchString(version) {
		return false
	}
	positive := false
	for _, part := range strings.Split(version, ".") {
		n, err := strconv.ParseUint(part, 10, 16)
		if err != nil {
			return false
		}
		positive = positive || n > 0
	}
	return positive
}
