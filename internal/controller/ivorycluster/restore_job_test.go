package ivorycluster

import (
	"context"
	"strings"
	"testing"

	"gotest.tools/v3/assert"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/ivorysql/ivory-operator/pkg/apis/ivory-operator.ivorysql.org/v1beta1"
)

type restoreJobClient struct {
	client.Client
	scheme  *runtime.Scheme
	command []string
}

func (c *restoreJobClient) Scheme() *runtime.Scheme { return c.scheme }

func (c *restoreJobClient) Patch(_ context.Context, obj client.Object, _ client.Patch, _ ...client.PatchOption) error {
	c.command = obj.(*batchv1.Job).Spec.Template.Spec.Containers[0].Command
	return nil
}

func TestRestoreJobTargetAction(t *testing.T) {
	scheme := runtime.NewScheme()
	assert.NilError(t, v1beta1.AddToScheme(scheme))

	for _, tc := range []struct {
		name    string
		options []string
		promote bool
	}{
		{"TimelineOnly", []string{"--target-timeline=latest"}, false},
		{"NamedTarget", []string{"--type=name", "--target=checkpoint", "--target-timeline=latest"}, true},
		{"CombinedOptions", []string{"--type=name --target checkpoint"}, true},
		{"SeparateValue", []string{"--type=name", "--target", "checkpoint"}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := &restoreJobClient{scheme: scheme}
			r := Reconciler{Client: c}
			cluster := &v1beta1.IvoryCluster{}
			cluster.Name = "example"
			cluster.Default()
			source := &v1beta1.IvoryClusterDataSource{RepoName: "repo1", Options: tc.options}
			err := r.reconcileRestoreJob(context.Background(), cluster, nil, &corev1.PersistentVolumeClaim{},
				nil, nil, source, "instance", "set", "hash", "db")
			assert.NilError(t, err)
			command := strings.Join(c.command, " ")
			assert.Assert(t, strings.Contains(command, strings.Join(tc.options, " ")))
			assert.Equal(t, strings.Contains(command, "--target-action=promote"), tc.promote)
		})
	}
}
