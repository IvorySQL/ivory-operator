package ivorycluster

import (
	"net/url"
	"strings"
	"testing"

	"gotest.tools/v3/assert"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	"github.com/ivorysql/ivory-operator/pkg/apis/ivory-operator.ivorysql.org/v1beta1"
)

func TestJDBCDatabasePath(t *testing.T) {
	scheme := runtime.NewScheme()
	assert.NilError(t, v1beta1.AddToScheme(scheme))
	r := Reconciler{Client: fake.NewClientBuilder().WithScheme(scheme).Build()}
	cluster := &v1beta1.IvoryCluster{}
	cluster.Name, cluster.Namespace = "example", "ns"
	cluster.Spec.Proxy = &v1beta1.IvoryProxySpec{PGBouncer: &v1beta1.PGBouncerPodSpec{}}
	cluster.Default()
	existing := &corev1.Secret{Data: map[string][]byte{
		"password": []byte("sample"), "verifier": []byte("existing"),
	}}

	for _, database := range []string{"ordinary", "sales+tax", "team/data", "/a b%2F"} {
		spec := v1beta1.IvoryUserSpec{
			Name:      "reader",
			Databases: []v1beta1.IvoryIdentifier{v1beta1.IvoryIdentifier(database)},
		}
		secret, err := r.generateIvoryUserSecret(cluster, &spec, existing)
		assert.NilError(t, err)
		for _, key := range []string{"jdbc-uri", "pgbouncer-jdbc-uri"} {
			t.Run(key+"/"+database, func(t *testing.T) {
				uri, err := url.Parse(strings.TrimPrefix(string(secret.Data[key]), "jdbc:"))
				assert.NilError(t, err)
				path := uri.EscapedPath()
				assert.Equal(t, strings.Count(path, "/"), 1)
				name, err := url.QueryUnescape(strings.TrimPrefix(path, "/"))
				assert.NilError(t, err)
				assert.Equal(t, name, database)
				assert.Equal(t, uri.Query().Get("user"), "reader")
				assert.Equal(t, uri.Query().Get("prepareThreshold") == "0", key == "pgbouncer-jdbc-uri")
			})
		}
	}
}
