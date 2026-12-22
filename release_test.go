package bookmark

import "testing"

func TestPluginVersion(t *testing.T) {
	for _, version := range []string{"", "0.0", "01.2", "1.65536", "1.2.3.4.5"} {
		if validPluginVersion(version) {
			t.Errorf("accepted invalid version %q", version)
		}
	}
	for _, version := range []string{"1", "1.2.0", "0.0.0.65535"} {
		if !validPluginVersion(version) {
			t.Errorf("rejected valid version %q", version)
		}
	}
}
