package swarm

import (
	"strings"
	"testing"

	"github.com/moby/moby/api/types/swarm"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestServiceImageRefreshReference(t *testing.T) {
	oldDigest := "sha256:" + strings.Repeat("a", 64)
	for _, tt := range []struct {
		name, configured, running, want string
	}{
		{"floating tag", "app:stable", "docker.io/library/app:stable@" + oldDigest, "app:stable"},
		{"explicit digest pin", "app:stable@" + oldDigest, "app:stable@" + oldDigest, ""},
		{"outdated declaration", "app:next", "app:stable@" + oldDigest, ""},
		{"legacy without trustworthy tag provenance", "", "app:stable@" + oldDigest, ""},
		{"known floating reference in current spec", "", "app:stable", "app:stable"},
		{"tag containing a registry port", "example.test:5000/team/app:stable", "example.test:5000/team/app:stable@" + oldDigest, "example.test:5000/team/app:stable"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			spec := swarm.ServiceSpec{
				Annotations:  swarm.Annotations{Labels: map[string]string{"com.docker.stack.image": tt.configured}},
				TaskTemplate: swarm.TaskSpec{ContainerSpec: &swarm.ContainerSpec{Image: tt.running}},
			}
			got, err := serviceImageRefreshReference(spec)
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}
