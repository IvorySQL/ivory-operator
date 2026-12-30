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
	"testing"

	"gotest.tools/v3/assert"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	"github.com/ivorysql/ivory-operator/internal/util"
	"github.com/ivorysql/ivory-operator/pkg/apis/ivory-operator.ivorysql.org/v1beta1"
)

func TestDefaultTopologySpreadConstraints(t *testing.T) {
	constraints := defaultTopologySpreadConstraints(metav1.LabelSelector{
		MatchLabels: map[string]string{"basic": "stuff"},
		MatchExpressions: []metav1.LabelSelectorRequirement{
			{Key: "k1", Operator: "op", Values: []string{"v1", "v2"}},
		},
	})

	// Entire selector, hostname, zone, and ScheduleAnyway.
	assert.Assert(t, marshalMatches(constraints, `
- labelSelector:
    matchExpressions:
    - key: k1
      operator: op
      values:
      - v1
      - v2
    matchLabels:
      basic: stuff
  maxSkew: 1
  topologyKey: kubernetes.io/hostname
  whenUnsatisfiable: ScheduleAnyway
- labelSelector:
    matchExpressions:
    - key: k1
      operator: op
      values:
      - v1
      - v2
    matchLabels:
      basic: stuff
  maxSkew: 1
  topologyKey: topology.kubernetes.io/zone
  whenUnsatisfiable: ScheduleAnyway
	`))
}

func TestPGBouncerTopologySpreadOverrides(t *testing.T) {
	assert.NilError(t, util.AddAndSetFeatureGates(""))
	scheme := runtime.NewScheme()
	assert.NilError(t, v1beta1.AddToScheme(scheme))
	r := Reconciler{Client: fake.NewClientBuilder().WithScheme(scheme).Build()}
	cluster := &v1beta1.IvoryCluster{}
	cluster.Name = "example"
	cluster.Spec.Proxy = &v1beta1.IvoryProxySpec{PGBouncer: &v1beta1.PGBouncerPodSpec{}}
	cluster.Default()

	custom := []corev1.TopologySpreadConstraint{
		{TopologyKey: corev1.LabelHostname, WhenUnsatisfiable: corev1.ScheduleAnyway, MaxSkew: 3},
		{TopologyKey: corev1.LabelTopologyZone, WhenUnsatisfiable: corev1.DoNotSchedule, MaxSkew: 2},
	}
	cluster.Spec.Proxy.PGBouncer.TopologySpreadConstraints = custom
	deploy, specified, err := r.generatePGBouncerDeployment(cluster,
		&corev1.SecretProjection{}, &corev1.ConfigMap{}, &corev1.Secret{})
	assert.NilError(t, err)
	assert.Assert(t, specified)

	got := deploy.Spec.Template.Spec.TopologySpreadConstraints
	assert.Equal(t, len(got), 3)
	assert.DeepEqual(t, got[:2], custom)
	assert.Equal(t, got[2].TopologyKey, corev1.LabelTopologyZone)
	assert.Equal(t, got[2].WhenUnsatisfiable, corev1.ScheduleAnyway)
	assert.DeepEqual(t, got[2].LabelSelector, deploy.Spec.Selector)
}
