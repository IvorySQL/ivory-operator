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
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/util/validation/field"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

type servicePatchRecorder struct {
	client.Client
	calls int
}

func (r *servicePatchRecorder) Patch(context.Context, client.Object, client.Patch, ...client.PatchOption) error {
	r.calls++
	return nil
}

func TestHandleServiceError(t *testing.T) {
	recorder := &servicePatchRecorder{}
	r := Reconciler{Client: recorder}
	service := &corev1.Service{}
	service.Spec.Type = corev1.ServiceTypeClusterIP
	service.Spec.Ports = []corev1.ServicePort{{Port: 5432}}
	apply := []byte(`{"spec":{"ports":[{"port":5432}]}}`)
	kind := schema.GroupKind{Kind: "Service"}
	path := field.NewPath("spec")
	nodePort := field.Forbidden(path.Child("ports").Index(0).Child("nodePort"), "not allowed")
	other := field.Forbidden(field.NewPath("metadata", "annotations").Key("service.beta.kubernetes.io/load-balancer-source-ranges"), "only for LoadBalancer")

	// A separate validation error cannot be fixed by clearing nodePort.
	mixed := apierrors.NewInvalid(kind, "example", field.ErrorList{nodePort, other})
	assert.ErrorIs(t, r.handleServiceError(context.Background(), service, apply, mixed), mixed)
	assert.Equal(t, recorder.calls, 0)

	only := apierrors.NewInvalid(kind, "example", field.ErrorList{nodePort})
	assert.NilError(t, r.handleServiceError(context.Background(), service, apply, only))
	assert.Equal(t, recorder.calls, 1)
}
