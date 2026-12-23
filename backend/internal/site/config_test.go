package site

import (
	"context"
	"maps"
	"testing"
)

func TestDeployedConfigOverridesMigratedValues(t *testing.T) {
	read := ConfigReader(func(context.Context) (map[string]string, error) {
		return map[string]string{"pluginVersion": "old", "githubClientId": "stale", "other": "preserved"}, nil
	})
	for _, clientID := range []string{"", "configured"} {
		values, err := read.PublicConfig(t.Context(), "1.2.0", clientID)
		if err != nil || !maps.Equal(values, map[string]string{"pluginVersion": "1.2.0", "githubClientId": clientID, "other": "preserved"}) {
			t.Fatal(values, err)
		}
	}
}
