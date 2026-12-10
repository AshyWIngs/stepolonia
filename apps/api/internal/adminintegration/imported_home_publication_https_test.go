package adminintegration

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"testing"

	"github.com/pressly/goose/v3"

	"stepolonia/apps/api/internal/content"
	"stepolonia/apps/api/internal/database"
)

func TestAdminImportedHomeSelectionPublicationHTTPSIntegration(t *testing.T) {
	f := newSettingsHTTPFixture(t)
	enablePolishContentLocale(t, f.owner)
	f.request(t, f.manager, http.MethodPost, managedCollectionsPath, eventCreateBody, http.StatusCreated)
	home := publishHomeBrowserEvent(t, f, "Kronika", "kronika")
	chosen := publishHomeBrowserEvent(t, f, "Warsztaty", "warsztaty")
	partial := addTitleOnlyGrant(t, f)
	provider := prepareLegacyHomeSelection(t, f, home, chosen)
	_, err := provider.Up(context.Background())
	requireNoError(t, err)

	path := draftHTTPPrefix + "event/" + home
	data := f.request(t, f.manager, http.MethodGet, path+"/schema", "", http.StatusOK)
	var meta content.DraftMetadata
	requireNoError(t, json.Unmarshal([]byte(data), &meta))
	var inherited bool
	requireNoError(t, f.owner.QueryRow(`SELECT EXISTS(SELECT 1 FROM public.grant_fields g JOIN public.content_fields f
 ON f.type_id=g.type_id AND f.field_id=g.field_id WHERE g.grant_id=$1 AND f.key='selected_event')`, partial).Scan(&inherited))
	if inherited || !meta.Actions.Ready || !meta.Actions.Publish {
		t.Fatalf("import changed partial or complete editorial grants: partial=%t actions=%+v", inherited, meta.Actions)
	}
	version := meta.Version
	command := func(action, extra string) {
		t.Helper()
		body := fmt.Sprintf(`{"expected_version":"%d","schema_no":"%d"%s}`, version, meta.SchemaNo, extra)
		receipt := f.request(t, f.manager, http.MethodPost, path+"/"+action, body, http.StatusOK)
		var updated struct {
			Version int64 `json:"version,string"`
		}
		requireNoError(t, json.Unmarshal([]byte(receipt), &updated))
		version = updated.Version
	}
	command(sharedReadyCommand, "")
	command(localeReadyCommand, `,"locale":"pl"`)
	command(publishCommand, `,"intended_locales":["pl"]`)
	var selected bool
	requireNoError(t, f.owner.QueryRow(`SELECT EXISTS(SELECT 1 FROM public.content_items i JOIN public.content_publication_relations r
 ON r.publication_id=i.published_id JOIN public.content_fields f ON f.type_id=r.type_id AND f.field_id=r.field_id
 WHERE i.id=$1 AND r.target_item_id=$2 AND r.position=1 AND f.key='selected_event')`, home, chosen).Scan(&selected))
	if !selected {
		t.Fatal("the previously authorized publisher could not publish the migrated pending selection")
	}
}

func addTitleOnlyGrant(t *testing.T, f settingsHTTPFixture) string {
	t.Helper()
	var grant string
	requireNoError(t, f.owner.QueryRow(`INSERT INTO public.role_grants(id,role_id,operation,scope,type_id,object_scope)
 SELECT gen_random_uuid(),ur.role_id,'content.items.read','content',t.id,'any' FROM public.user_roles ur
 JOIN public.users u ON u.id=ur.user_id CROSS JOIN public.content_types t WHERE u.login_key=$1 AND t.key='event'
 RETURNING id`, settingsObserverLogin).Scan(&grant))
	_, err := f.owner.Exec(`INSERT INTO public.grant_fields SELECT g.id,g.type_id,f.field_id FROM public.role_grants g
 JOIN public.content_fields f ON f.type_id=g.type_id AND f.key='title' WHERE g.id=$1`, grant)
	requireNoError(t, err)
	return grant
}

func prepareLegacyHomeSelection(t *testing.T, f settingsHTTPFixture, home, chosen string) *goose.Provider {
	t.Helper()
	ctx := context.Background()
	p, err := database.Provider(f.owner)
	requireNoError(t, err)
	_, err = p.DownTo(ctx, 11)
	requireNoError(t, err)
	_, err = f.owner.Exec(`INSERT INTO public.portal_home(item_id) VALUES($1)`, home)
	requireNoError(t, err)
	_, err = f.owner.Exec(`WITH pending AS (
 INSERT INTO public.site_revisions(id,title,description,default_language,fallback_language,tagline,notice,accent,theme_snapshot,home_layout)
 SELECT gen_random_uuid(),p.title,p.description,p.default_language,p.fallback_language,p.tagline,p.notice,p.accent,p.theme_snapshot,
   l.bindings || jsonb_build_object('section_pins',jsonb_build_object('event',jsonb_build_object('pl',jsonb_build_array($1::text))))
 FROM public.site_state s JOIN public.site_revisions p ON p.id=s.published_id CROSS JOIN public.public_home_layout l RETURNING id
 ) UPDATE public.site_state SET draft_id=pending.id,version=version+1 FROM pending WHERE singleton`, chosen)
	requireNoError(t, err)
	return p
}
