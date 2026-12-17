package helm

import (
	"io/ioutil"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestHelmMajorVersionOf(t *testing.T) {
	for _, tc := range []struct {
		version string
		want    HelmMajorVersion
	}{
		{"v2.16.1+g13d236e\n", HelmMajorVersion2},
		{"v3.19.0\n", HelmMajorVersion3},
		{"v4.3.3\n", HelmMajorVersion4},
		{"", HelmMajorVersion3},
		{"Error: unknown flag: --template\n", HelmMajorVersion3},
	} {
		if got := helmMajorVersionOf(tc.version); got != tc.want {
			t.Errorf("helmMajorVersionOf(%q) = %d, want %d", tc.version, got, tc.want)
		}
	}
}

func TestDetectHelmMajorVersion(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("helm is faked with a shell script")
	}

	for _, tc := range []struct {
		name string
		helm string
		want HelmMajorVersion
	}{
		{"helm 2", fakeHelm2, HelmMajorVersion2},
		{"helm 3", fakeHelm("v3.19.0"), HelmMajorVersion3},
		{"helm 4", fakeHelm("v4.3.3"), HelmMajorVersion4},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := detectHelmMajorVersion(writeFakeHelm(t, tc.helm)); got != tc.want {
				t.Errorf("detected Helm %d, want %d", got, tc.want)
			}
		})
	}
}

func TestDetectHelmMajorVersionWithoutHelm(t *testing.T) {
	helmBin := filepath.Join(os.TempDir(), "helm-that-does-not-exist")
	if got := detectHelmMajorVersion(helmBin); got != HelmMajorVersion3 {
		t.Errorf("detected Helm %d without a helm binary, want %d", got, HelmMajorVersion3)
	}
}

func TestHelmMajorVersionCurrentUsesHelmBin(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("helm is faked with a shell script")
	}
	defer useHelmMajorVersion(0)()
	defer setenv("HELM_BIN", writeFakeHelm(t, fakeHelm("v4.3.3")))()

	if got := HelmMajorVersionCurrent(); got != HelmMajorVersion4 {
		t.Errorf("detected Helm %d, want %d", got, HelmMajorVersion4)
	}
}

const fakeHelm2 = "#!/bin/sh\nexit 0\n"

func fakeHelm(version string) string {
	return "#!/bin/sh\ncase \"$*\" in *--tls*) exit 1;; esac\necho " + version + "\n"
}

func writeFakeHelm(t *testing.T, script string) string {
	dir, err := ioutil.TempDir("", "helm-acr-fake-helm")
	if err != nil {
		t.Fatal(err)
	}
	helmBin := filepath.Join(dir, "helm")
	if err := ioutil.WriteFile(helmBin, []byte(script), 0755); err != nil {
		t.Fatal(err)
	}
	return helmBin
}

func useHelmMajorVersion(version HelmMajorVersion) func() {
	previous := helmMajorVersionCurrent
	helmMajorVersionCurrent = version
	return func() {
		helmMajorVersionCurrent = previous
	}
}

func setenv(key, value string) func() {
	previous, wasSet := os.LookupEnv(key)
	os.Setenv(key, value)
	return func() {
		if wasSet {
			os.Setenv(key, previous)
		} else {
			os.Unsetenv(key)
		}
	}
}
