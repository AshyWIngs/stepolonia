// Package apiexamples supplies synthetic public API examples and local demo data.
package apiexamples

import (
	"encoding/json"
	"fmt"
	"time"

	"stepolonia/apps/api/internal/content"
)

const (
	articleRouteNamespace = "articles"
	eventRouteNamespace   = "events"
	eventFeaturedField    = "featured"
	eventPriceField       = "price"
	eventRelatedField     = "related"
)

// Article returns the published Article shown in the public API documentation.
func Article() content.PublicItem {
	return localizedItem(content.PublicItem{
		ItemID:  "11111111-1111-4111-8111-111111111111",
		TypeKey: "article", SchemaNo: "1",
		PublicationID: "22222222-2222-4222-8222-222222222222",
		PublishedAt:   time.Date(2026, 12, 1, 10, 30, 0, 0, time.UTC),
		Author:        &content.PublicAuthor{Login: "redakcja", ProfileID: "dc9d9dc6-ffcd-40ba-9748-9ff6a566c7d7"},
		Language:      "pl", Slug: "welcome-to-stepolonia",
		Shared: map[string]content.PublicFieldValue{}, Relations: []content.PublicRelation{},
	}, articleRouteNamespace, "Polska społeczność w Kazachstanie", "Historie polskiej społeczności i zapowiedzi **wydarzeń**.")
}

// SecondArticle provides a second published item for offset pagination examples.
func SecondArticle() content.PublicItem {
	article := Article()
	return localizedItem(content.PublicItem{
		ItemID:  "88888888-8888-4888-8888-888888888888",
		TypeKey: article.TypeKey, SchemaNo: article.SchemaNo,
		PublicationID: "99999999-9999-4999-8999-999999999999",
		PublishedAt:   time.Date(2026, 11, 30, 15, 0, 0, 0, time.UTC),
		Language:      article.Language, Slug: "community-news",
		Shared: map[string]content.PublicFieldValue{}, Relations: []content.PublicRelation{},
	}, articleRouteNamespace, "Aktualności społeczności", "Przeczytaj najnowsze wiadomości z naszej społeczności.")
}

// Event returns the published Event with exact scalar codecs and an Article relation.
func Event() content.PublicItem {
	article := Article()
	return localizedItem(content.PublicItem{
		ItemID:  "44444444-4444-4444-8444-444444444444",
		TypeKey: "event", SchemaNo: article.SchemaNo,
		PublicationID: "55555555-5555-4555-8555-555555555555",
		PublishedAt:   time.Date(2026, 12, 1, 13, 0, 0, 0, time.UTC),
		Language:      article.Language, Slug: "community-meetup",
		Shared: map[string]content.PublicFieldValue{
			eventFeaturedField: {Kind: "boolean", Value: json.RawMessage(`true`)},
			eventPriceField:    {Kind: "decimal", Value: json.RawMessage(`"12.5"`)},
		},
		FieldLabels: map[string]string{
			eventFeaturedField: "Polecane",
			eventPriceField:    "Cena",
			eventRelatedField:  "O polskiej społeczności w Kazachstanie",
		},
		Relations: []content.PublicRelation{
			{FieldKey: eventRelatedField, Targets: []content.PublicTarget{
				{ItemID: article.ItemID, CanonicalURL: article.CanonicalURL},
			}},
		},
	}, eventRouteNamespace, "Spotkanie społeczności", "Porozmawiamy o historii polskiej społeczności w Kazachstanie.")
}

// DisplayMetadata expands the example's labels into the stored publication format.
func DisplayMetadata(item content.PublicItem) map[string]map[string]map[string]string {
	metadata := make(map[string]map[string]map[string]string, len(item.FieldLabels))
	for key, label := range item.FieldLabels {
		metadata[key] = map[string]map[string]string{item.Language: {"label": label}}
	}
	return metadata
}

// EventSchema defines the pinned Registry schema used by the synthetic Event.
// articleTypeID is the installation's initial Article type identity.
func EventSchema(articleTypeID string) content.TypeSchema {
	// Visibility and scopes apply only to this fixed demonstration schema.
	const (
		publicVisibility = "public"
		sharedScope      = "shared"
		localizedScope   = "localized"
		shortTextKind    = "string"
	)
	event := Event()
	schema := content.TypeSchema{
		TypeID: "66666666-6666-4666-8666-666666666666",
		Key:    event.TypeKey, Version: 1, SchemaNo: 1, RouteNamespace: eventRouteNamespace,
		Fields: []content.Definition{
			{Key: "title", Kind: shortTextKind, Scope: localizedScope, Visibility: publicVisibility, Required: true, Config: json.RawMessage(`{"min_length":1,"max_length":500}`)},
			{Key: "slug", Kind: shortTextKind, Scope: localizedScope, Visibility: publicVisibility, Required: true, Config: json.RawMessage(`{"slug":true,"max_length":200}`)},
			{Key: "body", Kind: "markdown", Scope: localizedScope, Visibility: publicVisibility, Required: true, Config: json.RawMessage(`{"min_length":1}`)},
			{Key: eventFeaturedField, Kind: "boolean", Scope: sharedScope, Visibility: publicVisibility, Config: json.RawMessage(`{}`)},
			{Key: eventPriceField, Kind: "decimal", Scope: sharedScope, Visibility: publicVisibility, Config: json.RawMessage(`{}`)},
			{Key: eventRelatedField, Kind: "relation", Scope: sharedScope, Visibility: publicVisibility, TargetTypeID: articleTypeID, Config: json.RawMessage(`{}`)},
		},
	}
	metadata := DisplayMetadata(event)
	for i := range schema.Fields {
		field := &schema.Fields[i]
		field.ID = fmt.Sprintf("77777777-7777-4777-8777-%012d", i+1)
		if labels, exists := metadata[field.Key]; exists {
			field.DisplayLabels, _ = json.Marshal(labels)
		}
	}
	return schema
}

func localizedItem(item content.PublicItem, namespace, title, body string) content.PublicItem {
	item.CanonicalURL = "/" + item.Language + "/" + namespace + "/" + item.Slug
	item.Translations = []content.PublicTranslation{
		{Language: item.Language, Slug: item.Slug, CanonicalURL: item.CanonicalURL},
	}
	item.Localized = map[string]content.PublicFieldValue{
		"title": stringValue(title),
		"slug":  stringValue(item.Slug),
		"body":  {Kind: "markdown", Value: quoted(body)},
	}
	return item
}

func stringValue(value string) content.PublicFieldValue {
	return content.PublicFieldValue{Kind: "string", Value: quoted(value)}
}

func quoted(value string) json.RawMessage {
	// JSON string encoding cannot fail for a Go string.
	raw, _ := json.Marshal(value)
	return raw
}
