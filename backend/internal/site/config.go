// Package site coordinates deployed site settings, plugin packaging and background jobs.
package site

import "context"

type ConfigReader func(context.Context) (map[string]string, error)

// PublicConfig uses the deployed release and login provider even if migrated
// settings still contain an earlier plugin version or client ID.
func (read ConfigReader) PublicConfig(ctx context.Context, pluginVersion, githubClientID string) (map[string]string, error) {
	values, err := read(ctx)
	if err != nil {
		return nil, err
	}
	values["pluginVersion"] = pluginVersion
	values["githubClientId"] = githubClientID
	return values, nil
}
