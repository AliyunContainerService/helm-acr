package helm

import (
	"os"
	"os/exec"
	"strconv"
	"strings"
)

type (
	HelmMajorVersion int
)

const (
	HelmMajorVersion2 = 2
	HelmMajorVersion3 = 3
	HelmMajorVersion4 = 4
)

var (
	helmMajorVersionCurrent HelmMajorVersion
)

// HelmMajorVersionCurrent returns the major version of the helm binary
// invoking the plugin, or Helm 3 if it cannot be determined.
func HelmMajorVersionCurrent() HelmMajorVersion {
	if helmMajorVersionCurrent == 0 {
		helmMajorVersionCurrent = detectHelmMajorVersion(helmBin())
	}
	return helmMajorVersionCurrent
}

func helmBin() string {
	helmBin, helmBinVarSet := os.LookupEnv("HELM_BIN")
	if !helmBinVarSet || helmBin == "" {
		return "helm"
	}
	return helmBin
}

func detectHelmMajorVersion(helmBin string) HelmMajorVersion {
	// Only Helm 2 accepts these flags, later versions reject them.
	if exec.Command(helmBin, "version", "-c", "--tls").Run() == nil {
		return HelmMajorVersion2
	}

	version, err := exec.Command(helmBin, "version", "--template", "{{.Version}}").Output()
	if err != nil {
		return HelmMajorVersion3
	}
	return helmMajorVersionOf(string(version))
}

// helmMajorVersionOf parses the major version from output like "v3.14.0",
// defaulting to Helm 3.
func helmMajorVersionOf(version string) HelmMajorVersion {
	major := strings.TrimPrefix(strings.SplitN(strings.TrimSpace(version), ".", 2)[0], "v")
	parsed, err := strconv.Atoi(major)
	if err != nil {
		return HelmMajorVersion3
	}
	return HelmMajorVersion(parsed)
}
