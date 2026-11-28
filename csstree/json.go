package csstree

import (
	"bytes"
	"encoding/json"
)

// marshalNode writes a node as JSON.stringify writes the plain object of
// CSSTree's toPlainObject, without loc.source.
func marshalNode(n Node) ([]byte, error) {
	var buf bytes.Buffer
	if err := writeNode(&buf, n); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func writeNode(buf *bytes.Buffer, n Node) error {
	if n == nil || isNilNode(n) {
		buf.WriteString("null")
		return nil
	}
	buf.WriteString(`{"type":`)
	writeString(buf, n.Type())
	buf.WriteString(`,"loc":`)
	if loc := n.GetLoc(); loc == nil {
		buf.WriteString("null")
	} else {
		b, _ := json.Marshal(loc)
		buf.Write(b)
	}
	for _, f := range n.fields() {
		buf.WriteByte(',')
		writeString(buf, f.name)
		buf.WriteByte(':')
		if err := writeValue(buf, f.value); err != nil {
			return err
		}
	}
	buf.WriteByte('}')
	return nil
}

func writeValue(buf *bytes.Buffer, v any) error {
	switch v := v.(type) {
	case nil:
		buf.WriteString("null")
	case Node:
		return writeNode(buf, v)
	case []Node:
		if v == nil {
			buf.WriteString("null")
			return nil
		}
		buf.WriteByte('[')
		for i, c := range v {
			if i > 0 {
				buf.WriteByte(',')
			}
			if err := writeNode(buf, c); err != nil {
				return err
			}
		}
		buf.WriteByte(']')
	case string:
		writeString(buf, v)
	default:
		b, err := json.Marshal(v)
		if err != nil {
			return err
		}
		buf.Write(b)
	}
	return nil
}

func writeString(buf *bytes.Buffer, s string) {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(s)
	buf.Write(bytes.TrimSuffix(b.Bytes(), []byte("\n")))
}
