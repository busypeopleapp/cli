package richtext

import (
	"strings"
)

// PlainText is the text of a ProseMirror document, such as a block of a
// page, which has no Markdown of its own: paragraphs and blocks on their lines, list
// items after "- ", mentions by their label, marks dropped.
func PlainText(doc map[string]any) string {
	var b strings.Builder
	writeNode(&b, doc, "")
	return strings.TrimSpace(b.String())
}

// writeNode writes a node of a ProseMirror document, its block lines
// starting with prefix.
func writeNode(b *strings.Builder, node map[string]any, prefix string) {
	kind, _ := node["type"].(string)
	attrs, _ := node["attrs"].(map[string]any)
	switch kind {
	case "text":
		text, _ := node["text"].(string)
		b.WriteString(text)
		return
	case "hard_break", "hardBreak":
		b.WriteString("\n")
		b.WriteString(prefix)
		return
	case "mention":
		if label, ok := attrs["label"].(string); ok {
			b.WriteString("@")
			b.WriteString(label)
		}
		return
	}
	children, _ := node["content"].([]any)
	childPrefix := prefix
	switch kind {
	case "blockquote":
		childPrefix = prefix + "> "
	case "list_item", "listItem", "task_item", "taskItem":
		b.WriteString(prefix)
		b.WriteString("- ")
		childPrefix = prefix + "  "
	}
	for i, child := range children {
		c, ok := child.(map[string]any)
		if !ok {
			continue
		}
		block := isBlock(c)
		if block && (i != 0 || !isItem(kind)) {
			if b.Len() > 0 && !strings.HasSuffix(b.String(), "\n") {
				b.WriteString("\n")
			}
			if !isList(c) && !isItem(c["type"]) {
				b.WriteString(childPrefix)
			}
		}
		writeNode(b, c, childPrefix)
	}
}

// isBlock tells whether a node starts its own line.
func isBlock(node map[string]any) bool {
	switch node["type"] {
	case "text", "hard_break", "hardBreak", "mention", "emoji":
		return false
	}
	return true
}

// isList tells whether a node is a list.
func isList(node map[string]any) bool {
	switch node["type"] {
	case "bullet_list", "bulletList", "ordered_list", "orderedList", "task_list", "taskList":
		return true
	}
	return false
}

// isItem tells whether a node type is a list item.
func isItem(kind any) bool {
	switch kind {
	case "list_item", "listItem", "task_item", "taskItem":
		return true
	}
	return false
}
