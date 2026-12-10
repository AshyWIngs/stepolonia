package adminintegration

import (
	"context"
	"net/http"
	"os/exec"
	"testing"
)

func TestAdminDraftDiscardBrowserIntegration(t *testing.T) {
	requireAdminUIBrowser(t)
	f := newSettingsFixture(t, true)
	enablePolishContentLocale(t, f.owner)
	f.request(t, f.manager, http.MethodPost, managedCollectionsPath, eventCreateBody, http.StatusCreated)
	runSettingsBrowser(t, f, func(ctx context.Context) *exec.Cmd {
		return exec.CommandContext(ctx, nodeExecutable, "../../../web/tests/admin-draft-discard.mjs")
	})
}
