package main

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"

	"github.com/rs/zerolog"

	"maunium.net/go/mautrix"
	"maunium.net/go/mautrix/commands"
	"maunium.net/go/mautrix/event"
	"maunium.net/go/mautrix/event/cmdschema"
	"maunium.net/go/mautrix/format"
	"maunium.net/go/mautrix/id"
)

type CE = commands.Event[*Bot]

type Bot struct {
	cli   *mautrix.Client
	cfg   *Config
	proc  *commands.Processor[*Bot]
	icons *Icons

	counterLock sync.Mutex
	counters    map[id.EventID]*counterState

	hideLock sync.RWMutex
	hideMode HideMode
}

// HideMode overrides hide_invocation on every command button the bot sends (and in its published
// MSC4391 command descriptions), so clients can be tested with both values.
type HideMode string

const (
	HideDefault HideMode = "default" // each demo's own choice
	HideOn      HideMode = "on"      // force hide_invocation: true
	HideOff     HideMode = "off"     // force hide_invocation: false
)

func (b *Bot) HideMode() HideMode {
	b.hideLock.RLock()
	defer b.hideLock.RUnlock()
	return b.hideMode
}

func (b *Bot) SetHideMode(mode HideMode) {
	b.hideLock.Lock()
	b.hideMode = mode
	b.hideLock.Unlock()
}

// applyHideMode rewrites hide_invocation on msg's command buttons according to the current mode.
func (b *Bot) applyHideMode(msg *Message) {
	mode := b.HideMode()
	if mode == HideDefault {
		return
	}
	changed := false
	for _, btn := range msg.Buttons {
		if btn.Action != nil && btn.Action.Type == ActionCommand {
			btn.Action.HideInvocation = mode == HideOn
			changed = true
		}
	}
	if changed {
		note := fmt.Sprintf("\n\n(hide_invocation forced %s on all command buttons)", mode)
		msg.Body += note
		if msg.HTML != "" {
			msg.HTML += fmt.Sprintf("<br><br><i>(<code>hide_invocation</code> forced <b>%s</b> on all command buttons)</i>", mode)
		}
	}
}

// commandHidden says whether a published command description should have hide_invocation: true.
func (b *Bot) commandHidden(command string) bool {
	switch b.HideMode() {
	case HideOn:
		return true
	case HideOff:
		return false
	default:
		return hiddenCommands[command]
	}
}

func NewBot(cli *mautrix.Client, cfg *Config) *Bot {
	b := &Bot{cli: cli, cfg: cfg, counters: make(map[id.EventID]*counterState), hideMode: HideDefault}
	b.proc = commands.NewProcessor[*Bot](cli)
	b.proc.Meta = b
	b.proc.LogArgs = true
	// Accept any configured sigil for text commands ("!demo", "/demo"). Structured MSC4391
	// commands (m.bot.command) have no sigil, so they always pass; mautrix has already checked
	// that m.mentions contains only the bot.
	b.proc.PreValidator = commands.FuncPreValidator[*Bot](func(ce *CE) bool {
		if msg, ok := ce.Content.Parsed.(*event.MessageEventContent); ok && msg.MSC4391BotCommand != nil {
			return true
		}
		for _, prefix := range cfg.Prefixes {
			if strings.HasPrefix(ce.Command, prefix) && len(ce.Command) > len(prefix) {
				ce.Command = ce.Command[len(prefix):]
				return true
			}
		}
		return false
	})
	b.proc.Register(b.handlers()...)
	return b
}

// Init uploads icon images and publishes MSC4391 command descriptions into the room.
func (b *Bot) Init(ctx context.Context) {
	log := zerolog.Ctx(ctx)
	icons, err := UploadIcons(ctx, b.cli)
	if err != nil {
		log.Warn().Err(err).Msg("Failed to upload icon images, image icon demos will use emoji only")
	}
	b.icons = icons
	b.publishCommands(ctx)
}

// publishCommands publishes (or updates) the description of every command. It returns false if
// the bot isn't allowed to send state events in the room.
func (b *Bot) publishCommands(ctx context.Context) bool {
	log := zerolog.Ctx(ctx)
	for _, spec := range b.proc.AllSpecs() {
		if err := spec.Validate(); err != nil {
			log.Err(err).Str("command", spec.Command).Msg("Invalid command spec, not publishing")
			continue
		}
		// mautrix's cmdschema.EventContent has no hide_invocation field, so add it via a raw map.
		raw, _ := json.Marshal(spec)
		var content map[string]any
		_ = json.Unmarshal(raw, &content)
		if b.commandHidden(spec.Command) {
			content[HideInvocationKey] = true
		}
		_, err := b.cli.SendStateEvent(ctx, b.cfg.RoomID, event.StateMSC4391BotCommand, spec.StateKey(b.cli.UserID), content)
		if err != nil {
			log.Warn().Err(err).Str("command", spec.Command).
				Msg("Failed to publish command description (does the bot have permission to send state events?)")
			return false
		}
	}
	log.Info().Int("count", len(b.proc.AllSpecs())).Msg("Published MSC4391 command descriptions")
	return true
}

// HandleEvent feeds both visible (m.room.message) and hidden (command_invocation) commands into
// the mautrix command processor.
func (b *Bot) HandleEvent(ctx context.Context, evt *event.Event) {
	if evt.Type == EventCommandInvocation {
		msg, ok := evt.Content.Parsed.(*event.MessageEventContent)
		if !ok || msg.MSC4391BotCommand == nil {
			return
		}
		// The processor only understands m.room.message, so present the hidden invocation as one.
		// A private marker in the raw content lets isHidden() tell it apart later.
		copied := *evt
		copied.Type = event.EventMessage
		if msg.MsgType == "" {
			msg.MsgType = event.MsgText
		}
		copied.Content.Raw = withHiddenMarker(evt.Content.Raw)
		evt = &copied
	}
	b.proc.Process(ctx, evt)
}

const hiddenMarker = "fi.mau.msc4604_bot.hidden_invocation"

func withHiddenMarker(raw map[string]any) map[string]any {
	out := make(map[string]any, len(raw)+1)
	for k, v := range raw {
		out[k] = v
	}
	out[hiddenMarker] = true
	return out
}

func isHidden(ce *CE) bool {
	v, _ := ce.Content.Raw[hiddenMarker].(bool)
	return v
}

// buttonPress extracts m.button_press from the invocation, if this command came from a button.
func buttonPress(ce *CE) *ButtonPress {
	raw, ok := ce.Content.Raw[ButtonPressKey]
	if !ok {
		return nil
	}
	data, _ := json.Marshal(raw)
	var bp ButtonPress
	if json.Unmarshal(data, &bp) != nil || bp.EventID == "" {
		return nil
	}
	return &bp
}

func threadOf(ce *CE) id.EventID {
	if msg, ok := ce.Content.Parsed.(*event.MessageEventContent); ok {
		return msg.RelatesTo.GetThreadParent()
	}
	return ""
}

// relate puts msg in the same thread as ce, replying to the command. Hidden invocations aren't shown
// in the timeline, so those reply to the button message instead.
func relate(ce *CE, msg *Message) {
	if msg.Thread == "" {
		msg.Thread = threadOf(ce)
	}
	if msg.ReplyTo == "" {
		if isHidden(ce) {
			if bp := buttonPress(ce); bp != nil {
				msg.ReplyTo = bp.EventID
			}
		} else {
			msg.ReplyTo = ce.ID
		}
	}
}

func (b *Bot) sendRaw(ce *CE, content map[string]any) id.EventID {
	resp, err := b.cli.SendMessageEvent(ce.Ctx, ce.RoomID, event.EventMessage, content)
	if err != nil {
		ce.Log.Err(err).Msg("Failed to send message")
		return ""
	}
	return resp.EventID
}

func (b *Bot) send(ce *CE, msg *Message) id.EventID {
	relate(ce, msg)
	b.applyHideMode(msg)
	return b.sendRaw(ce, msg.Raw())
}

func (b *Bot) edit(ce *CE, target id.EventID, msg *Message) {
	b.applyHideMode(msg)
	b.sendRaw(ce, msg.EditRaw(target))
}

// notice sends an m.notice (so other bots, including this one, ignore it).
func (b *Bot) notice(ce *CE, html string) {
	msg := &Message{Body: format.HTMLToText(html), HTML: html}
	relate(ce, msg)
	raw := msg.Raw()
	raw["msgtype"] = event.MsgNotice
	b.sendRaw(ce, raw)
}

// reportInvocation describes exactly what the client sent, which is the useful part when testing
// a client's MSC4604 implementation.
func (b *Bot) reportInvocation(ce *CE, title string) {
	var sb strings.Builder
	fmt.Fprintf(&sb, "<b>%s</b><ul>", escapeHTML(title))
	cmd := ce.Command
	if len(ce.ParentCommands) > 0 {
		cmd = strings.Join(ce.ParentCommands, " ") + " " + cmd
	}
	fmt.Fprintf(&sb, "<li>command: <code>%s</code></li>", escapeHTML(cmd))
	fmt.Fprintf(&sb, "<li>sender: %s</li>", escapeHTML(ce.Sender.String()))
	msg, _ := ce.Content.Parsed.(*event.MessageEventContent)
	switch {
	case isHidden(ce):
		fmt.Fprintf(&sb, "<li>invocation: hidden (<code>%s</code>)</li>", EventCommandInvocation.Type)
	case msg != nil && msg.MSC4391BotCommand != nil:
		fmt.Fprintf(&sb, "<li>invocation: visible <code>m.room.message</code> with <code>%s</code>, body <code>%s</code></li>", BotCommandKey, escapeHTML(msg.Body))
	default:
		fmt.Fprintf(&sb, "<li>invocation: plain text <code>%s</code></li>", escapeHTML(ce.RawInput))
	}
	if len(ce.StructuredArgs) > 0 {
		fmt.Fprintf(&sb, "<li>arguments: <code>%s</code></li>", escapeHTML(string(ce.StructuredArgs)))
	}
	if bp := buttonPress(ce); bp != nil {
		fmt.Fprintf(&sb, "<li>button: <code>%s</code> on %s</li>", escapeHTML(bp.ButtonID), escapeHTML(bp.EventID.String()))
	} else {
		sb.WriteString("<li>button: none (no <code>" + ButtonPressKey + "</code>)</li>")
	}
	if t := threadOf(ce); t != "" {
		fmt.Fprintf(&sb, "<li>thread: %s</li>", escapeHTML(t.String()))
	}
	sb.WriteString("</ul>")
	b.notice(ce, sb.String())
}

func noParams() []*cmdschema.Parameter { return []*cmdschema.Parameter{} }

// hiddenCommands get hide_invocation: true in their published MSC4391 description (in HideDefault mode).
var hiddenCommands = map[string]bool{"secret": true, "counter inc": true, "counter dec": true, "counter reset": true, "counter lock": true}
