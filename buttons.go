package main

import (
	"fmt"
	"strings"

	"maunium.net/go/mautrix/event"
	"maunium.net/go/mautrix/event/cmdschema"
	"maunium.net/go/mautrix/id"
)

// Unstable identifiers from MSC4604 (buttons in messages) and MSC4391 (bot commands).
const (
	ButtonsKey        = "com.beeper.msc4604.buttons"      // m.buttons
	ButtonPressKey    = "com.beeper.msc4604.button_press" // m.button_press
	BotCommandKey     = "org.matrix.msc4391.command"      // m.bot.command
	HideInvocationKey = "hide_invocation"
)

// EventCommandInvocation is the event type clients send for commands with hide_invocation: true.
var EventCommandInvocation = event.Type{Type: "org.matrix.msc4391.command_invocation", Class: event.MessageEventType}

type ButtonStyle string

const (
	StylePrimary   ButtonStyle = "primary"
	StyleSecondary ButtonStyle = "secondary"
	StyleSuccess   ButtonStyle = "success"
	StyleWarning   ButtonStyle = "warning"
	StyleDanger    ButtonStyle = "danger"
)

type ActionType string

const (
	ActionLink    ActionType = "link"
	ActionCopy    ActionType = "copy"
	ActionCommand ActionType = "command"
)

// Button is one entry in the m.buttons list.
type Button struct {
	ID          string        `json:"id"`
	Label       string        `json:"label,omitempty"`
	Icon        *ButtonIcon   `json:"icon,omitzero"`
	Style       ButtonStyle   `json:"style,omitempty"`
	Row         int           `json:"row,omitzero"`
	Action      *ButtonAction `json:"action,omitzero"` // nil = disabled button
	TargetUsers []id.UserID   `json:"target_users,omitempty"`
}

// ButtonIcon is an emoji and/or an image. When both are set, the image wins and the emoji is a fallback.
type ButtonIcon struct {
	Emoji string                   `json:"emoji,omitempty"`
	URL   id.ContentURIString      `json:"url,omitempty"`
	File  *event.EncryptedFileInfo `json:"file,omitzero"`
	Info  *event.FileInfo          `json:"info,omitzero"`
}

type ButtonAction struct {
	Type ActionType `json:"type"`
	// link
	URL string `json:"url,omitempty"`
	// copy
	Text string `json:"text,omitempty"`
	// command (MSC4391)
	Command        string       `json:"command,omitempty"`
	Parameters     []*Parameter `json:"parameters,omitempty"`
	HideInvocation bool         `json:"hide_invocation,omitzero"`
}

// Parameter is an MSC4391 command parameter, as embedded in a command button action.
// (mautrix's cmdschema.Parameter lacks static_default_value, literal_type and label.)
type Parameter struct {
	Key                string                         `json:"key"`
	Schema             *Schema                        `json:"schema"`
	Description        *event.ExtensibleTextContainer `json:"description,omitzero"`
	Optional           bool                           `json:"optional,omitzero"`
	StaticDefaultValue any                            `json:"static_default_value,omitzero"`
}

// Schema is an MSC4391 type schema: primitive, array, union or literal.
type Schema struct {
	SchemaType  cmdschema.SchemaType    `json:"schema_type"`
	Type        cmdschema.PrimitiveType `json:"type,omitempty"`         // primitive
	Items       *Schema                 `json:"items,omitzero"`         // array
	Variants    []*Schema               `json:"variants,omitempty"`     // union
	Value       any                     `json:"value,omitzero"`         // literal
	LiteralType string                  `json:"literal_type,omitempty"` // literal: boolean, integer or string
	Label       string                  `json:"label,omitempty"`        // literal: optional UI label
}

func Prim(t cmdschema.PrimitiveType) *Schema {
	return &Schema{SchemaType: cmdschema.SchemaTypePrimitive, Type: t}
}

func ArrayOf(items *Schema) *Schema {
	return &Schema{SchemaType: cmdschema.SchemaTypeArray, Items: items}
}

func UnionOf(variants ...*Schema) *Schema {
	return &Schema{SchemaType: cmdschema.SchemaTypeUnion, Variants: variants}
}

func Lit(value any, label string) *Schema {
	s := &Schema{SchemaType: cmdschema.SchemaTypeLiteral, Value: value, Label: label}
	switch value.(type) {
	case bool:
		s.LiteralType = "boolean"
	case int:
		s.LiteralType = "integer"
	default:
		s.LiteralType = "string"
	}
	return s
}

func Param(key string, schema *Schema, desc string) *Parameter {
	return &Parameter{Key: key, Schema: schema, Description: event.MakeExtensibleText(desc)}
}

func (p *Parameter) Opt() *Parameter {
	p.Optional = true
	return p
}

func (p *Parameter) Default(v any) *Parameter {
	p.StaticDefaultValue = v
	return p
}

func LinkAction(url string) *ButtonAction  { return &ButtonAction{Type: ActionLink, URL: url} }
func CopyAction(text string) *ButtonAction { return &ButtonAction{Type: ActionCopy, Text: text} }
func CommandAction(cmd string, params ...*Parameter) *ButtonAction {
	return &ButtonAction{Type: ActionCommand, Command: cmd, Parameters: params}
}
func HiddenCommandAction(cmd string, params ...*Parameter) *ButtonAction {
	a := CommandAction(cmd, params...)
	a.HideInvocation = true
	return a
}

// ButtonPress is the m.button_press object a client includes when a command button is clicked.
type ButtonPress struct {
	EventID  id.EventID `json:"event_id"`
	ButtonID string     `json:"button_id"`
}

// Message is a button-bearing m.room.message under construction.
type Message struct {
	Body    string
	HTML    string
	Buttons []*Button
	Thread  id.EventID // thread root, if any
	ReplyTo id.EventID
}

// fallbackText describes the buttons in plain text for clients that don't support MSC4604.
func fallbackText(buttons []*Button) (plain, html string) {
	if len(buttons) == 0 {
		return "", ""
	}
	var p, h strings.Builder
	p.WriteString("\n\nButtons:")
	h.WriteString("<br><br><b>Buttons:</b><ul>")
	for _, b := range buttons {
		name := b.Label
		if name == "" && b.Icon != nil {
			name = b.Icon.Emoji
		}
		if name == "" {
			name = b.ID
		}
		desc := "disabled"
		if b.Action != nil {
			switch b.Action.Type {
			case ActionLink:
				desc = "opens " + b.Action.URL
			case ActionCopy:
				desc = fmt.Sprintf("copies %q", b.Action.Text)
			case ActionCommand:
				desc = "runs /" + b.Action.Command
			}
		}
		fmt.Fprintf(&p, "\n• [%s] %s", name, desc)
		fmt.Fprintf(&h, "<li>[%s] %s</li>", escapeHTML(name), escapeHTML(desc))
	}
	h.WriteString("</ul>")
	return p.String(), h.String()
}

func escapeHTML(s string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;").Replace(s)
}

// content builds the raw m.room.message content (without relations).
func (m *Message) content() map[string]any {
	html := m.HTML
	if html == "" {
		html = escapeHTML(m.Body)
	}
	fbPlain, fbHTML := fallbackText(m.Buttons)
	c := map[string]any{
		"msgtype":        event.MsgText,
		"body":           m.Body + fbPlain,
		"format":         event.FormatHTML,
		"formatted_body": html + fbHTML,
		"m.mentions":     map[string]any{},
	}
	if m.Buttons != nil {
		c[ButtonsKey] = m.Buttons
	}
	return c
}

// Raw returns the full content including thread/reply relations.
func (m *Message) Raw() map[string]any {
	c := m.content()
	switch {
	case m.Thread != "":
		inReplyTo := m.ReplyTo
		fallingBack := false
		if inReplyTo == "" {
			inReplyTo = m.Thread
			fallingBack = true
		}
		c["m.relates_to"] = map[string]any{
			"rel_type":        event.RelThread,
			"event_id":        m.Thread,
			"is_falling_back": fallingBack,
			"m.in_reply_to":   map[string]any{"event_id": inReplyTo},
		}
	case m.ReplyTo != "":
		c["m.relates_to"] = map[string]any{"m.in_reply_to": map[string]any{"event_id": m.ReplyTo}}
	}
	return c
}

// EditRaw returns content that replaces target with this message (m.replace). Per MSC4604,
// only the buttons in the latest revision are valid.
func (m *Message) EditRaw(target id.EventID) map[string]any {
	newContent := m.content()
	c := m.content()
	c["body"] = "* " + c["body"].(string)
	c["formatted_body"] = "* " + c["formatted_body"].(string)
	c["m.new_content"] = newContent
	c["m.relates_to"] = map[string]any{"rel_type": event.RelReplace, "event_id": target}
	return c
}
