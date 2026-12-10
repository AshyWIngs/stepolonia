package content

import (
	"encoding/json"
	"testing"
)

func TestConditionalBlockUsesAccessibleText(t *testing.T) {
	const summaryID = "trigger-id"
	layout := resolvedLayout{fields: map[string]string{summaryID: "summary"}}
	b := PresentationBlock{Kind: headingBlock, Captions: map[string]string{"ru": "О программе"}, OmitIfFieldID: summaryID}
	item := PublicItem{Language: "ru", Localized: map[string]PublicFieldValue{}}
	if _, shown := layout.displayBlock(b, item); !shown {
		t.Fatal("an absent projected value hid a block")
	}
	item.Localized["summary"] = PublicFieldValue{Kind: kindText, Value: json.RawMessage(`"   "`)}
	if _, shown := layout.displayBlock(b, item); !shown {
		t.Fatal("a blank value hid a block")
	}
	item.Localized["summary"] = PublicFieldValue{Kind: kindText, Value: json.RawMessage(`"Программа фестиваля"`)}
	if _, shown := layout.displayBlock(b, item); shown {
		t.Fatal("a visible summary should hide the fallback")
	}
	delete(layout.fields, summaryID)
	if _, shown := layout.displayBlock(b, item); !shown {
		t.Fatal("a retired or hidden field affected the published layout")
	}
}

func TestMarkdownCoverKeepsAccessibleDescription(t *testing.T) {
	const path = ImagePath + "6b7a387e-0de2-4d49-8a32-0203c34968c3"
	covers := map[string]string{"pl": "Widok na *Wisłę*", "en": "View across the *Vistula*", "kk": "*Висла* өзені", "ru": "*Вид* на Вислу"}
	labels := map[string]string{"pl": "Widok na Wisłę", "en": "View across the Vistula", "kk": "Висла өзені", "ru": "Вид на Вислу"}
	for lang, cover := range covers {
		t.Run(lang, func(t *testing.T) {
			value, err := json.Marshal("![External](/other.png)\n\n![" + cover + "](" + path + ")")
			if err != nil {
				t.Fatal(err)
			}
			item := PublicItem{Language: lang, Localized: map[string]PublicFieldValue{"cover": {Kind: kindMarkdown, Value: value}}}
			url, label := displayImage(item, "cover", "")
			if url != path || label != labels[lang] {
				t.Fatalf("wrong managed cover: %q %q", url, label)
			}
		})
	}
}
