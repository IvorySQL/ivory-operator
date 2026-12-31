package ivorycluster

/*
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

import (
	"context"
	"testing"

	"gotest.tools/v3/assert"
	batchv1 "k8s.io/api/batch/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"

	"github.com/ivorysql/ivory-operator/internal/naming"
	"github.com/ivorysql/ivory-operator/pkg/apis/ivory-operator.ivorysql.org/v1beta1"
)

func TestScheduledBackupCronJobName(t *testing.T) {
	cron := &batchv1.CronJob{}
	cron.Name, cron.UID = "nightly", "cron-uid"
	controller := *metav1.NewControllerRef(cron, batchv1.SchemeGroupVersion.WithKind("CronJob"))
	other := metav1.OwnerReference{APIVersion: "v1", Kind: "ConfigMap", Name: "settings", UID: "config-uid"}

	for _, tc := range []struct {
		name   string
		owners []metav1.OwnerReference
		want   string
	}{
		{"ControllerLast", []metav1.OwnerReference{other, controller}, cron.Name},
		{"ControllerFirst", []metav1.OwnerReference{controller, other}, cron.Name},
		{"NoController", []metav1.OwnerReference{other}, ""},
		{"NoOwners", nil, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			job := &batchv1.Job{}
			job.Labels = naming.PGBackRestCronJobLabels("hippo", "repo1", "full")
			job.OwnerReferences = tc.owners
			job.Status.Active = 1
			obj, err := runtime.DefaultUnstructuredConverter.ToUnstructured(job)
			assert.NilError(t, err)

			cluster := v1beta1.NewIvoryCluster()
			r := &Reconciler{}
			r.setScheduledJobStatus(context.Background(), cluster, []unstructured.Unstructured{{Object: obj}})
			backups := cluster.Status.PGBackRest.ScheduledBackups
			assert.Equal(t, len(backups), 1)
			assert.Equal(t, backups[0].CronJobName, tc.want)
			assert.Equal(t, backups[0].Active, int32(1))
		})
	}
}
