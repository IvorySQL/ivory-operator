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
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/tools/record"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	"github.com/ivorysql/ivory-operator/internal/naming"
	"github.com/ivorysql/ivory-operator/pkg/apis/ivory-operator.ivorysql.org/v1beta1"
)

func TestReservedRepoOption(t *testing.T) {
	scheme := runtime.NewScheme()
	assert.NilError(t, v1beta1.AddToScheme(scheme))

	for _, options := range [][]string{{"--repo", "2"}, {"--repo=2"}, {"--repo 2"}, {`"--repo=2"`}} {
		t.Run(options[0], func(t *testing.T) {
			recorder := record.NewFakeRecorder(2)
			r := Reconciler{Client: fake.NewClientBuilder().WithScheme(scheme).Build(), Recorder: recorder}
			cluster := v1beta1.NewIvoryCluster()
			cluster.Name = "example"
			cluster.Default()

			checkWarning := func(reason string) {
				t.Helper()
				select {
				case event := <-recorder.Events:
					assert.Equal(t, event, "Warning "+reason+
						" Option '--repo' is not allowed: please use the 'repoName' field instead.")
				default:
					t.Fatalf("expected %s warning", reason)
				}
			}

			ctx := context.Background()
			source := &v1beta1.IvoryClusterDataSource{RepoName: "repo1", Options: options}
			err := r.reconcileRestoreJob(ctx, cluster, nil, &corev1.PersistentVolumeClaim{},
				nil, nil, source, "instance", "set", "hash", "db")
			assert.NilError(t, err)
			checkWarning("InvalidDataSource")

			cluster.Annotations = map[string]string{naming.PGBackRestBackup: "request"}
			cluster.Spec.Backups.PGBackRest.Manual = &v1beta1.PGBackRestManualBackup{RepoName: "repo1", Options: options}
			cluster.Spec.Backups.PGBackRest.Repos = []v1beta1.PGBackRestRepo{{Name: "repo1"}}
			cluster.Status.PGBackRest = &v1beta1.PGBackRestStatus{
				Repos: []v1beta1.RepoStatus{{Name: "repo1", StanzaCreated: true}},
			}
			cluster.Status.Conditions = []metav1.Condition{{Type: ConditionReplicaCreate, Status: metav1.ConditionTrue}}
			pod := &corev1.Pod{}
			pod.Annotations = map[string]string{"status": `{"role":"primary"}`}
			instances := &observedInstances{forCluster: []*Instance{{Pods: []*corev1.Pod{pod}}}}
			assert.NilError(t, r.reconcileManualBackup(ctx, cluster, nil, &corev1.ServiceAccount{}, instances))
			checkWarning("InvalidManualBackup")
		})
	}
}

type repoOptionJobClient struct {
	client.Client
	applied bool
}

func (c *repoOptionJobClient) Patch(context.Context, client.Object, client.Patch, ...client.PatchOption) error {
	c.applied = true
	return nil
}

func TestRestoreRepoWords(t *testing.T) {
	scheme := runtime.NewScheme()
	assert.NilError(t, v1beta1.AddToScheme(scheme))

	for _, tc := range []struct {
		options []string
		allowed bool
	}{
		{[]string{"--type=full --repo", "2"}, false},
		{[]string{"--repo\t2"}, false},
		{[]string{`"--repo"`, "2"}, false},
		{[]string{"'--repo'", "2"}, false},
		{[]string{`--target="nightly --repo"`}, true},
		{[]string{"--target='nightly", "--repo'"}, true},
		{[]string{"--repo1-path=/backup"}, true},
	} {
		t.Run(tc.options[0], func(t *testing.T) {
			recorder := record.NewFakeRecorder(1)
			c := &repoOptionJobClient{Client: fake.NewClientBuilder().WithScheme(scheme).Build()}
			r := Reconciler{Client: c, Recorder: recorder}
			cluster := v1beta1.NewIvoryCluster()
			cluster.Name = "example"
			cluster.Default()
			source := &v1beta1.IvoryClusterDataSource{RepoName: "repo1", Options: tc.options}
			err := r.reconcileRestoreJob(context.Background(), cluster, nil, &corev1.PersistentVolumeClaim{},
				nil, nil, source, "instance", "set", "hash", "db")
			assert.NilError(t, err)
			assert.Equal(t, c.applied, tc.allowed)
			if tc.allowed {
				assert.Equal(t, len(recorder.Events), 0)
			} else {
				assert.Equal(t, len(recorder.Events), 1)
				assert.Equal(t, <-recorder.Events,
					"Warning InvalidDataSource Option '--repo' is not allowed: please use the 'repoName' field instead.")
			}
		})
	}
}
