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
	corev1 "k8s.io/api/core/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/ivorysql/ivory-operator/internal/naming"
	"github.com/ivorysql/ivory-operator/pkg/apis/ivory-operator.ivorysql.org/v1beta1"
)

type instanceObservationClient struct {
	client.Client
	podErr, runnerErr error
}

func (c *instanceObservationClient) List(_ context.Context, list client.ObjectList, _ ...client.ListOption) error {
	if pods, ok := list.(*corev1.PodList); ok {
		if c.runnerErr != nil {
			pod := corev1.Pod{}
			pod.Labels = map[string]string{naming.LabelInstanceSet: "main", naming.LabelInstance: "one"}
			pods.Items = []corev1.Pod{pod}
		}
		return c.podErr
	}
	return c.runnerErr
}

func TestObserveInstancesRequiresBothLists(t *testing.T) {
	ctx := context.Background()
	cluster := v1beta1.NewIvoryCluster()
	cluster.Name = "hippo"
	cluster.Spec.InstanceSets = []v1beta1.IvoryInstanceSetSpec{{Name: "main"}}
	cluster.Status.InstanceSets = []v1beta1.IvoryInstanceSetStatus{{
		Name: "main", Replicas: 2, ReadyReplicas: 2, UpdatedReplicas: 2,
	}}
	before := cluster.DeepCopy()
	lists := &instanceObservationClient{podErr: errors.New("list pods")}
	r := Reconciler{Client: lists}

	_, err := r.observeInstances(ctx, cluster)
	assert.ErrorIs(t, err, lists.podErr)
	assert.DeepEqual(t, cluster.Status.InstanceSets, before.Status.InstanceSets)

	lists.podErr, lists.runnerErr = nil, errors.New("list statefulsets")
	_, err = r.observeInstances(ctx, cluster)
	assert.ErrorIs(t, err, lists.runnerErr)
	assert.DeepEqual(t, cluster.Status.InstanceSets, before.Status.InstanceSets)

	lists.runnerErr = nil
	_, err = r.observeInstances(ctx, cluster)
	assert.NilError(t, err)
	assert.DeepEqual(t, cluster.Status.InstanceSets, []v1beta1.IvoryInstanceSetStatus{{Name: "main"}})
}
