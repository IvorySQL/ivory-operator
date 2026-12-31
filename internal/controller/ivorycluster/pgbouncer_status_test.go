/*
 Copyright 2021 - 2023 Crunchy Data Solutions, Inc.
 Licensed under the Apache License, Version 2.0 (the "License");
 you may not use this file except in compliance with the License.
 You may obtain a copy of the License at

 http://www.apache.org/licenses/LICENSE-2.0

 Unless required by applicable law or agreed to in writing, software
 distributed under the License is distributed on an "AS IS" BASIS,
 WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
 See the License for the specific language governing permissions and
 limitations under the License.
*/

package ivorycluster

import (
	"context"
	"errors"
	"testing"

	"gotest.tools/v3/assert"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	"github.com/ivorysql/ivory-operator/internal/util"
	"github.com/ivorysql/ivory-operator/pkg/apis/ivory-operator.ivorysql.org/v1beta1"
)

type proxyObservationClient struct {
	client.Client
	getErr, patchErr, deleteErr error
	cluster                     *v1beta1.IvoryCluster
}

func (c proxyObservationClient) Get(_ context.Context, _ client.ObjectKey, obj client.Object) error {
	if c.getErr == nil {
		deploy := obj.(*appsv1.Deployment)
		deploy.OwnerReferences = []metav1.OwnerReference{
			*metav1.NewControllerRef(c.cluster, v1beta1.GroupVersion.WithKind("IvoryCluster")),
		}
		deploy.Status.Replicas = 3
	}
	return c.getErr
}

func (c proxyObservationClient) Patch(_ context.Context, obj client.Object, _ client.Patch, _ ...client.PatchOption) error {
	if c.patchErr == nil {
		obj.(*appsv1.Deployment).Status.Replicas = 4
	}
	return c.patchErr
}

func (c proxyObservationClient) Delete(context.Context, client.Object, ...client.DeleteOption) error {
	return c.deleteErr
}

func TestPGBouncerDeploymentObservation(t *testing.T) {
	assert.NilError(t, util.AddAndSetFeatureGates(""))
	scheme := runtime.NewScheme()
	assert.NilError(t, v1beta1.AddToScheme(scheme))
	failure := errors.New("deployment request failed")
	missing := apierrors.NewNotFound(appsv1.SchemeGroupVersion.WithResource("deployments").GroupResource(), "hippo-pgbouncer")

	for _, tc := range []struct {
		name                        string
		enabled                     bool
		getErr, patchErr, deleteErr error
		wantErr                     error
		replicas                    int32
		preserve                    bool
	}{
		{name: "ReadFailed", getErr: failure, wantErr: failure, replicas: 2, preserve: true},
		{name: "Missing", getErr: missing},
		{name: "DeleteFailed", deleteErr: failure, wantErr: failure, replicas: 3},
		{name: "ApplyFailed", enabled: true, patchErr: failure, wantErr: failure, replicas: 2, preserve: true},
		{name: "Applied", enabled: true, replicas: 4},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cluster := v1beta1.NewIvoryCluster()
			cluster.Name, cluster.Namespace, cluster.UID = "hippo", "ns", "uid"
			if tc.enabled {
				cluster.Spec.Proxy = &v1beta1.IvoryProxySpec{PGBouncer: &v1beta1.PGBouncerPodSpec{}}
			}
			cluster.Default()
			status := &cluster.Status.Proxy.PGBouncer
			status.Replicas, status.ReadyReplicas = 2, 1
			cluster.Status.Conditions = []metav1.Condition{{Type: v1beta1.ProxyAvailable, Status: metav1.ConditionTrue}}
			before := cluster.DeepCopy()
			r := Reconciler{Client: proxyObservationClient{
				Client: fake.NewClientBuilder().WithScheme(scheme).Build(), cluster: cluster,
				getErr: tc.getErr, patchErr: tc.patchErr, deleteErr: tc.deleteErr,
			}}
			err := r.reconcilePGBouncerDeployment(context.Background(), cluster,
				&corev1.SecretProjection{}, &corev1.ConfigMap{}, &corev1.Secret{})
			assert.Assert(t, errors.Is(err, tc.wantErr))
			assert.Equal(t, status.Replicas, tc.replicas)
			if tc.preserve {
				assert.DeepEqual(t, cluster.Status, before.Status)
			} else {
				assert.Equal(t, status.ReadyReplicas, int32(0))
				assert.Equal(t, len(cluster.Status.Conditions), 0)
			}
		})
	}
}
