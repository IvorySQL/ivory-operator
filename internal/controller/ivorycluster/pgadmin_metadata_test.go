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
	"testing"

	"gotest.tools/v3/assert"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/ivorysql/ivory-operator/internal/naming"
	"github.com/ivorysql/ivory-operator/pkg/apis/ivory-operator.ivorysql.org/v1beta1"
)

type pgAdminClaimClient struct {
	client.Client
	scheme *runtime.Scheme
}

func (c pgAdminClaimClient) Scheme() *runtime.Scheme { return c.scheme }

func (pgAdminClaimClient) Patch(context.Context, client.Object, client.Patch, ...client.PatchOption) error {
	return nil
}

func TestPGAdminDataVolumeMetadata(t *testing.T) {
	scheme := runtime.NewScheme()
	assert.NilError(t, v1beta1.AddToScheme(scheme))
	r := Reconciler{Client: pgAdminClaimClient{scheme: scheme}}
	cluster := v1beta1.NewIvoryCluster()
	cluster.Namespace, cluster.Name = "ns", "hippo"
	cluster.Spec.Metadata = &v1beta1.Metadata{
		Labels:      map[string]string{"team": "ops", "component": "cluster"},
		Annotations: map[string]string{"keep": "yes", "scope": "cluster"},
	}
	cluster.Spec.UserInterface = &v1beta1.UserInterfaceSpec{PGAdmin: &v1beta1.PGAdminPodSpec{
		Metadata: &v1beta1.Metadata{
			Labels:      map[string]string{"component": "admin", naming.LabelRole: "custom"},
			Annotations: map[string]string{"scope": "admin"},
		},
	}}

	pvc, err := r.reconcilePGAdminDataVolume(context.Background(), cluster)
	assert.NilError(t, err)
	assert.Equal(t, pvc.Labels["team"], "ops")
	assert.Equal(t, pvc.Labels["component"], "admin")
	assert.Equal(t, pvc.Labels[naming.LabelRole], naming.RolePGAdmin)
	assert.Equal(t, pvc.Annotations["keep"], "yes")
	assert.Equal(t, pvc.Annotations["scope"], "admin")
}
