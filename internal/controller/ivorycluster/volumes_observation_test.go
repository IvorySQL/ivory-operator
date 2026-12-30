package ivorycluster

import (
	"context"
	"errors"
	"testing"

	"gotest.tools/v3/assert"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/ivorysql/ivory-operator/pkg/apis/ivory-operator.ivorysql.org/v1beta1"
)

type claimListClient struct {
	client.Client
	items []corev1.PersistentVolumeClaim
	err   error
}

func (c *claimListClient) List(_ context.Context, list client.ObjectList, _ ...client.ListOption) error {
	list.(*corev1.PersistentVolumeClaimList).Items = c.items
	return c.err
}

func TestResizeConditionAcrossListFailure(t *testing.T) {
	ctx := context.Background()
	cluster := &v1beta1.IvoryCluster{}
	cluster.Name = "example"
	c := &claimListClient{items: []corev1.PersistentVolumeClaim{{}}}
	c.items[0].Status.Conditions = []corev1.PersistentVolumeClaimCondition{{
		Type:   corev1.PersistentVolumeClaimResizing,
		Status: corev1.ConditionTrue,
	}}
	r := Reconciler{Client: c}

	_, err := r.observePersistentVolumeClaims(ctx, cluster)
	assert.NilError(t, err)
	assert.Equal(t, len(cluster.Status.Conditions), 1)
	previous := cluster.Status.Conditions[0]
	assert.Equal(t, previous.Type, v1beta1.PersistentVolumeResizing)
	assert.Equal(t, previous.Status, metav1.ConditionTrue)

	c.items, c.err = nil, errors.New("list unavailable")
	_, err = r.observePersistentVolumeClaims(ctx, cluster)
	assert.Assert(t, errors.Is(err, c.err))
	assert.DeepEqual(t, cluster.Status.Conditions, []metav1.Condition{previous})

	c.err = nil
	_, err = r.observePersistentVolumeClaims(ctx, cluster)
	assert.NilError(t, err)
	assert.Equal(t, len(cluster.Status.Conditions), 0)
}
