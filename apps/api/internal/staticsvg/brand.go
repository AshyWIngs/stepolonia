package staticsvg

import (
	"bytes"
	"encoding/xml"
	"io"
	"regexp"
	"strings"
)

// MaxBrandBytes bounds one uploaded logo or favicon, independently of the icon policy.
const MaxBrandBytes = 192 * 1024

const svgDefinitionsElement = "defs"

var (
	brandIdentifier = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_.-]{0,79}$`)
	brandClip       = regexp.MustCompile(`^url\(#[A-Za-z_][A-Za-z0-9_.-]{0,79}\)$`)
	brandPath       = regexp.MustCompile(`^[Mm][0-9eE.,+[:space:]MmLlHhVvCcSsQqTtAaZz-]+$`)
	brandPoints     = regexp.MustCompile(`^[0-9eE.,+[:space:]-]+$`)
	brandTransform  = regexp.MustCompile(`^(?:(?:matrix|translate|scale|rotate|skew[XY])\([0-9eE.,+[:space:]-]{1,80}\)[[:space:]]*){1,12}$`)
)

type brandDocument struct {
	stack []string
	nodes int
	shape bool
}

// NormalizeBrand accepts vector geometry, transforms and local clipping paths.
// Its returned document contains no active or remotely loaded content.
func NormalizeBrand(source string) (string, error) {
	if source == "" {
		return "", nil
	}
	if len(source) > MaxBrandBytes {
		return "", ErrInvalid
	}
	decoder := xml.NewDecoder(strings.NewReader(source))
	var result bytes.Buffer
	encoder := xml.NewEncoder(&result)
	var drawing brandDocument
	for {
		token, err := decoder.Token()
		if err == io.EOF {
			break
		}
		if err != nil || !drawing.encode(encoder, token) {
			return "", ErrInvalid
		}
	}
	if !drawing.shape || len(drawing.stack) != 0 || encoder.Flush() != nil || result.Len() > MaxBrandBytes {
		return "", ErrInvalid
	}
	return result.String(), nil
}

func (d *brandDocument) encode(encoder *xml.Encoder, token xml.Token) bool {
	switch value := token.(type) {
	case xml.StartElement:
		return d.start(encoder, value)
	case xml.EndElement:
		if len(d.stack) == 0 {
			return false
		}
		d.stack = d.stack[:len(d.stack)-1]
		return encoder.EncodeToken(xml.EndElement{Name: xml.Name{Local: value.Name.Local}}) == nil
	case xml.ProcInst:
		return value.Target == "xml" && d.nodes == 0
	case xml.CharData:
		return len(bytes.TrimSpace(value)) == 0 ||
			(len(d.stack) > 0 && d.stack[len(d.stack)-1] == "title" && encoder.EncodeToken(value) == nil)
	case xml.Comment:
		return true
	default:
		return false
	}
}

func (d *brandDocument) start(encoder *xml.Encoder, element xml.StartElement) bool {
	d.nodes++
	name := element.Name.Local
	_, shape := iconGeometry[name]
	root := len(d.stack) == 0
	if d.nodes > 256 || len(d.stack) >= 16 || (element.Name.Space != "" && element.Name.Space != svgNamespace) {
		return false
	}
	if root {
		if d.nodes != 1 || name != svgRootElement {
			return false
		}
	} else if !validBrandChild(d.stack[len(d.stack)-1], name, shape) {
		return false
	}
	out, ok := brandElement(element, root)
	if !ok || encoder.EncodeToken(out) != nil {
		return false
	}
	d.stack = append(d.stack, name)
	d.shape = d.shape || shape
	return true
}

func brandElement(element xml.StartElement, root bool) (xml.StartElement, bool) {
	name := element.Name.Local
	out := xml.StartElement{Name: xml.Name{Local: name}}
	if root {
		out.Attr = append(out.Attr, xml.Attr{Name: xml.Name{Local: svgNamespaceAttr}, Value: svgNamespace})
	}
	seen := make(map[string]bool, len(element.Attr))
	for _, attr := range element.Attr {
		key, value := attr.Name.Local, strings.TrimSpace(attr.Value)
		if seen[key] || attr.Name.Space != "" {
			return out, false
		}
		seen[key] = true
		if root && key == svgNamespaceAttr && value == svgNamespace {
			continue
		}
		if !validBrandAttribute(name, key, value) {
			return out, false
		}
		out.Attr = append(out.Attr, xml.Attr{Name: attr.Name, Value: value})
	}
	return out, iconRequiredAttributes(name, seen)
}

func validBrandChild(parent, name string, shape bool) bool {
	switch parent {
	case svgRootElement:
		return shape || name == "g" || name == svgDefinitionsElement || name == "title"
	case "g":
		return shape || name == "g" || name == svgDefinitionsElement
	case "clipPath":
		return shape || name == "g"
	case svgDefinitionsElement:
		return name == "clipPath"
	default:
		return false
	}
}

func validBrandAttribute(element, key, value string) bool {
	switch key {
	case "id":
		return brandIdentifier.MatchString(value)
	case "clip-path":
		return brandClip.MatchString(value)
	case "clip-rule":
		return value == "nonzero" || value == "evenodd"
	case "transform":
		return len(value) <= 768 && brandTransform.MatchString(value)
	case "role", "aria-label":
		return element == svgRootElement && validBrandAccessibility(key, value)
	case "d":
		return element == svgPathElement && brandPath.MatchString(value)
	case svgPointsAttribute:
		return (element == svgPolygonElement || element == svgPolylineElement) && brandPoints.MatchString(value)
	default:
		return validIconAttribute(element, key, value)
	}
}

func validBrandAccessibility(key, value string) bool {
	if key == "role" {
		return value == "img"
	}
	return len(value) <= 256
}
