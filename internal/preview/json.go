package preview

import (
	"bytes"
	"encoding/json"
)

// Keep the original literals, object order, duplicate keys and number precision.
type jsonNode struct {
	Key, Kind, Value, Close string
	Children                []*jsonNode
	Comma                   bool
}

func (doc *document) readJSON(data []byte) {
	if !json.Valid(data) {
		doc.InvalidJSON = true
		return
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	remaining := 12000
	var read func(int) *jsonNode
	read = func(depth int) *jsonNode {
		if depth > 64 || remaining == 0 {
			return nil
		}
		remaining--
		start := decoder.InputOffset()
		token, err := decoder.Token()
		if err != nil {
			return nil
		}
		node := &jsonNode{Value: string(bytes.TrimLeft(data[start:decoder.InputOffset()], ",: \t\r\n"))}
		switch token.(type) {
		case json.Delim:
			node.Close = "]"
			if node.Value == "{" {
				node.Close = "}"
			}
			for decoder.More() {
				var key string
				if node.Value == "{" {
					start := decoder.InputOffset()
					if _, err := decoder.Token(); err != nil {
						return nil
					}
					key = string(bytes.TrimLeft(data[start:decoder.InputOffset()], ", \t\r\n"))
				}
				child := read(depth + 1)
				if child == nil {
					return nil
				}
				child.Key, child.Comma = key, decoder.More()
				node.Children = append(node.Children, child)
			}
			if _, err := decoder.Token(); err != nil {
				return nil
			}
		case string:
			node.Kind = "string"
		case json.Number:
			node.Kind = "number"
		default:
			node.Kind = "literal"
		}
		return node
	}
	if tree := read(0); tree != nil {
		doc.Kind, doc.Tree = "json", tree
	}
}
