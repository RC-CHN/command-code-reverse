package session

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"hash"
	"io"

	"github.com/RC-CHN/command-code-reverse/proxy/internal/convert"
)

// Framing makes adjacent fields unambiguous without retaining their contents.
func field(h hash.Hash, value []byte) {
	var size [8]byte
	binary.BigEndian.PutUint64(size[:], uint64(len(value)))
	_, _ = h.Write(size[:])
	_, _ = h.Write(value)
}

type contentDigest struct {
	parts, text hash.Hash
	hasText     bool
}

func newContentDigest() *contentDigest {
	return &contentDigest{parts: sha256.New(), text: sha256.New()}
}

func (c *contentDigest) writeText(text string) {
	if text == "" {
		return
	}
	c.hasText = true
	_, _ = io.WriteString(c.text, text)
}

func (c *contentDigest) flushText() {
	if !c.hasText {
		return
	}
	field(c.parts, []byte("text"))
	field(c.parts, c.text.Sum(nil))
	c.text.Reset()
	c.hasText = false
}

func (c *contentDigest) sum() []byte {
	c.flushText()
	return c.parts.Sum(nil)
}

func messageContent(m convert.Message) []byte {
	c := newContentDigest()
	var text string
	if json.Unmarshal(m.Content, &text) == nil {
		c.writeText(text)
	} else {
		for _, part := range m.ContentParts() {
			switch part.Type {
			case "text":
				c.writeText(part.Text)
			case "image_url":
				if part.ImageURL != nil {
					c.flushText()
					field(c.parts, []byte("image"))
					image := sha256.Sum256([]byte(part.ImageURL.URL))
					field(c.parts, image[:])
				}
			}
		}
	}
	return c.sum()
}

func canonicalArguments(raw string) []byte {
	if raw == "" {
		return []byte("{}")
	}
	decoder := json.NewDecoder(bytes.NewBufferString(raw))
	decoder.UseNumber()
	var value any
	if decoder.Decode(&value) == nil {
		var tail any
		if decoder.Decode(&tail) == io.EOF {
			if out, err := json.Marshal(value); err == nil {
				return out
			}
		}
	}
	return []byte(raw)
}

func toolDigest(h hash.Hash, id, name, arguments string) {
	field(h, []byte(id))
	field(h, []byte(name))
	field(h, canonicalArguments(arguments))
}

func messageDigest(role string, content, tools []byte, toolID string) []byte {
	h := sha256.New()
	field(h, []byte(role))
	field(h, content)
	field(h, tools)
	field(h, []byte(toolID))
	return h.Sum(nil)
}

func digestMessage(m convert.Message) []byte {
	tools := sha256.New()
	for _, call := range m.ToolCalls {
		toolDigest(tools, call.ID, call.Function.Name, call.Function.Arguments)
	}
	return messageDigest(m.Role, messageContent(m), tools.Sum(nil), m.ToolCallID)
}

func advance(prefix, message []byte) []byte {
	h := sha256.New()
	field(h, prefix)
	field(h, message)
	return h.Sum(nil)
}

// ResponseDigest hashes streaming chunks without buffering the response. The
// resulting digest matches a client's assembled assistant message, including
// tool calls. Optional reasoning is excluded because clients often omit it.
type ResponseDigest struct {
	content *contentDigest
	tools   hash.Hash
}

func NewResponseDigest() *ResponseDigest {
	return &ResponseDigest{content: newContentDigest(), tools: sha256.New()}
}

func (d *ResponseDigest) Text(text string)                { d.content.writeText(text) }
func (d *ResponseDigest) Tool(id, name, arguments string) { toolDigest(d.tools, id, name, arguments) }
func (d *ResponseDigest) sum() []byte {
	return messageDigest("assistant", d.content.sum(), d.tools.Sum(nil), "")
}

func digestHex(value []byte) string { return hex.EncodeToString(value) }
