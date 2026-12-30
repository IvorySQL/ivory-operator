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
	"encoding/json"
	"testing"

	"gotest.tools/v3/assert"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/ivorysql/ivory-operator/internal/initialize"
	"github.com/ivorysql/ivory-operator/pkg/apis/ivory-operator.ivorysql.org/v1beta1"
)

type walClaimClient struct {
	client.Client
	scheme *runtime.Scheme
	claims map[string]corev1.PersistentVolumeClaimSpec
}

func (c *walClaimClient) Scheme() *runtime.Scheme { return c.scheme }

func (c *walClaimClient) Patch(_ context.Context, obj client.Object, patch client.Patch, _ ...client.PatchOption) error {
	data, err := patch.Data(obj)
	if err != nil {
		return err
	}
	var claim corev1.PersistentVolumeClaim
	if err := json.Unmarshal(data, &claim); err != nil {
		return err
	}
	c.claims[obj.GetName()] = claim.Spec
	return nil
}

func TestExistingWALClaimSpec(t *testing.T) {
	scheme := runtime.NewScheme()
	assert.NilError(t, corev1.AddToScheme(scheme))
	assert.NilError(t, v1beta1.AddToScheme(scheme))
	cluster := v1beta1.NewIvoryCluster()
	cluster.Namespace, cluster.Name = "ns", "hippo"
	cluster.Spec.DataSource = &v1beta1.DataSource{Volumes: &v1beta1.DataSourceVolumes{
		PGDataVolume: &v1beta1.DataSourceVolume{PVCName: "data"},
		PGWALVolume:  &v1beta1.DataSourceVolume{PVCName: "wal"},
	}}
	cluster.Spec.InstanceSets = []v1beta1.IvoryInstanceSetSpec{{Name: "first"}}
	set := &cluster.Spec.InstanceSets[0]
	set.DataVolumeClaimSpec.StorageClassName = initialize.Pointer("standard")
	set.WALVolumeClaimSpec = &corev1.PersistentVolumeClaimSpec{StorageClassName: initialize.Pointer("fast")}

	c := &walClaimClient{scheme: scheme, claims: make(map[string]corev1.PersistentVolumeClaimSpec)}
	r := Reconciler{Client: c}
	_, err := r.configureExistingPVCs(context.Background(), cluster, nil)
	assert.NilError(t, err)
	assert.DeepEqual(t, c.claims["data"], set.DataVolumeClaimSpec)
	assert.DeepEqual(t, c.claims["wal"], *set.WALVolumeClaimSpec)

	set.WALVolumeClaimSpec = nil
	_, err = r.configureExistingPVCs(context.Background(), cluster, nil)
	assert.NilError(t, err)
	assert.DeepEqual(t, c.claims["wal"], set.DataVolumeClaimSpec)
}
