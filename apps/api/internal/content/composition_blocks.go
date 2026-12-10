package content

import (
	"encoding/json"
	"net/url"
	"strings"
)

func selectedRelation(item PublicItem, key string) (PublicTarget, bool) {
	targets := selectedTargets(item, key)
	if len(targets) == 0 {
		return PublicTarget{}, false
	}
	return targets[0], true
}

func selectedTargets(item PublicItem, key string) []PublicTarget {
	for _, relation := range item.Relations {
		if relation.FieldKey == key {
			return relation.Targets
		}
	}
	return nil
}

func selectedScalar(item PublicItem, key string) (PublicFieldValue, bool) {
	if value, ok := item.Localized[key]; ok {
		return value, true
	}
	value, ok := item.Shared[key]
	return value, ok
}

func (layout resolvedLayout) displayBlock(b PresentationBlock, item PublicItem) (DisplayBlock, bool) {
	if layout.omits(b, item) {
		return DisplayBlock{}, false
	}
	key := layout.fields[b.FieldID]
	out := DisplayBlock{Kind: b.Kind, Label: b.Captions[item.Language], Format: b.Format, Tone: b.Tone}
	if b.LabelFieldID != "" {
		out.Label = boundText(item, layout.fields[b.LabelFieldID])
	}
	switch b.Kind {
	case resultsBlock:
		return out, true
	case fieldBlock:
		return out.field(item, key)
	case headingBlock:
		if b.FieldID != "" {
			out.Label = boundText(item, key)
		}
		return out, strings.TrimSpace(out.Label) != ""
	case kindImage:
		out.URL, out.Label = displayImage(item, key, out.Label)
		return out, out.URL != ""
	case linkBlock:
		out.URL = layout.linkURL(item, b)
		return out, out.Label != "" && out.URL != ""
	default:
		return out, false
	}
}

func (layout resolvedLayout) omits(b PresentationBlock, item PublicItem) bool {
	key, exists := layout.fields[b.OmitIfFieldID]
	if !exists {
		return false
	}
	value, ok := selectedScalar(item, key)
	return ok && (value.Kind == kindString || value.Kind == kindText) && strings.TrimSpace(boundText(item, key)) != ""
}

func (out DisplayBlock) field(item PublicItem, key string) (DisplayBlock, bool) {
	out.FieldKey = key
	out.Label = item.FieldLabels[key]
	if value, ok := selectedScalar(item, key); ok {
		out.Value = &value
		return out, true
	}
	if target, ok := selectedRelation(item, key); ok {
		out.Kind = linkBlock
		out.URL = target.CanonicalURL
		return out, true
	}
	return out, false
}

func (layout resolvedLayout) linkURL(item PublicItem, b PresentationBlock) string {
	if b.FieldID != "" {
		target, _ := selectedRelation(item, layout.fields[b.FieldID])
		return target.CanonicalURL
	}
	namespace := layout.sources[b.SourceTypeID].namespace
	if b.DestinationFieldID != "" {
		namespace = boundText(item, layout.fields[b.DestinationFieldID])
	}
	return collectionURL(item.Language, namespace)
}

func collectionURL(language, namespace string) string {
	if !registeredNamespace(namespace) {
		return ""
	}
	return "/" + url.PathEscape(language) + "/" + url.PathEscape(namespace)
}

func displayImage(item PublicItem, key, label string) (string, string) {
	value, ok := selectedScalar(item, key)
	if !ok {
		return "", label
	}
	var source string
	if json.Unmarshal(value.Value, &source) != nil {
		return "", label
	}
	if value.Kind == kindImage {
		if id, ok := strings.CutPrefix(source, ImagePath); ok && validImageID(id) {
			return source, label
		}
		return "", label
	}
	path, alt := firstManagedImage(source)
	if label == "" {
		label = alt
	}
	return path, label
}
