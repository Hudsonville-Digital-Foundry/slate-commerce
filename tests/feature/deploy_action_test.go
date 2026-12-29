package feature_test

import (
	"archive/zip"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestTheGitHubActionSendsTheSite(t *testing.T) {
	status, answer := http.StatusCreated, `{"id": 7}`
	var files []string
	var note string
	slate := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/api/admin/site/releases" || r.Header.Get("Authorization") != "Bearer slate_secret" {
			t.Errorf("%s %s with %q", r.Method, r.URL.Path, r.Header.Get("Authorization"))
		}
		upload, header, err := r.FormFile("site")
		must(t, err)
		archive, err := zip.NewReader(upload, header.Size)
		must(t, err)
		files = nil
		for _, file := range archive.File {
			files = append(files, file.Name)
		}
		note = r.FormValue("note")
		w.WriteHeader(status)
		io.WriteString(w, answer)
	}))
	defer slate.Close()

	folder, output := t.TempDir(), filepath.Join(t.TempDir(), "output")
	// It would send a file of the runner if curl read the @...
	deploy := func(address, key string) (string, error) {
		command := exec.Command("../../packages/deploy-action/deploy.sh")
		command.Env = append(os.Environ(), "GITHUB_ACTIONS=true", "GITHUB_STEP_SUMMARY=", "GITHUB_OUTPUT="+output,
			"SLATE_DEPLOY_URL="+address, "SLATE_DEPLOY_KEY="+key, "SLATE_DEPLOY_FOLDER="+folder, "SLATE_DEPLOY_NOTE=@/etc/passwd; New \"mugs\"")
		said, err := command.CombinedOutput()

		return string(said), err
	}
	refuses := func(address, key, reason string) {
		t.Helper()
		if said, err := deploy(address, key); err == nil || !strings.Contains(said, "::error") || !strings.Contains(said, reason) {
			t.Errorf("want a refusal with %q, got %v: %s", reason, err, said)
		}
	}

	refuses(slate.URL, "slate_secret", "There is no index.html")
	must(t, os.WriteFile(filepath.Join(folder, "index.html"), []byte("Hello"), 0o600))

	said, err := deploy(slate.URL+"/", "slate_secret")
	if err != nil {
		t.Fatalf("%v: %s", err, said)
	}
	if strings.Contains(said, "slate_secret") {
		t.Errorf("the log shows the key: %s", said)
	}
	if len(files) != 1 || files[0] != "index.html" {
		t.Errorf("files: %v", files)
	}
	if want := `@/etc/passwd; New "mugs"`; note != want {
		t.Errorf("note: got %q, want %q", note, want)
	}
	if outputs, _ := os.ReadFile(output); string(outputs) != "release=7\n" {
		t.Errorf("outputs: %q", outputs)
	}

	refuses(slate.URL, "", "There is no API key")
	for _, address := range []string{"http://shop.example.com", "http://localhost.example.com", "http://127.0.0.1.example.com", "http://localhost:80@example.com"} {
		refuses(address, "slate_secret", "has to start with https://")
	}
	status, answer = http.StatusForbidden, `{"message": "This API key doesn't have the write_site scope."}`
	refuses(slate.URL, "slate_secret", "403. This API key doesn't have the write_site scope.")
}
