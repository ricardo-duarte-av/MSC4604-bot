package main

import (
	"fmt"
	"strings"

	"maunium.net/go/mautrix/commands"
	"maunium.net/go/mautrix/event"
	"maunium.net/go/mautrix/event/cmdschema"
	"maunium.net/go/mautrix/id"
)

type H = commands.Handler[*Bot]

func desc(s string) *event.ExtensibleTextContainer { return event.MakeExtensibleText(s) }

func (b *Bot) handlers() []*H {
	return []*H{
		// Demo generators.
		{Name: "help", Aliases: []string{"commands"}, Description: desc("List the bot's commands"), Parameters: noParams(), Func: b.cmdHelp},
		{Name: "demo", Aliases: []string{"all"}, Description: desc("Send every MSC4604 demo message"), Parameters: noParams(), Func: b.cmdAll},
		{Name: "styles", Description: desc("Buttons in every style"), Parameters: noParams(), Func: b.cmdStyles},
		{Name: "actions", Description: desc("Buttons with every action type"), Parameters: noParams(), Func: b.cmdActions},
		{Name: "icons", Description: desc("Label, emoji and image icon combinations"), Parameters: noParams(), Func: b.cmdIcons},
		{Name: "rows", Description: desc("Buttons laid out in rows"), Parameters: noParams(), Func: b.cmdRows},
		{Name: "targeted", Description: desc("Buttons restricted with target_users"), Parameters: noParams(), Func: b.cmdTargeted},
		{Name: "disabled", Description: desc("Buttons without an action (disabled)"), Parameters: noParams(), Func: b.cmdDisabled},
		{Name: "thread", Description: desc("Buttons inside a thread"), Parameters: noParams(), Func: b.cmdThread},
		{
			// Optional params are only parsed positionally from text if they're the tail param.
			Name: "hide", Aliases: []string{"hidden", "hide_invocation"}, Func: b.cmdHide, TailParam: "mode",
			Description: desc("Force hide_invocation on/off on all command buttons, or back to each demo's default. No argument toggles on/off."),
			Parameters: []*cmdschema.Parameter{{
				Key: "mode", Schema: cmdschema.Enum("on", "off", "default"), Optional: true,
				Description: desc("on, off or default; omit to toggle"),
			}},
		},
		{Name: "params", Description: desc("Command buttons with every MSC4391 parameter type"), Parameters: noParams(), Func: b.cmdParams},
		{
			Name: "counter", Description: desc("A message whose buttons are updated with edits"), Parameters: noParams(), Func: b.cmdCounter,
			Subcommands: []*H{
				{Name: "inc", Description: desc("Counter +1 (button only)"), Parameters: noParams(), Func: b.counterOp("inc")},
				{Name: "dec", Description: desc("Counter -1 (button only)"), Parameters: noParams(), Func: b.counterOp("dec")},
				{Name: "reset", Description: desc("Reset counter (button only)"), Parameters: noParams(), Func: b.counterOp("reset")},
				{Name: "lock", Description: desc("Disable all counter buttons (button only)"), Parameters: noParams(), Func: b.counterOp("lock")},
			},
		},

		// Targets for command buttons. Each one reports exactly what the client sent.
		{Name: "ping", Description: desc("Reply with pong and invocation details"), Parameters: noParams(), Func: b.cmdPing},
		{
			Name: "meow", Description: desc("Meow a number of times"), Func: b.cmdMeow, TailParam: "count",
			Parameters: []*cmdschema.Parameter{{
				Key: "count", Schema: cmdschema.PrimitiveTypeInteger.Schema(), Optional: true,
				Description: desc("Number of meows to send"),
			}},
		},
		{
			Name: "echo", Description: desc("Echo the arguments the client sent"), Func: b.cmdEcho, TailParam: "text",
			Parameters: []*cmdschema.Parameter{{
				Key: "text", Schema: cmdschema.PrimitiveTypeString.Schema(), Optional: true,
				Description: desc("Text to echo"),
			}},
		},
		{Name: "secret", Description: desc("A hide_invocation command"), Parameters: noParams(), Func: b.cmdSecret},
	}
}

func (b *Bot) prefix() string { return b.cfg.Prefixes[0] }

func (b *Bot) cmdHelp(ce *CE) {
	p := b.prefix()
	var sb strings.Builder
	fmt.Fprintf(&sb, "<b>MSC4604 buttons demo bot</b><br>Prefixes: <code>%s</code>. MSC4391 structured commands are also accepted.<br><br>",
		escapeHTML(strings.Join(b.cfg.Prefixes, " ")))
	sb.WriteString("<b>Demos</b><ul>")
	for _, c := range []string{"demo", "styles", "actions", "icons", "rows", "targeted", "disabled", "thread", "params", "counter"} {
		h := b.proc.GetHandler(c)
		fmt.Fprintf(&sb, "<li><code>%s%s</code> – %s</li>", p, c, escapeHTML(h.Description.Text[0].Body))
	}
	fmt.Fprintf(&sb, "</ul><b>Settings</b><ul><li><code>%shide [on|off|default]</code> – %s (now: <b>%s</b>)</li>",
		p, escapeHTML(b.proc.GetHandler("hide").Description.Text[0].Body), b.HideMode())
	sb.WriteString("</ul><b>Button targets</b><ul>")
	fmt.Fprintf(&sb, "<li><code>%sping</code>, <code>%smeow [count]</code>, <code>%secho [text]</code>, <code>%ssecret</code></li></ul>", p, p, p, p)
	b.notice(ce, sb.String())
}

func (b *Bot) cmdAll(ce *CE) {
	for _, fn := range []func(*CE){b.cmdStyles, b.cmdActions, b.cmdIcons, b.cmdRows, b.cmdTargeted, b.cmdDisabled, b.cmdParams, b.cmdCounter, b.cmdThread} {
		fn(ce)
	}
}

func (b *Bot) cmdStyles(ce *CE) {
	b.send(ce, &Message{
		Body: "Button styles: unset (neutral), primary, secondary, success, warning, danger. All run /ping.",
		HTML: "<b>Button styles</b>: unset (neutral), <code>primary</code>, <code>secondary</code>, <code>success</code>, <code>warning</code>, <code>danger</code>. All run <code>ping</code>.",
		Buttons: []*Button{
			{ID: "style-none", Label: "Default", Action: CommandAction("ping")},
			{ID: "style-primary", Label: "Primary", Style: StylePrimary, Action: CommandAction("ping")},
			{ID: "style-secondary", Label: "Secondary", Style: StyleSecondary, Action: CommandAction("ping")},
			{ID: "style-success", Label: "Success", Style: StyleSuccess, Action: CommandAction("ping")},
			{ID: "style-warning", Label: "Warning", Style: StyleWarning, Action: CommandAction("ping")},
			{ID: "style-danger", Label: "Danger", Style: StyleDanger, Action: CommandAction("ping")},
			{ID: "style-unknown", Label: "Unknown style", Style: "sparkly", Action: CommandAction("ping")},
		},
	})
}

func (b *Bot) cmdActions(ce *CE) {
	b.send(ce, &Message{
		Body: "Action types: link, copy, command (visible), command with parameters, command with hide_invocation, and no action (disabled).",
		HTML: "<b>Action types</b>: <code>link</code>, <code>copy</code>, <code>command</code> (visible), <code>command</code> with parameters, " +
			"<code>command</code> with <code>hide_invocation</code>, and no action (disabled).",
		Buttons: []*Button{
			{ID: "link", Label: "Open matrix.org", Icon: &ButtonIcon{Emoji: "🔗"}, Style: StylePrimary, Action: LinkAction("https://matrix.org")},
			{ID: "link-matrixto", Label: "Open this room", Action: LinkAction("https://matrix.to/#/" + b.cfg.RoomID.String())},
			{ID: "copy", Label: "Copy code", Icon: &ButtonIcon{Emoji: "📋"}, Action: CopyAction("123456")},
			{ID: "cmd", Label: "Ping", Style: StyleSuccess, Action: CommandAction("ping")},
			{ID: "meowbtn", Label: "Meow", Icon: &ButtonIcon{Emoji: "🐱"}, Action: CommandAction("meow",
				Param("count", Prim(cmdschema.PrimitiveTypeInteger), "Number of meows to send"))},
			{ID: "cmd-hidden", Label: "Secret (hidden)", Icon: &ButtonIcon{Emoji: "🤫"}, Style: StyleSecondary, Action: HiddenCommandAction("secret")},
			{ID: "noaction", Label: "No action"},
		},
	})
}

func (b *Bot) cmdIcons(ce *CE) {
	buttons := []*Button{
		{ID: "label-only", Label: "Label only", Action: CommandAction("ping")},
		{ID: "emoji-only", Icon: &ButtonIcon{Emoji: "👍"}, Action: CommandAction("ping")},
		{ID: "emoji-label", Label: "Emoji + label", Icon: &ButtonIcon{Emoji: "🎉"}, Action: CommandAction("ping")},
		{ID: "emoji-multi", Label: "Two emojis (MAY be cut)", Icon: &ButtonIcon{Emoji: "👍👎"}, Action: CommandAction("ping")},
		{ID: "emoji-invalid", Label: "Non-emoji icon (MAY be ignored)", Icon: &ButtonIcon{Emoji: "AB"}, Action: CommandAction("ping")},
		{ID: "label-long", Label: "A label that is much longer than the recommended forty characters, clients MAY truncate it", Action: CommandAction("ping")},
	}
	if b.icons != nil {
		buttons = append(buttons,
			&Button{ID: "image-only", Icon: b.icons.Square, Action: CommandAction("ping")},
			&Button{ID: "image-label", Label: "Image + label", Icon: b.icons.Square, Action: CommandAction("ping")},
			&Button{ID: "image-emoji", Label: "Image, emoji fallback", Icon: b.icons.WithEmoji, Action: CommandAction("ping")},
			&Button{ID: "image-wide", Label: "Non-square image (96×48)", Icon: b.icons.Wide, Action: CommandAction("ping")},
			&Button{ID: "image-noinfo", Label: "Image without info", Icon: b.icons.NoInfo, Action: CommandAction("ping")},
		)
	}
	b.send(ce, &Message{
		Body:    "Icons: label only, emoji only, emoji + label, edge cases, and mxc:// image icons (with and without info / emoji fallback).",
		HTML:    "<b>Icons</b>: label only, emoji only, emoji + label, edge cases, and <code>mxc://</code> image icons (with and without <code>info</code> / emoji fallback).",
		Buttons: buttons,
	})
}

func (b *Bot) cmdRows(ce *CE) {
	b.send(ce, &Message{
		Body: "Rows: 1 button on row 1, 3 on row 2, 2 on row 3.",
		HTML: "<b>Rows</b>: 1 button on row 1, 3 on row 2, 2 on row 3.",
		Buttons: []*Button{
			{ID: "r1a", Label: "Row 1", Row: 1, Style: StylePrimary, Action: CommandAction("ping")},
			{ID: "r2a", Label: "Row 2 · A", Row: 2, Action: CommandAction("ping")},
			{ID: "r2b", Label: "Row 2 · B", Row: 2, Action: CommandAction("ping")},
			{ID: "r2c", Label: "Row 2 · C", Row: 2, Action: CommandAction("ping")},
			{ID: "r3a", Label: "Row 3 · OK", Row: 3, Style: StyleSuccess, Action: CommandAction("ping")},
			{ID: "r3b", Label: "Row 3 · Cancel", Row: 3, Style: StyleDanger, Action: CommandAction("ping")},
		},
	})
}

func targeted(users []id.UserID, buttons ...*Button) []*Button {
	for _, btn := range buttons {
		btn.TargetUsers = users
	}
	return buttons
}

func (b *Bot) cmdTargeted(ce *CE) {
	b.send(ce, &Message{
		Body: fmt.Sprintf("target_users: only %s may click these buttons. Everyone else SHOULD see them hidden or disabled.", ce.Sender),
		HTML: fmt.Sprintf("<b><code>target_users</code></b>: only %s may click these buttons. Everyone else SHOULD see them hidden or disabled.", escapeHTML(ce.Sender.String())),
		Buttons: targeted([]id.UserID{ce.Sender},
			&Button{ID: "mine-ping", Label: "Only you: Ping", Style: StylePrimary, Action: CommandAction("ping")},
			&Button{ID: "mine-copy", Label: "Only you: Copy", Action: CopyAction("just for you")},
		),
	})
	b.send(ce, &Message{
		Body: "target_users: only the bot itself may click these, so they SHOULD be hidden or disabled for every human.",
		HTML: "<b><code>target_users</code></b>: only the bot itself may click these, so they SHOULD be hidden or disabled for every human.",
		Buttons: targeted([]id.UserID{b.cli.UserID},
			&Button{ID: "nobody-ping", Label: "Nobody: Ping", Action: CommandAction("ping")},
			&Button{ID: "nobody-link", Label: "Nobody: Link", Action: LinkAction("https://matrix.org")},
		),
	})
}

func (b *Bot) cmdDisabled(ce *CE) {
	b.send(ce, &Message{
		Body: "Disabled buttons: no action field, so none of these are clickable.",
		HTML: "<b>Disabled buttons</b>: no <code>action</code> field, so none of these are clickable.",
		Buttons: []*Button{
			{ID: "dis-default", Label: "Default"},
			{ID: "dis-primary", Label: "Primary", Style: StylePrimary},
			{ID: "dis-success", Label: "Success", Style: StyleSuccess, Icon: &ButtonIcon{Emoji: "✅"}},
			{ID: "dis-danger", Label: "Danger", Style: StyleDanger},
		},
	})
}

func (b *Bot) cmdThread(ce *CE) {
	root := threadOf(ce)
	if root == "" {
		root = b.send(ce, &Message{Body: "🧵 Thread demo: the buttons are in this message's thread.", HTML: "🧵 <b>Thread demo</b>: the buttons are in this message's thread."})
		if root == "" {
			return
		}
	}
	b.send(ce, &Message{
		Thread:  root,
		ReplyTo: root,
		Body:    "Buttons in a thread. Command invocations MUST carry an m.thread relation, so replies land here.",
		HTML:    "<b>Buttons in a thread</b>. Command invocations MUST carry an <code>m.thread</code> relation, so replies land here.",
		Buttons: []*Button{
			{ID: "thread-ping", Label: "Ping", Style: StylePrimary, Action: CommandAction("ping")},
			{ID: "thread-meow", Label: "Meow", Icon: &ButtonIcon{Emoji: "🐱"}, Action: CommandAction("meow",
				Param("count", Prim(cmdschema.PrimitiveTypeInteger), "Number of meows to send"))},
			{ID: "thread-secret", Label: "Secret (hidden)", Action: HiddenCommandAction("secret")},
			{ID: "thread-link", Label: "Link", Action: LinkAction("https://matrix.org")},
		},
	})
}

func (b *Bot) cmdParams(ce *CE) {
	p := func(id, label string, row int, params ...*Parameter) *Button {
		return &Button{ID: id, Label: label, Row: row, Action: CommandAction("echo", params...)}
	}
	b.send(ce, &Message{
		Body: "Command parameters: each button runs /echo and the client MUST prompt for its parameters. One button per MSC4391 schema type.",
		HTML: "<b>Command parameters</b>: each button runs <code>echo</code> and the client MUST prompt for its parameters. One button per MSC4391 schema type.",
		Buttons: []*Button{
			p("p-string", "string", 1, Param("text", Prim(cmdschema.PrimitiveTypeString), "Some text")),
			p("p-integer", "integer (default 3)", 1, Param("count", Prim(cmdschema.PrimitiveTypeInteger), "A number").Default(3)),
			p("p-boolean", "boolean", 1, Param("flag", Prim(cmdschema.PrimitiveTypeBoolean), "Whether to apply this")),
			p("p-user", "user_id", 2, Param("user", Prim(cmdschema.PrimitiveTypeUserID), "The user ID")),
			p("p-roomid", "room_id", 2, Param("room", Prim(cmdschema.PrimitiveTypeRoomID), "The room ID")),
			p("p-alias", "room_alias", 2, Param("alias", Prim(cmdschema.PrimitiveTypeRoomAlias), "The room alias")),
			p("p-event", "event_id", 3, Param("event", Prim(cmdschema.PrimitiveTypeEventID), "The event ID")),
			p("p-server", "server_name", 3, Param("server", Prim(cmdschema.PrimitiveTypeServerName), "The server name")),
			p("p-array", "array of user_id", 3, Param("users", ArrayOf(Prim(cmdschema.PrimitiveTypeUserID)), "The user ID(s)")),
			p("p-enum", "enum (string literals)", 4, Param("color", UnionOf(
				Lit("red", "🔴 Red"), Lit("green", "🟢 Green"), Lit("blue", "🔵 Blue")), "Pick a color")),
			p("p-literals", "int/bool literals", 4,
				Param("size", UnionOf(Lit(1, "Small"), Lit(2, "Medium"), Lit(3, "Large")), "Pick a size"),
				Param("confirm", UnionOf(Lit(true, "Yes"), Lit(false, "No")), "Are you sure?")),
			p("p-union", "union user_id | room_alias", 4, Param("target", UnionOf(
				Prim(cmdschema.PrimitiveTypeUserID), Prim(cmdschema.PrimitiveTypeRoomAlias)), "A user or a room alias")),
			p("p-mixed", "required + optional", 5,
				Param("room", Prim(cmdschema.PrimitiveTypeRoomID), "The room ID"),
				Param("timeout", Prim(cmdschema.PrimitiveTypeInteger), "The timeout in seconds"),
				Param("users", ArrayOf(UnionOf(Prim(cmdschema.PrimitiveTypeUserID), Lit("everyone", "Everyone"))), "The user ID(s)").Opt(),
				Param("reason", Prim(cmdschema.PrimitiveTypeString), "Optional reason").Opt().Default("no reason given")),
			{ID: "p-hidden", Label: "params + hide_invocation", Row: 5, Action: HiddenCommandAction("echo",
				Param("text", Prim(cmdschema.PrimitiveTypeString), "Some text"))},
		},
	})
}

func (b *Bot) cmdHide(ce *CE) {
	var args struct {
		Mode string `json:"mode"`
	}
	if len(ce.StructuredArgs) > 0 {
		if err := ce.ParseArgs(&args); err != nil {
			b.notice(ce, "Invalid arguments: "+escapeHTML(err.Error()))
			return
		}
	}
	if args.Mode == "" {
		// mautrix drops an optional text argument that doesn't match the enum, so look at the raw
		// text too: an invalid value must be rejected, not treated as "no argument" (= toggle).
		args.Mode = strings.TrimSpace(ce.RawArgs)
	}
	var mode HideMode
	switch strings.ToLower(args.Mode) {
	case "":
		// No argument toggles forced on <-> forced off (from default, it goes to on).
		if b.HideMode() == HideOn {
			mode = HideOff
		} else {
			mode = HideOn
		}
	case "on", "true":
		mode = HideOn
	case "off", "false":
		mode = HideOff
	case "default":
		mode = HideDefault
	default:
		b.notice(ce, fmt.Sprintf("Unknown mode <code>%s</code>; use on, off or default.", escapeHTML(args.Mode)))
		return
	}
	b.SetHideMode(mode)
	ce.Log.Info().Str("mode", string(mode)).Msg("Changed hide_invocation mode")

	var explain string
	switch mode {
	case HideOn:
		explain = "Every command button will now have <code>hide_invocation: true</code>: clicks should arrive as hidden <code>" +
			EventCommandInvocation.Type + "</code> events."
	case HideOff:
		explain = "Every command button will now have <code>hide_invocation: false</code>: clicks should arrive as visible <code>m.room.message</code> events."
	default:
		explain = "Each demo uses its own <code>hide_invocation</code> setting again."
	}
	msg := fmt.Sprintf("<b>hide_invocation: %s</b><br>%s<br>This applies to buttons sent or edited from now on; existing buttons are unchanged.", mode, explain)
	if !b.publishCommands(ce.Ctx) {
		msg += "<br>⚠️ Couldn't update the MSC4391 command descriptions (no permission to send state events?)."
	}
	b.notice(ce, msg)
}

// --- counter: buttons that change through edits ---

type counterState struct {
	value  int
	locked bool
}

func (b *Bot) counterMessage(st *counterState) *Message {
	if st.locked {
		return &Message{
			Body: fmt.Sprintf("Counter locked at %d. All buttons were disabled by an edit (no action).", st.value),
			HTML: fmt.Sprintf("<b>Counter locked at %d</b>. All buttons were disabled by an edit (no <code>action</code>).", st.value),
			Buttons: []*Button{
				{ID: "dec", Label: "-1", Icon: &ButtonIcon{Emoji: "➖"}},
				{ID: "inc", Label: "+1", Icon: &ButtonIcon{Emoji: "➕"}},
				{ID: "reset", Label: "Reset"},
				{ID: "lock", Label: "Locked", Icon: &ButtonIcon{Emoji: "🔒"}, Style: StyleDanger},
			},
		}
	}
	return &Message{
		Body: fmt.Sprintf("Counter: %d. Buttons use hide_invocation; the bot edits this message, and only the latest revision's buttons are valid.", st.value),
		HTML: fmt.Sprintf("<b>Counter: %d</b>. Buttons use <code>hide_invocation</code>; the bot edits this message, and only the latest revision's buttons are valid.", st.value),
		Buttons: []*Button{
			{ID: "dec", Label: "-1", Icon: &ButtonIcon{Emoji: "➖"}, Style: StyleWarning, Action: HiddenCommandAction("counter dec")},
			{ID: "inc", Label: "+1", Icon: &ButtonIcon{Emoji: "➕"}, Style: StyleSuccess, Action: HiddenCommandAction("counter inc")},
			{ID: "reset", Label: "Reset", Style: StyleSecondary, Action: HiddenCommandAction("counter reset")},
			{ID: "lock", Label: "Lock", Icon: &ButtonIcon{Emoji: "🔓"}, Style: StyleDanger, Action: HiddenCommandAction("counter lock")},
		},
	}
}

func (b *Bot) cmdCounter(ce *CE) {
	st := &counterState{}
	evtID := b.send(ce, b.counterMessage(st))
	if evtID != "" {
		b.counterLock.Lock()
		b.counters[evtID] = st
		b.counterLock.Unlock()
	}
}

func (b *Bot) counterOp(op string) func(*CE) {
	return func(ce *CE) {
		bp := buttonPress(ce)
		if bp == nil {
			b.notice(ce, fmt.Sprintf("This command is meant to be sent by the counter buttons. Use <code>%scounter</code> to create one.", b.prefix()))
			return
		}
		b.counterLock.Lock()
		st, ok := b.counters[bp.EventID]
		if !ok {
			// Unknown message (e.g. the bot restarted): start over from zero.
			st = &counterState{}
			b.counters[bp.EventID] = st
		}
		if st.locked {
			b.counterLock.Unlock()
			b.notice(ce, "That counter is locked; its buttons should have been disabled by the latest edit.")
			return
		}
		switch op {
		case "inc":
			st.value++
		case "dec":
			st.value--
		case "reset":
			st.value = 0
		case "lock":
			st.locked = true
		}
		msg := b.counterMessage(st)
		b.counterLock.Unlock()
		b.edit(ce, bp.EventID, msg)
	}
}

// --- button targets ---

func (b *Bot) cmdPing(ce *CE) { b.reportInvocation(ce, "🏓 Pong!") }

func (b *Bot) cmdMeow(ce *CE) {
	var args struct {
		Count int `json:"count"`
	}
	if len(ce.StructuredArgs) > 0 {
		if err := ce.ParseArgs(&args); err != nil {
			b.notice(ce, "Invalid arguments: "+escapeHTML(err.Error()))
			return
		}
	}
	if args.Count <= 0 {
		args.Count = 1
	}
	b.reportInvocation(ce, "🐱 "+strings.TrimSpace(strings.Repeat("meow ", min(args.Count, 20))))
}

func (b *Bot) cmdEcho(ce *CE) { b.reportInvocation(ce, "📣 Echo") }

func (b *Bot) cmdSecret(ce *CE) { b.reportInvocation(ce, "🤫 Secret command received") }
