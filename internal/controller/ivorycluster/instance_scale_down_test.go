package ivorycluster

import (
	"testing"

	"gotest.tools/v3/assert"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/ivorysql/ivory-operator/internal/naming"
)

func TestPodsToKeepPrimaryRoles(t *testing.T) {
	pod := func(name, role string) corev1.Pod {
		return corev1.Pod{ObjectMeta: metav1.ObjectMeta{
			Name: name,
			Labels: map[string]string{
				naming.LabelInstanceSet: "data",
				naming.LabelRole:        role,
			},
		}}
	}

	for _, role := range []string{"primary", "master"} {
		t.Run(role, func(t *testing.T) {
			pods := []corev1.Pod{pod("first", "replica"), pod("second", role)}
			keep := podsToKeep(pods, map[string]int{"data": 1})
			assert.Equal(t, len(keep), 1)
			assert.Equal(t, keep[0].Name, "second")

			assert.Equal(t, len(podsToKeep(pods, map[string]int{"data": 0})), 0)
			assert.Equal(t, len(podsToKeep(pods, nil)), 0)
		})
	}
}
