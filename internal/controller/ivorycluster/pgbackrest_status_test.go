package ivorycluster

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

import (
	"context"
	"errors"
	"testing"

	"gotest.tools/v3/assert"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/ivorysql/ivory-operator/pkg/apis/ivory-operator.ivorysql.org/v1beta1"
)

type emptyRepoLists struct {
	client.Client
	jobError error
}

func (c *emptyRepoLists) List(_ context.Context, list client.ObjectList, _ ...client.ListOption) error {
	if list.GetObjectKind().GroupVersionKind().Kind == "JobList" {
		return c.jobError
	}
	return nil
}

func TestLastScheduledJobRemoved(t *testing.T) {
	ctx := context.Background()
	cluster := &v1beta1.IvoryCluster{}
	cluster.Name = "hippo"
	cluster.Status.PGBackRest = &v1beta1.PGBackRestStatus{
		ScheduledBackups: []v1beta1.PGBackRestScheduledBackupStatus{{CronJobName: "backup", Active: 1}},
	}
	lists := &emptyRepoLists{jobError: errors.New("could not list Jobs")}
	r := Reconciler{Client: lists}

	_, err := r.getPGBackRestResources(ctx, cluster)
	assert.ErrorIs(t, err, lists.jobError)
	assert.Equal(t, len(cluster.Status.PGBackRest.ScheduledBackups), 1)

	lists.jobError = nil
	_, err = r.getPGBackRestResources(ctx, cluster)
	assert.NilError(t, err)
	assert.Equal(t, len(cluster.Status.PGBackRest.ScheduledBackups), 0)
}
