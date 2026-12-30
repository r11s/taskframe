// format.go: writing a task.json in the layout of the other files: short lists on one line, the order of the keys
// kept.

package tasks

import (
	"bytes"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
)

// node is a piece of JSON with the order of its keys kept.
type node struct {
	kind  byte // 'o' object, 'a' array, 's' scalar
	text  string
	keys  []string
	items []node
}

func readNode(dec *json.Decoder) (node, error) {
	tok, err := dec.Token()
	if err != nil {
		return node{}, err
	}
	switch v := tok.(type) {
	case json.Delim:
		if v == '{' {
			n := node{kind: 'o'}
			for dec.More() {
				kt, err := dec.Token()
				if err != nil {
					return node{}, err
				}
				child, err := readNode(dec)
				if err != nil {
					return node{}, err
				}
				n.keys = append(n.keys, kt.(string))
				n.items = append(n.items, child)
			}
			_, err := dec.Token()
			return n, err
		}
		n := node{kind: 'a'}
		for dec.More() {
			child, err := readNode(dec)
			if err != nil {
				return node{}, err
			}
			n.items = append(n.items, child)
		}
		_, err := dec.Token()
		return n, err
	case string:
		return node{kind: 's', text: quote(v)}, nil
	case json.Number:
		return node{kind: 's', text: v.String()}, nil
	case bool:
		return node{kind: 's', text: strconv.FormatBool(v)}, nil
	case nil:
		return node{kind: 's', text: "null"}, nil
	}
	return node{}, errors.New("unexpected JSON")
}

// quote writes a string as JSON without turning < > & into \u escapes (commands have them).
func quote(s string) string {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(s)
	return strings.TrimRight(buf.String(), "\n")
}

const inlineWidth = 100

func (n node) write(buf *bytes.Buffer, indent string) {
	switch n.kind {
	case 's':
		buf.WriteString(n.text)
	case 'a':
		if len(n.items) == 0 {
			buf.WriteString("[]")
			return
		}
		simple := true
		parts := make([]string, len(n.items))
		for i, it := range n.items {
			if it.kind != 's' {
				simple = false
				break
			}
			parts[i] = it.text
		}
		if simple {
			line := "[" + strings.Join(parts, ", ") + "]"
			if len(indent)+len(line) <= inlineWidth {
				buf.WriteString(line)
				return
			}
		}
		buf.WriteString("[\n")
		for i, it := range n.items {
			buf.WriteString(indent + "  ")
			it.write(buf, indent+"  ")
			if i < len(n.items)-1 {
				buf.WriteByte(',')
			}
			buf.WriteByte('\n')
		}
		buf.WriteString(indent + "]")
	case 'o':
		if len(n.items) == 0 {
			buf.WriteString("{}")
			return
		}
		buf.WriteString("{\n")
		for i, it := range n.items {
			buf.WriteString(indent + "  " + quote(n.keys[i]) + ": ")
			it.write(buf, indent+"  ")
			if i < len(n.items)-1 {
				buf.WriteByte(',')
			}
			buf.WriteByte('\n')
		}
		buf.WriteString(indent + "}")
	}
}

// FormatTask writes a JSON text in the layout of the task files: two blanks, the order of the keys kept, lists of
// words on one line when they fit. LF line ends and one at the end.
func FormatTask(data []byte) ([]byte, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	n, err := readNode(dec)
	if err != nil {
		return nil, err
	}
	if _, err := dec.Token(); err == nil {
		return nil, errors.New("more than one value")
	}
	var buf bytes.Buffer
	n.write(&buf, "")
	buf.WriteByte('\n')
	return buf.Bytes(), nil
}
