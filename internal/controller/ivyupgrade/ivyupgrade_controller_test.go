// Copyright 2021 - 2023 Crunchy Data Solutions, Inc.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package ivyupgrade

import (
	"context"
	"errors"
	"testing"

	"gotest.tools/v3/assert"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/runtime"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	"github.com/ivorysql/ivory-operator/internal/initialize"
	"github.com/ivorysql/ivory-operator/pkg/apis/ivory-operator.ivorysql.org/v1beta1"
)

type upgradeWriteClient struct {
	client.Client
	applyErr, deleteErr error
	deletes             int
}

func (c *upgradeWriteClient) Patch(context.Context, client.Object, client.Patch, ...client.PatchOption) error {
	return c.applyErr
}

func (c *upgradeWriteClient) Delete(context.Context, client.Object, ...client.DeleteOption) error {
	c.deletes++
	if c.deletes == 1 {
		return c.deleteErr
	}
	return nil
}

func TestUpgradeEndpointCleanup(t *testing.T) {
	scheme := runtime.NewScheme()
	assert.NilError(t, clientgoscheme.AddToScheme(scheme))
	assert.NilError(t, v1beta1.AddToScheme(scheme))

	upgrade := &v1beta1.IvyUpgrade{}
	upgrade.Namespace, upgrade.Name = "ns", "upgrade"
	upgrade.Spec.IvoryClusterName = "hippo"
	upgrade.Spec.FromIvoryVersion, upgrade.Spec.ToIvoryVersion = 14, 15
	upgrade.Spec.Image = initialize.Pointer("upgrade-image")

	cluster := v1beta1.NewIvoryCluster()
	cluster.Namespace, cluster.Name = upgrade.Namespace, upgrade.Spec.IvoryClusterName
	cluster.Annotations = map[string]string{AnnotationAllowUpgrade: upgrade.Name}
	cluster.Spec.Shutdown = initialize.Pointer(true)
	cluster.Spec.PostgresVersion = 14
	cluster.Status.StartupInstance = "primary"

	primary := &appsv1.StatefulSet{}
	primary.Namespace, primary.Name = cluster.Namespace, cluster.Status.StartupInstance
	primary.Labels = map[string]string{LabelCluster: cluster.Name, LabelInstance: primary.Name}
	primary.Spec.Template.Spec.Containers = []corev1.Container{{Name: ContainerDatabase}}
	first := &corev1.Endpoints{}
	first.Namespace, first.Name = cluster.Namespace, "first"
	first.Labels = map[string]string{LabelCluster: cluster.Name, LabelPatroni: "scope"}
	second := first.DeepCopy()
	second.Name = "second"

	writes := &upgradeWriteClient{Client: fake.NewClientBuilder().WithScheme(scheme).
		WithObjects(upgrade, cluster, primary, first, second).Build()}
	r := IvyUpgradeReconciler{Client: writes, Scheme: scheme}
	req := ctrl.Request{NamespacedName: client.ObjectKeyFromObject(upgrade)}
	ctx := context.Background()

	writes.applyErr = errors.New("job apply failed")
	_, err := r.Reconcile(ctx, req)
	assert.ErrorIs(t, err, writes.applyErr)
	assert.Equal(t, writes.deletes, 0)

	writes.applyErr = nil
	writes.deleteErr = errors.New("endpoint delete failed")
	_, err = r.Reconcile(ctx, req)
	assert.ErrorIs(t, err, writes.deleteErr)
	assert.Equal(t, writes.deletes, 1)

	writes.deleteErr, writes.deletes = nil, 0
	result, err := r.Reconcile(ctx, req)
	assert.NilError(t, err)
	assert.Equal(t, writes.deletes, 2)
	assert.Assert(t, result.Requeue)
}
