package adminintegration

import (
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net/http"
	"slices"
	"strings"
	"testing"

	"stepolonia/apps/api/internal/identity"
)

type collectionNamesReceipt struct {
	ID        string            `json:"type_id"`
	Key       string            `json:"type_key"`
	Namespace string            `json:"route_namespace"`
	Name      string            `json:"display_name"`
	Names     map[string]string `json:"display_names"`
	Version   string            `json:"version"`
	Schema    string            `json:"schema_no"`
}

func TestAdminCollectionNamesHTTPSIntegration(t *testing.T) {
	f := newCollectionRegistryFixture(t)
	call := f.requests(t)
	const path = eventCollectionPath + "/names"
	const command = `{"expected_version":"1","display_name":"Events calendar","display_names":{"pl":"Kalendarz","ru":"Календарь"}}`
	var created collectionNamesReceipt
	body := strings.Replace(eventCreateBody, `"route_namespace"`, `"display_names":{"pl":"Terminarz spotkań"},"route_namespace"`, 1)
	requireNoError(t, json.Unmarshal([]byte(call(http.MethodPost, managedCollectionsPath, body, http.StatusCreated)), &created))
	if created.Names["pl"] != "Terminarz spotkań" {
		t.Fatal("initial collection translation missing")
	}
	manager := verifyCollectionNameAuthorization(t, f, path, command)
	for _, invalid := range []string{
		strings.Replace(command, `"pl"`, `"ru_RU"`, 1),
		strings.Replace(command, `"Kalendarz"`, `null`, 1),
		strings.Replace(command, `"Kalendarz"`, `""`, 1),
		strings.Replace(command, `"pl":"Kalendarz"`, `"pl":"One","pl":"Two"`, 1),
	} {
		call(http.MethodPost, path, invalid, http.StatusBadRequest)
	}
	// A name change needs structure management but never grants authoring access.
	saved := sendDraftRequest(t, f.server, http.MethodPost, manager.Token, draftHTTPRequest{path: path, body: command, csrf: manager.CSRF, status: http.StatusOK})
	assertRenamedCollectionViews(t, f, created, saved)
	call(http.MethodPost, path, command, http.StatusConflict)
	call(http.MethodPost, path, `{"expected_version":"2","display_name":"","display_names":{}}`, http.StatusOK)
	var cleared collectionNamesReceipt
	requireNoError(t, json.Unmarshal([]byte(call(http.MethodGet, eventCollectionPath, "", http.StatusOK)), &cleared))
	if cleared.Name != "" || cleared.Names == nil || len(cleared.Names) != 0 || cleared.Schema != created.Schema {
		t.Fatal("clearing a built-in override did not restore its fallback")
	}
}

func assertRenamedCollectionViews(t *testing.T, f collectionRegistryFixture, created collectionNamesReceipt, saved string) {
	t.Helper()
	call := f.requests(t)
	want := map[string]string{"pl": "Kalendarz", "ru": "Календарь"}
	assertNames := func(item collectionNamesReceipt) bool {
		return item.ID == created.ID && item.Key == created.Key && item.Name == "Events calendar" && maps.Equal(item.Names, want)
	}
	for _, body := range []string{saved, call(http.MethodGet, eventCollectionPath, "", http.StatusOK)} {
		var renamed collectionNamesReceipt
		requireNoError(t, json.Unmarshal([]byte(body), &renamed))
		if !assertNames(renamed) || renamed.Namespace != created.Namespace || renamed.Schema != created.Schema || renamed.Version != "2" {
			t.Fatal("rename did not preserve collection identity and schema")
		}
	}
	var manage struct {
		Collections []collectionNamesReceipt `json:"collections"`
	}
	var browse struct {
		Items []collectionNamesReceipt `json:"items"`
	}
	requireNoError(t, json.Unmarshal([]byte(call(http.MethodGet, managedCollectionsPath+"/renderers", "", http.StatusOK)), &manage))
	requireNoError(t, json.Unmarshal([]byte(call(http.MethodGet, managedCollectionsPath, "", http.StatusOK)), &browse))
	if !slices.ContainsFunc(manage.Collections, assertNames) || !slices.ContainsFunc(browse.Items, assertNames) {
		t.Fatal("saved translations missing from Registry or Content")
	}
}

func verifyCollectionNameAuthorization(t *testing.T, f collectionRegistryFixture, path, command string) identity.AuthRequest {
	t.Helper()
	sendDraftRequest(t, f.server, http.MethodPost, f.admin.Token, draftHTTPRequest{path: path, body: command, status: http.StatusForbidden})
	sendDraftRequest(t, f.server, http.MethodPost, "", draftHTTPRequest{path: path, body: command, csrf: f.admin.CSRF, status: http.StatusUnauthorized})
	role := fixturePublicationRole(t, f.state.db, "Calendar readers")
	reader := fixturePublicationAccount(t, f.state, f.admin, "calendar-reader@example.test", role)
	sendDraftRequest(t, f.server, http.MethodPost, reader.Token, draftHTTPRequest{path: path, body: command, csrf: reader.CSRF, status: http.StatusForbidden})
	_, err := f.state.db.Exec(`INSERT INTO public.role_grants(id,role_id,operation) VALUES(gen_random_uuid(),$1,'content_types.manage')`, role)
	requireNoError(t, err)
	for _, session := range []struct {
		token   string
		allowed bool
	}{{reader.Token, false}, {f.admin.Token, true}} {
		var options struct {
			Initial     *bool `json:"can_initialize_access"`
			Collections []struct {
				Key    string `json:"type_key"`
				Extend *bool  `json:"can_extend_field_access"`
			} `json:"collections"`
		}
		response := sendDraftRequest(t, f.server, http.MethodGet, session.token, draftHTTPRequest{path: managedCollectionsPath + "/renderers", status: http.StatusOK})
		requireNoError(t, json.Unmarshal([]byte(response), &options))
		if options.Initial == nil || *options.Initial != session.allowed {
			t.Fatal("catalog access options do not reflect the actor's permissions")
		}
		for _, item := range options.Collections {
			if item.Key == "event" && (item.Extend == nil || *item.Extend != session.allowed) {
				t.Fatal("event access option does not match collection authority")
			}
		}

	}
	return reader
}

func TestAdminCollectionNameEditsFromTwoSessionsIntegration(t *testing.T) {
	f := newCollectionRegistryFixture(t)
	call := f.requests(t)
	call(http.MethodPost, managedCollectionsPath, eventCreateBody, http.StatusCreated)
	type result struct {
		name string
		code int
		err  error
	}
	started := make(chan struct{})
	finished := make(chan result, 2)
	for index, session := range []identity.SessionTokens{f.admin, authFull(t, f.state)} {
		name := fmt.Sprintf("Event calendar %d", index+1)
		command := fmt.Sprintf(`{"expected_version":"1","display_name":%q,"display_names":{}}`, name)
		req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, f.server.URL+eventCollectionPath+"/names", strings.NewReader(command))
		requireNoError(t, err)
		setAuthHTTPHeaders(req, f.server.URL, session.CSRF)
		req.AddCookie(&http.Cookie{Name: authFullSessionCookie, Value: session.Token, Secure: true, HttpOnly: true, SameSite: http.SameSiteStrictMode})
		go func() {
			<-started
			response, err := f.server.Client().Do(req)
			if err != nil {
				finished <- result{err: err}
				return
			}
			_, readErr := io.Copy(io.Discard, response.Body)
			_ = response.Body.Close()
			finished <- result{name, response.StatusCode, readErr}
		}()
	}
	close(started)
	first, second := <-finished, <-finished
	requireNoError(t, first.err)
	requireNoError(t, second.err)
	if first.code == http.StatusConflict {
		first, second = second, first
	}
	if first.code != http.StatusOK || second.code != http.StatusConflict {
		t.Fatalf("concurrent name writes returned %d and %d", first.code, second.code)
	}
	var current collectionNamesReceipt
	requireNoError(t, json.Unmarshal([]byte(call(http.MethodGet, eventCollectionPath, "", http.StatusOK)), &current))
	if current.Name != first.name || current.Version != "2" || current.Schema != "1" {
		t.Fatal("successful concurrent edit was not retained exactly once")
	}
}
