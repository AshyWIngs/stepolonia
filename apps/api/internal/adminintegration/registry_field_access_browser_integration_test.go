package adminintegration

import (
	"context"
	"net/http"
	"os"
	"os/exec"
	"testing"
	"time"
)

func TestAdminRegistryFieldAccessBrowserIntegration(t *testing.T) {
	requireAdminUIBrowser(t)
	f := newSettingsFixture(t, true)
	enablePolishContentLocale(t, f.owner)
	f.request(t, f.manager, http.MethodPost, managedCollectionsPath, eventCreateBody, http.StatusCreated)
	runSettingsBrowser(t, f, func(ctx context.Context) *exec.Cmd {
		return exec.CommandContext(ctx, nodeExecutable, "../../../web/tests/admin-registry-field-access.mjs")
	})
}

func runSettingsBrowser(t *testing.T, f settingsHTTPFixture, start func(context.Context) *exec.Cmd, args ...string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 75*time.Second)
	defer cancel()
	command := start(ctx)
	command.Env = append(os.Environ(), "QA_ADMIN_ORIGIN="+f.server.URL,
		"QA_ADMIN_LOGIN="+bootstrapTestLogin, "QA_ADMIN_PASSWORD="+bootstrapTestPassphrase)
	command.Env = append(command.Env, args...)
	output, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("Administration browser verification: %v: %s", err, redactBrowserPassword(output))
	}
}
