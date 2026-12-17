package helm

import (
	"io/ioutil"
	"os"
	"path/filepath"
	"testing"

	v3repo "helm.sh/helm/v3/pkg/repo"
	"k8s.io/helm/pkg/getter"
	helm_env "k8s.io/helm/pkg/helm/environment"
	"k8s.io/helm/pkg/helm/helmpath"
	"k8s.io/helm/pkg/repo"
)

var (
	settings helm_env.EnvSettings
)

func TestGetRepoByName(t *testing.T) {
	defer useHelmMajorVersion(HelmMajorVersion2)()

	// Non-existent repo
	_, err := GetRepoByName("nonexistentrepo")
	if err == nil {
		t.Error("expecting error with bad repo name, instead got nil")
	}

	// Create new Helm home w/ test repo
	tmp, err := ioutil.TempDir("", "helm-push-test")
	if err != nil {
		t.Error("unexpected error creating temp test dir", err)
	}
	defer os.RemoveAll(tmp)

	home := helmpath.Home(tmp)
	f := repo.NewRepoFile()

	entry := repo.Entry{}
	entry.Name = "helm-push-test"
	entry.URL = "http://localhost:8080"

	_, err = repo.NewChartRepository(&entry, getter.All(settings))
	if err != nil {
		t.Error("unexpected error created test repository", err)
	}

	f.Update(&entry)
	os.MkdirAll(home.Repository(), 0777)
	f.WriteFile(home.RepositoryFile(), 0644)

	os.Setenv("HELM_HOME", home.String())

	// Retrieve test repo
	_, err = GetRepoByName("helm-push-test")
	if err != nil {
		t.Error("unexpected error getting test repo", err)
	}

	// Err, missing repofile
	os.RemoveAll(tmp)
	_, err = GetRepoByName("helm-push-test")
	if err == nil {
		t.Error("expecting error getting test repo after removed, instead got nil")
	}

}

func TestGetRepoByNameUsesHelmRepositoryCache(t *testing.T) {
	tmp, err := ioutil.TempDir("", "helm-push-test")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(tmp)

	repoFile := filepath.Join(tmp, "repositories.yaml")
	f := v3repo.NewFile()
	f.Update(&v3repo.Entry{Name: "helm-push-test", URL: "http://localhost:8080"})
	if err := f.WriteFile(repoFile, 0644); err != nil {
		t.Fatal(err)
	}
	cache := filepath.Join(tmp, "cache")
	defer setenv("HELM_REPOSITORY_CONFIG", repoFile)()
	defer setenv("HELM_REPOSITORY_CACHE", cache)()
	defer setenv("HELM_PLUGINS", filepath.Join(tmp, "plugins"))()

	previous := helmMajorVersionCurrent
	defer func() { helmMajorVersionCurrent = previous }()
	for _, version := range []HelmMajorVersion{HelmMajorVersion3, HelmMajorVersion4} {
		helmMajorVersionCurrent = version
		r, err := GetRepoByName("helm-push-test")
		if err != nil {
			t.Fatalf("unexpected error getting test repo on Helm %d: %v", version, err)
		}
		if r.CachePath != cache {
			t.Errorf("Helm %d: expected cache path %q, got %q", version, cache, r.CachePath)
		}
	}
}

func TestTempRepoFromURL(t *testing.T) {
	url := "https://my.chart.repo.com"
	repo, err := TempRepoFromURL(url)
	if err != nil {
		t.Error("unexpected error getting temp repo from URL", err)
	}
	if repo.Config.URL != url {
		t.Error("expecting repo URL to match what was provided")
	}

	url = "https://user:p@ss@my.chart.repo.com/a/b/c/"
	repo, err = TempRepoFromURL(url)
	if err != nil {
		t.Error("unexpected error getting temp repo from URL, with basic auth", err)
	}
	if repo.Config.URL != "https://my.chart.repo.com/a/b/c/" {
		t.Error("expecting repo URL to have basic auth removed")
	}
	if repo.Config.Username != "user" {
		t.Error("expecting repo username to be extracted from URL")
	}
	if repo.Config.Password != "p@ss" {
		t.Error("expecting repo password to be extracted from URL")
	}
}
