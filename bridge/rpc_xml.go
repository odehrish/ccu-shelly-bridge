package main

import (
	"bytes"
	"encoding/base64"
	"encoding/xml"
	"fmt"
	"io"
	"math"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// XML-RPC: Server fuer Anfragen der Logikschicht und Client fuer Rueckmeldungen.

type xmlNode struct {
	XMLName xml.Name
	Content string    `xml:",chardata"`
	Nodes   []xmlNode `xml:",any"`
}

func latin1Reader(charset string, input io.Reader) (io.Reader, error) {
	cs := strings.ToLower(charset)
	if cs == "iso-8859-1" || cs == "latin1" || cs == "iso8859-1" {
		b, err := io.ReadAll(input)
		if err != nil {
			return nil, err
		}
		var out bytes.Buffer
		for _, c := range b {
			out.WriteRune(rune(c))
		}
		return &out, nil
	}
	return input, nil
}

func parseXML(data []byte) (*xmlNode, error) {
	var root xmlNode
	dec := xml.NewDecoder(bytes.NewReader(data))
	dec.CharsetReader = latin1Reader
	if err := dec.Decode(&root); err != nil {
		return nil, err
	}
	return &root, nil
}

func (n *xmlNode) child(name string) *xmlNode {
	for i := range n.Nodes {
		if n.Nodes[i].XMLName.Local == name {
			return &n.Nodes[i]
		}
	}
	return nil
}

func xmlValue(v *xmlNode) any {
	if v == nil {
		return ""
	}
	if len(v.Nodes) == 0 {
		return v.Content
	}
	t := v.Nodes[0]
	s := strings.TrimSpace(t.Content)
	switch t.XMLName.Local {
	case "i4", "int", "i8":
		n, _ := strconv.Atoi(s)
		return n
	case "boolean":
		return s == "1" || strings.EqualFold(s, "true")
	case "double":
		f, _ := strconv.ParseFloat(s, 64)
		return f
	case "string":
		return t.Content
	case "base64":
		b, _ := base64.StdEncoding.DecodeString(s)
		return string(b)
	case "dateTime.iso8601":
		return s
	case "nil":
		return nil
	case "array":
		out := []any{}
		if d := t.child("data"); d != nil {
			for i := range d.Nodes {
				if d.Nodes[i].XMLName.Local == "value" {
					out = append(out, xmlValue(&d.Nodes[i]))
				}
			}
		}
		return out
	case "struct":
		out := map[string]any{}
		for i := range t.Nodes {
			m := &t.Nodes[i]
			if m.XMLName.Local != "member" {
				continue
			}
			name := m.child("name")
			if name == nil {
				continue
			}
			out[name.Content] = xmlValue(m.child("value"))
		}
		return out
	}
	return t.Content
}

func xmlEscape(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r == '<':
			b.WriteString("&lt;")
		case r == '>':
			b.WriteString("&gt;")
		case r == '&':
			b.WriteString("&amp;")
		case r == '"':
			b.WriteString("&quot;")
		case r > 126 || (r < 32 && r != '\n' && r != '\t' && r != '\r'):
			if r < 32 {
				b.WriteByte(' ')
			} else {
				fmt.Fprintf(&b, "&#%d;", r)
			}
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

func writeXMLValue(b *strings.Builder, v any) {
	b.WriteString("<value>")
	switch x := v.(type) {
	case nil:
		b.WriteString("<string></string>")
	case bool:
		if x {
			b.WriteString("<boolean>1</boolean>")
		} else {
			b.WriteString("<boolean>0</boolean>")
		}
	case int:
		fmt.Fprintf(b, "<i4>%d</i4>", x)
	case int64:
		fmt.Fprintf(b, "<i4>%d</i4>", x)
	case float64:
		if math.IsNaN(x) || math.IsInf(x, 0) {
			x = 0
		}
		fmt.Fprintf(b, "<double>%s</double>", strconv.FormatFloat(x, 'f', -1, 64))
	case string:
		b.WriteString("<string>" + xmlEscape(x) + "</string>")
	case []any:
		b.WriteString("<array><data>")
		for _, e := range x {
			writeXMLValue(b, e)
		}
		b.WriteString("</data></array>")
	case []string:
		b.WriteString("<array><data>")
		for _, e := range x {
			writeXMLValue(b, e)
		}
		b.WriteString("</data></array>")
	case []map[string]any:
		b.WriteString("<array><data>")
		for _, e := range x {
			writeXMLValue(b, e)
		}
		b.WriteString("</data></array>")
	case map[string]any:
		keys := make([]string, 0, len(x))
		for k := range x {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		b.WriteString("<struct>")
		for _, k := range keys {
			b.WriteString("<member><name>" + xmlEscape(k) + "</name>")
			writeXMLValue(b, x[k])
			b.WriteString("</member>")
		}
		b.WriteString("</struct>")
	default:
		b.WriteString("<string>" + xmlEscape(fmt.Sprint(x)) + "</string>")
	}
	b.WriteString("</value>")
}

type rpcFault struct {
	Code int
	Msg  string
}

func (f rpcFault) Error() string { return f.Msg }

func xmlResponse(v any, err error) []byte {
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8"?><methodResponse>`)
	if err != nil {
		code := -1
		if f, ok := err.(rpcFault); ok {
			code = f.Code
		}
		b.WriteString("<fault>")
		writeXMLValue(&b, map[string]any{"faultCode": code, "faultString": err.Error()})
		b.WriteString("</fault>")
	} else {
		b.WriteString("<params><param>")
		writeXMLValue(&b, v)
		b.WriteString("</param></params>")
	}
	b.WriteString("</methodResponse>")
	return []byte(b.String())
}

func parseMethodCall(data []byte) (string, []any, error) {
	root, err := parseXML(data)
	if err != nil {
		return "", nil, err
	}
	name := root.child("methodName")
	if name == nil {
		return "", nil, fmt.Errorf("methodName fehlt")
	}
	params := []any{}
	if ps := root.child("params"); ps != nil {
		for i := range ps.Nodes {
			if ps.Nodes[i].XMLName.Local == "param" {
				params = append(params, xmlValue(ps.Nodes[i].child("value")))
			}
		}
	}
	return strings.TrimSpace(name.Content), params, nil
}

// XML-RPC-Client fuer Rueckmeldungen an die Logikschicht
func xmlCall(url, method string, params ...any) (any, error) {
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8"?><methodCall><methodName>` + method + `</methodName><params>`)
	for _, p := range params {
		b.WriteString("<param>")
		writeXMLValue(&b, p)
		b.WriteString("</param>")
	}
	b.WriteString("</params></methodCall>")
	cl := &http.Client{Timeout: 20 * time.Second}
	resp, err := cl.Post(url, "text/xml", strings.NewReader(b.String()))
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)
	root, err := parseXML(data)
	if err != nil {
		return nil, err
	}
	if f := root.child("fault"); f != nil {
		return nil, fmt.Errorf("fault: %v", xmlValue(f.child("value")))
	}
	if ps := root.child("params"); ps != nil {
		if p := ps.child("param"); p != nil {
			return xmlValue(p.child("value")), nil
		}
	}
	return nil, nil
}

// Hilfen fuer lose typisierte Werte
func asString(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case nil:
		return ""
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	default:
		return fmt.Sprint(x)
	}
}

func asFloat(v any) float64 {
	switch x := v.(type) {
	case float64:
		return x
	case int:
		return float64(x)
	case int64:
		return float64(x)
	case bool:
		if x {
			return 1
		}
		return 0
	case string:
		f, _ := strconv.ParseFloat(strings.TrimSpace(x), 64)
		return f
	}
	return 0
}

func asBool(v any) bool {
	switch x := v.(type) {
	case bool:
		return x
	case int:
		return x != 0
	case float64:
		return x != 0
	case string:
		return x == "1" || strings.EqualFold(x, "true") || strings.EqualFold(x, "on")
	}
	return false
}

func toLatin1(s string) []byte {
	out := make([]byte, 0, len(s))
	for len(s) > 0 {
		r, n := utf8.DecodeRuneInString(s)
		s = s[n:]
		if r < 256 {
			out = append(out, byte(r))
		} else {
			out = append(out, '?')
		}
	}
	return out
}

func fromLatin1(b []byte) string {
	var sb strings.Builder
	for _, c := range b {
		sb.WriteRune(rune(c))
	}
	return sb.String()
}
