package readers

import (
	"bytes"
	"encoding/xml"
	"errors"
	"io"
	"strings"

	"github.com/HolyArrs/holyarrs/app/backend/internal/core/outbound"
)

// xmlRow holds one <item>: each child as its local name ("seeders" for
// <nyaa:seeders>), attributes as "enclosure@url", and Torznab or Newznab
// <attr name="seeders" value="12"/> as "attr:seeders".
type xmlRow map[string]string

func (r xmlRow) get(path, _ string) (string, bool) {
	v, ok := r[path]
	return v, ok
}

func xmlRows(raw []byte) ([]row, error) {
	// A character XML does not allow would cut the list short at that name.
	d := xml.NewDecoder(bytes.NewReader(outbound.CleanXML(raw, "")))
	d.Strict = false
	d.Entity = xml.HTMLEntity
	var out []row
	feed := false
	var cur xmlRow
	var name string
	var text strings.Builder
	for {
		tok, err := d.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			if !feed {
				return nil, ErrNotList
			}
			break // keep what was read before a broken tail
		}
		switch t := tok.(type) {
		case xml.StartElement:
			l := t.Name.Local
			switch {
			case l == "rss" || l == "feed" || l == "channel":
				feed = true
			case cur == nil && (l == "item" || l == "entry"):
				cur = xmlRow{}
			case cur != nil:
				if l == "attr" {
					var k, v string
					for _, a := range t.Attr {
						switch a.Name.Local {
						case "name":
							k = a.Value
						case "value":
							v = a.Value
						}
					}
					if k != "" {
						if _, seen := cur["attr:"+k]; !seen {
							cur["attr:"+k] = v
						}
					}
					continue
				}
				for _, a := range t.Attr {
					if _, seen := cur[l+"@"+a.Name.Local]; !seen {
						cur[l+"@"+a.Name.Local] = a.Value
					}
				}
				name = l
				text.Reset()
			}
		case xml.CharData:
			if cur != nil && name != "" {
				text.Write(t)
			}
		case xml.EndElement:
			l := t.Name.Local
			if cur != nil && (l == "item" || l == "entry") {
				out = append(out, cur)
				cur, name = nil, ""
				continue
			}
			if cur != nil && l == name {
				if _, seen := cur[name]; !seen {
					cur[name] = strings.TrimSpace(text.String())
				}
				name = ""
			}
		}
	}
	if !feed {
		return nil, ErrNotList
	}
	return out, nil
}
