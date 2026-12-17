package scripts

import (
	"bytes"
	"encoding/json"
	"io/ioutil"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"github.com/ghodss/yaml"
	"helm.sh/helm/v3/pkg/plugin"
)

const getterPluginName = "acr-getter"

type pluginDirs struct {
	plugins string
	main    string
	getter  string
}

func newPluginDirs(t *testing.T, mainDirName string) pluginDirs {
	if runtime.GOOS == "windows" {
		t.Skip("the install hook is a POSIX shell script")
	}
	plugins, err := ioutil.TempDir("", "helm-acr-plugins")
	if err != nil {
		t.Fatal(err)
	}
	dirs := pluginDirs{plugins: plugins, main: filepath.Join(plugins, mainDirName), getter: filepath.Join(plugins, getterPluginName)}
	if err := os.MkdirAll(dirs.main, 0755); err != nil {
		t.Fatal(err)
	}
	manifest, err := ioutil.ReadFile("../plugin.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if err := ioutil.WriteFile(filepath.Join(dirs.main, "plugin.yaml"), manifest, 0644); err != nil {
		t.Fatal(err)
	}
	return dirs
}

func installPlugin(t *testing.T, mainDirName string) (pluginDirs, *plugin.Metadata) {
	dirs := newPluginDirs(t, mainDirName)

	output, err := runInstallHook("HELM_PLUGIN_DIR="+dirs.main, "HELM_PUSH_PLUGIN_NO_INSTALL_HOOK=1")
	if err != nil {
		t.Fatalf("install hook failed: %v\n%s", err, output)
	}

	return dirs, loadManifest(t, dirs.main)
}

func runInstallHook(env ...string) (string, error) {
	cmd := exec.Command("sh", "install_plugin.sh")
	cmd.Env = append(withoutEnv(os.Environ(), "HELM_PLUGIN_DIR", "HELM_PUSH_PLUGIN_NO_INSTALL_HOOK"), env...)
	return run(cmd)
}

func runHook(hook, dir string, env ...string) (string, error) {
	cmd := exec.Command("sh", "-c", hook)
	cmd.Dir = dir
	cmd.Env = append(withoutEnv(os.Environ(), "HELM_PLUGIN_DIR"), env...)
	return run(cmd)
}

func run(cmd *exec.Cmd) (string, error) {
	output, err := cmd.CombinedOutput()
	return string(output), err
}

func withoutEnv(env []string, names ...string) []string {
	filtered := []string{}
	for _, kv := range env {
		if !hasEnvPrefix(kv, names) {
			filtered = append(filtered, kv)
		}
	}
	return filtered
}

func hasEnvPrefix(kv string, names []string) bool {
	for _, name := range names {
		if strings.HasPrefix(kv, name+"=") {
			return true
		}
	}
	return false
}

func loadManifest(t *testing.T, dir string) *plugin.Metadata {
	data, err := ioutil.ReadFile(filepath.Join(dir, "plugin.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	var metadata plugin.Metadata
	if err := unmarshalStrict(data, &metadata); err != nil {
		t.Fatalf("%s/plugin.yaml is not a valid Helm 3 manifest: %v", dir, err)
	}
	return &metadata
}

// unmarshalStrict decodes like Helm 3 does, rejecting unknown fields.
func unmarshalStrict(data []byte, v interface{}) error {
	jsonData, err := yaml.YAMLToJSON(data)
	if err != nil {
		return err
	}
	decoder := json.NewDecoder(bytes.NewReader(jsonData))
	decoder.DisallowUnknownFields()
	return decoder.Decode(v)
}

func TestPluginManifestLeavesDownloadingToTheGetterPlugin(t *testing.T) {
	m := loadManifest(t, "..")

	if m.Command == "" {
		t.Error("expected the plugin to provide a command")
	}
	// Helm 4 loads a plugin that declares downloaders as a getter only,
	// dropping its command.
	if len(m.Downloaders) != 0 {
		t.Errorf("expected no downloaders in the main manifest, got %v", m.Downloaders)
	}
	for _, event := range []string{plugin.Install, plugin.Update} {
		if hook := m.Hooks[event]; !strings.Contains(hook, "install_plugin.sh") {
			t.Errorf("expected the %s hook to run the install script, got %q", event, hook)
		}
	}
	if hook := m.Hooks[plugin.Delete]; !strings.Contains(hook, getterPluginName) {
		t.Errorf("expected the delete hook to remove the %s plugin, got %q", getterPluginName, hook)
	}
}

func TestInstallHookInstallsGetterPlugin(t *testing.T) {
	for _, mainDirName := range []string{"helm-acr", "helm-acr-dev"} {
		t.Run(mainDirName, func(t *testing.T) {
			dirs, main := installPlugin(t, mainDirName)
			defer os.RemoveAll(dirs.plugins)

			getter := loadManifest(t, dirs.getter)
			if getter.Name != getterPluginName {
				t.Errorf("expected getter plugin name %q, got %q", getterPluginName, getter.Name)
			}
			if getter.Version != main.Version {
				t.Errorf("expected getter plugin version %q, got %q", main.Version, getter.Version)
			}
			want := []plugin.Downloaders{{Command: "../" + mainDirName + "/bin/helm-cm-push", Protocols: []string{"acr"}}}
			if !reflect.DeepEqual(getter.Downloaders, want) {
				t.Errorf("expected getter downloaders %v, got %v", want, getter.Downloaders)
			}
		})
	}
}

func TestDeleteHookRemovesGetterPlugin(t *testing.T) {
	dirs, main := installPlugin(t, "helm-acr")
	defer os.RemoveAll(dirs.plugins)

	output, err := runHook(main.Hooks[plugin.Delete], dirs.plugins, "HELM_PLUGIN_DIR="+dirs.main)
	if err != nil {
		t.Fatalf("delete hook failed: %v\n%s", err, output)
	}

	if _, err := os.Stat(dirs.getter); !os.IsNotExist(err) {
		t.Errorf("expected the %s plugin to be removed, stat returned %v", getterPluginName, err)
	}
	if _, err := os.Stat(dirs.main); err != nil {
		t.Errorf("expected the main plugin to be kept, stat returned %v", err)
	}
}

func TestDeleteHookWithoutPluginDirRemovesNothing(t *testing.T) {
	dirs, main := installPlugin(t, "helm-acr")
	defer os.RemoveAll(dirs.plugins)

	output, err := runHook(main.Hooks[plugin.Delete], dirs.plugins)
	if err != nil {
		t.Fatalf("delete hook failed: %v\n%s", err, output)
	}

	if _, err := os.Stat(dirs.getter); err != nil {
		t.Errorf("expected the %s plugin to be kept, stat returned %v", getterPluginName, err)
	}
}

func TestInstallHookFailsWhenDownloadFails(t *testing.T) {
	dirs := newPluginDirs(t, "helm-acr")
	defer os.RemoveAll(dirs.plugins)

	shim, err := ioutil.TempDir("", "helm-acr-shim")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(shim)
	if err := ioutil.WriteFile(filepath.Join(shim, "curl"), []byte("#!/bin/sh\nexit 1\n"), 0755); err != nil {
		t.Fatal(err)
	}

	output, err := runInstallHook("HELM_PLUGIN_DIR="+dirs.main, "PATH="+shim+string(os.PathListSeparator)+os.Getenv("PATH"))
	if err == nil {
		t.Fatalf("expected the install hook to fail when the download fails, got\n%s", output)
	}
	if _, err := os.Stat(dirs.getter); !os.IsNotExist(err) {
		t.Errorf("expected no %s plugin without a binary, stat returned %v", getterPluginName, err)
	}
}

func TestInstallHookRequiresPluginDir(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the install hook is a POSIX shell script")
	}

	output, err := runInstallHook()
	if err == nil {
		t.Fatalf("expected the install hook to fail without HELM_PLUGIN_DIR, got\n%s", output)
	}
	if !strings.Contains(output, "HELM_PLUGIN_DIR") {
		t.Errorf("expected the failure to name HELM_PLUGIN_DIR, got\n%s", output)
	}
}
