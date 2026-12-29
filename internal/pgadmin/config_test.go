package pgadmin

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"gotest.tools/v3/assert"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/ivorysql/ivory-operator/internal/testing/cmp"
	"github.com/ivorysql/ivory-operator/internal/testing/require"
	"github.com/ivorysql/ivory-operator/pkg/apis/ivory-operator.ivorysql.org/v1beta1"
)

func TestPodConfigFiles(t *testing.T) {
	configmap := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Name: "some-cm"}}

	spec := v1beta1.PGAdminPodSpec{
		Config: v1beta1.PGAdminConfiguration{Files: []corev1.VolumeProjection{{
			Secret: &corev1.SecretProjection{LocalObjectReference: corev1.LocalObjectReference{
				Name: "test-secret",
			}},
		}, {
			ConfigMap: &corev1.ConfigMapProjection{LocalObjectReference: corev1.LocalObjectReference{
				Name: "test-cm",
			}},
		}}},
	}

	projections := podConfigFiles(configmap, spec)
	assert.Assert(t, cmp.MarshalMatches(projections, `
- secret:
    name: test-secret
- configMap:
    name: test-cm
- configMap:
    items:
    - key: pgadmin-settings.json
      path: ~ivory-operator/pgadmin.json
    name: some-cm
	`))
}

func TestStartupCommand(t *testing.T) {
	assert.Assert(t, cmp.MarshalMatches(startupCommand(), `
- bash
- -ceu
- --
- (umask a-w && echo "$1" > /etc/pgadmin/config_system.py)
- startup
- |
  import glob, json, re, os
  DEFAULT_BINARY_PATHS = {'pg': sorted([''] + glob.glob('/usr/pgsql-*/bin')).pop()}
  with open('/etc/pgadmin/conf.d/~ivory-operator/pgadmin.json') as _f:
      _conf, _data = re.compile(r'[A-Z_][A-Z0-9_]*'), json.load(_f)
      if type(_data) is dict:
          globals().update({k: v for k, v in _data.items() if _conf.fullmatch(k)})
  if os.path.isfile('/etc/pgadmin/conf.d/~ivory-operator/ldap-bind-password'):
      with open('/etc/pgadmin/conf.d/~ivory-operator/ldap-bind-password') as _f:
          LDAP_BIND_PASSWORD = _f.read()
`))

	t.Run("ShellCheck", func(t *testing.T) {
		command := startupCommand()
		shellcheck := require.ShellCheck(t)

		assert.Assert(t, len(command) > 3)
		dir := t.TempDir()
		file := filepath.Join(dir, "script.bash")
		assert.NilError(t, os.WriteFile(file, []byte(command[3]), 0o600))

		// Expect shellcheck to be happy.
		cmd := exec.Command(shellcheck, "--enable=all", "--severity=error", file)
		output, err := cmd.CombinedOutput()
		assert.NilError(t, err, "%q\n%s", cmd.Args, output)
	})

	t.Run("ConfigSystemFlake8", func(t *testing.T) {
		command := startupCommand()
		flake8 := require.Flake8(t)

		assert.Assert(t, len(command) > 5)
		dir := t.TempDir()
		file := filepath.Join(dir, "script.py")
		assert.NilError(t, os.WriteFile(file, []byte(command[5]), 0o600))

		// Expect flake8 to be happy. Ignore "E401 multiple imports on one line"
		// in addition to the defaults. The file contents appear in PodSpec, so
		// allow lines longer than the default to save some vertical space.
		cmd := exec.Command(flake8, "--extend-ignore=E401", "--max-line-length=99", file)
		output, err := cmd.CombinedOutput()
		assert.NilError(t, err, "%q\n%s", cmd.Args, output)
	})
}

func TestStartupSettingsNames(t *testing.T) {
	name := "python3"
	if runtime.GOOS == "windows" {
		name = "python"
	}
	python, err := exec.LookPath(name)
	if err != nil {
		t.Skip("Python 3 is required to run the generated pgAdmin configuration")
	}

	dir := t.TempDir()
	settings := `{"OAUTH2_CONFIG":[],"SHOW_GRAVATAR_IMAGE":false,"1BAD":1,"mixedCase":1,"BAD-NAME":1}`
	assert.NilError(t, os.WriteFile(filepath.Join(dir, "settings.json"), []byte(settings), 0o600))

	// Run the generated configuration against a private settings file.
	script := strings.NewReplacer(
		settingsAbsolutePath, "settings.json",
		ldapPasswordAbsolutePath, "ldap-password",
	).Replace(startupCommand()[5])
	cmd := exec.Command(python, "-I", "-c", script+`
assert SHOW_GRAVATAR_IMAGE is False
assert "1BAD" not in globals() and "mixedCase" not in globals() and "BAD-NAME" not in globals()
assert OAUTH2_CONFIG == []
`)
	cmd.Dir = dir
	output, err := cmd.CombinedOutput()
	assert.NilError(t, err, "%s", output)
}

func TestSystemSettings(t *testing.T) {
	spec := new(v1beta1.PGAdminPodSpec)
	assert.Assert(t, cmp.MarshalMatches(systemSettings(spec), `
SERVER_MODE: true
	`))

	spec.Config.Settings = map[string]interface{}{
		"ALLOWED_HOSTS": []interface{}{"225.0.0.0/8", "226.0.0.0/7", "228.0.0.0/6"},
	}
	assert.Assert(t, cmp.MarshalMatches(systemSettings(spec), `
ALLOWED_HOSTS:
- 225.0.0.0/8
- 226.0.0.0/7
- 228.0.0.0/6
SERVER_MODE: true
	`))
}
