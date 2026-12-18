package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/rs/zerolog"

	"maunium.net/go/mautrix"
	"maunium.net/go/mautrix/event"
	"maunium.net/go/mautrix/id"
)

const (
	testRoom = id.RoomID("!room:example.com")
	botUser  = id.UserID("@bot:example.com")
	human    = id.UserID("@alice:example.com")
)

type sent struct {
	Type    string
	Content map[string]any
}

// fakeHS records every event the bot sends.
type fakeHS struct {
	mu     sync.Mutex
	events []sent
	n      int
}

func (f *fakeHS) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	parts := strings.Split(r.URL.Path, "/")
	// /_matrix/client/v3/rooms/{room}/send/{type}/{txn} or .../state/{type}/{key}
	for i, p := range parts {
		if (p == "send" || p == "state") && i+1 < len(parts) {
			body, _ := io.ReadAll(r.Body)
			var c map[string]any
			_ = json.Unmarshal(body, &c)
			f.events = append(f.events, sent{Type: parts[i+1], Content: c})
			break
		}
	}
	f.n++
	fmt.Fprintf(w, `{"event_id":"$sent%d"}`, f.n)
}

func (f *fakeHS) take() []sent {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := f.events
	f.events = nil
	return out
}

func newTestBot(t *testing.T) (*Bot, *fakeHS) {
	hs := &fakeHS{}
	srv := httptest.NewServer(hs)
	t.Cleanup(srv.Close)
	cli, err := mautrix.NewClient(srv.URL, botUser, "token")
	if err != nil {
		t.Fatal(err)
	}
	cfg := &Config{RoomID: testRoom, Prefixes: []string{"!", "/"}}
	return NewBot(cli, cfg), hs
}

var evtCounter int

func makeEvent(t *testing.T, evtType event.Type, raw map[string]any) *event.Event {
	data, _ := json.Marshal(raw)
	evtCounter++
	evt := &event.Event{
		ID: id.EventID(fmt.Sprintf("$in%d", evtCounter)), Type: evtType, RoomID: testRoom, Sender: human,
		Content: event.Content{VeryRaw: data},
	}
	if err := json.Unmarshal(data, &evt.Content.Raw); err != nil {
		t.Fatal(err)
	}
	if err := evt.Content.ParseRaw(evtType); err != nil {
		t.Fatal(err)
	}
	return evt
}

func textCmd(t *testing.T, body string) *event.Event {
	return makeEvent(t, event.EventMessage, map[string]any{"msgtype": "m.text", "body": body})
}

func ctx() context.Context { return zerolog.Nop().WithContext(context.Background()) }

// validateButtons checks the MSC4604 structural rules on a button list.
func validateButtons(t *testing.T, raw any) {
	t.Helper()
	list, ok := raw.([]any)
	if !ok || len(list) == 0 {
		t.Fatalf("buttons is not a non-empty list: %#v", raw)
	}
	ids := map[string]bool{}
	usesRows := false
	prevRow := 0
	for i, item := range list {
		btn := item.(map[string]any)
		bid, _ := btn["id"].(string)
		if bid == "" || ids[bid] {
			t.Errorf("button %d has missing or duplicate id %q", i, bid)
		}
		ids[bid] = true
		if btn["label"] == nil && btn["icon"] == nil {
			t.Errorf("button %q has neither label nor icon", bid)
		}
		row, hasRow := btn["row"]
		if i == 0 {
			usesRows = hasRow
		} else if hasRow != usesRows {
			t.Errorf("button %q: row must be on all buttons or none", bid)
		}
		if hasRow {
			r := int(row.(float64))
			if (i == 0 && r != 1) || (i > 0 && r != prevRow && r != prevRow+1) {
				t.Errorf("button %q: invalid row %d after %d", bid, r, prevRow)
			}
			prevRow = r
		}
		if act, ok := btn["action"].(map[string]any); ok {
			switch act["type"] {
			case "link":
				if act["url"] == "" || act["url"] == nil {
					t.Errorf("button %q: link without url", bid)
				}
			case "copy":
				if act["text"] == nil {
					t.Errorf("button %q: copy without text", bid)
				}
			case "command":
				if act["command"] == nil {
					t.Errorf("button %q: command without command", bid)
				}
			default:
				t.Errorf("button %q: bad action type %v", bid, act["type"])
			}
		}
		if icon, ok := btn["icon"].(map[string]any); ok {
			if u, ok := icon["url"].(string); ok && !strings.HasPrefix(u, "mxc://") {
				t.Errorf("button %q: icon url %q is not mxc", bid, u)
			}
		}
		for _, k := range []string{"row", "style", "action", "target_users", "icon"} {
			if v, ok := btn[k]; ok && (v == nil || v == float64(0) || v == "") {
				t.Errorf("button %q: zero-valued %s was serialized", bid, k)
			}
		}
	}
}

func TestDemoCommandsProduceValidButtons(t *testing.T) {
	bot, hs := newTestBot(t)
	for _, cmd := range []string{"styles", "actions", "icons", "rows", "targeted", "disabled", "thread", "params", "counter"} {
		for _, prefix := range []string{"!", "/"} {
			bot.HandleEvent(ctx(), textCmd(t, prefix+cmd))
			events := hs.take()
			withButtons := 0
			for _, e := range events {
				if b, ok := e.Content[ButtonsKey]; ok {
					withButtons++
					validateButtons(t, b)
				}
			}
			if withButtons == 0 {
				t.Errorf("%s%s sent no button message (sent %d events)", prefix, cmd, len(events))
			}
		}
	}
}

func TestNonCommandsIgnored(t *testing.T) {
	bot, hs := newTestBot(t)
	for _, body := range []string{"hello", "styles", "?styles", "!", "/"} {
		bot.HandleEvent(ctx(), textCmd(t, body))
	}
	if ev := hs.take(); len(ev) != 0 {
		t.Fatalf("expected nothing sent, got %d events", len(ev))
	}
}

func TestVisibleButtonInvocation(t *testing.T) {
	bot, hs := newTestBot(t)
	evt := makeEvent(t, event.EventMessage, map[string]any{
		"msgtype":      "m.text",
		"body":         `Clicked "Meow" with count=5`,
		"m.mentions":   map[string]any{"user_ids": []string{botUser.String()}},
		BotCommandKey:  map[string]any{"command": "meow", "arguments": map[string]any{"count": 5}},
		ButtonPressKey: map[string]any{"event_id": "$buttons", "button_id": "meowbtn"},
		"m.relates_to": map[string]any{"rel_type": "m.thread", "event_id": "$root"},
	})
	bot.HandleEvent(ctx(), evt)
	events := hs.take()
	if len(events) != 1 {
		t.Fatalf("expected 1 reply, got %d", len(events))
	}
	body := events[0].Content["body"].(string)
	for _, want := range []string{"meow meow meow meow meow", "meowbtn", "$buttons", `{"count":5}`, "thread: $root"} {
		if !strings.Contains(body, want) {
			t.Errorf("reply missing %q:\n%s", want, body)
		}
	}
	rel := events[0].Content["m.relates_to"].(map[string]any)
	if rel["rel_type"] != "m.thread" || rel["event_id"] != "$root" {
		t.Errorf("reply not in thread: %v", rel)
	}
}

func TestHiddenInvocationWithoutArgs(t *testing.T) {
	bot, hs := newTestBot(t)
	evt := makeEvent(t, EventCommandInvocation, map[string]any{
		"m.mentions":   map[string]any{"user_ids": []string{botUser.String()}},
		BotCommandKey:  map[string]any{"command": "secret"},
		ButtonPressKey: map[string]any{"event_id": "$buttons", "button_id": "cmd-hidden"},
	})
	bot.HandleEvent(ctx(), evt)
	events := hs.take()
	if len(events) != 1 {
		t.Fatalf("expected 1 reply, got %d", len(events))
	}
	body := events[0].Content["body"].(string)
	if !strings.Contains(body, "hidden") || !strings.Contains(body, EventCommandInvocation.Type) {
		t.Errorf("reply doesn't report hidden invocation:\n%s", body)
	}
	// Hidden invocations aren't in the timeline, so the reply should point at the button message.
	reply := events[0].Content["m.relates_to"].(map[string]any)["m.in_reply_to"].(map[string]any)
	if reply["event_id"] != "$buttons" {
		t.Errorf("reply target = %v, want $buttons", reply["event_id"])
	}
}

func TestStructuredCommandRequiresMention(t *testing.T) {
	bot, hs := newTestBot(t)
	bot.HandleEvent(ctx(), makeEvent(t, event.EventMessage, map[string]any{
		"msgtype": "m.text", "body": "ping",
		BotCommandKey: map[string]any{"command": "ping"},
	}))
	if ev := hs.take(); len(ev) != 0 {
		t.Fatalf("command without bot mention should be ignored, got %d events", len(ev))
	}
}

func TestCounterEdits(t *testing.T) {
	bot, hs := newTestBot(t)
	bot.HandleEvent(ctx(), textCmd(t, "!counter"))
	hs.take()
	var counterID id.EventID
	for k := range bot.counters {
		counterID = k
	}
	press := func(cmd, btn string) map[string]any {
		bot.HandleEvent(ctx(), makeEvent(t, EventCommandInvocation, map[string]any{
			"m.mentions":   map[string]any{"user_ids": []string{botUser.String()}},
			BotCommandKey:  map[string]any{"command": cmd},
			ButtonPressKey: map[string]any{"event_id": counterID, "button_id": btn},
		}))
		ev := hs.take()
		if len(ev) != 1 {
			t.Fatalf("%s: expected 1 edit, got %d", cmd, len(ev))
		}
		rel := ev[0].Content["m.relates_to"].(map[string]any)
		if rel["rel_type"] != "m.replace" || rel["event_id"] != string(counterID) {
			t.Fatalf("%s: not an edit of %s: %v", cmd, counterID, rel)
		}
		return ev[0].Content["m.new_content"].(map[string]any)
	}
	press("counter inc", "inc")
	nc := press("counter inc", "inc")
	if !strings.HasPrefix(nc["body"].(string), "Counter: 2.") {
		t.Errorf("unexpected body %q", nc["body"])
	}
	validateButtons(t, nc[ButtonsKey])
	nc = press("counter lock", "lock")
	for _, b := range nc[ButtonsKey].([]any) {
		if _, ok := b.(map[string]any)["action"]; ok {
			t.Errorf("locked counter still has an action: %v", b)
		}
	}
}

func TestPublishCommands(t *testing.T) {
	bot, hs := newTestBot(t)
	bot.publishCommands(ctx())
	events := hs.take()
	found := map[string]map[string]any{}
	for _, e := range events {
		if e.Type != "org.matrix.msc4391.command_description" {
			t.Errorf("unexpected state type %s", e.Type)
		}
		found[e.Content["command"].(string)] = e.Content
	}
	for _, want := range []string{"help", "demo", "styles", "params", "meow", "secret", "counter inc"} {
		if found[want] == nil {
			t.Errorf("command %q not published", want)
		}
	}
	if found["secret"]["hide_invocation"] != true {
		t.Errorf("secret should be published with hide_invocation")
	}
}

// commandButtonsHidden returns hide_invocation for every command button in the sent events.
func commandButtonsHidden(t *testing.T, events []sent) []bool {
	t.Helper()
	var out []bool
	for _, e := range events {
		list, _ := e.Content[ButtonsKey].([]any)
		for _, item := range list {
			act, _ := item.(map[string]any)["action"].(map[string]any)
			if act == nil || act["type"] != "command" {
				continue
			}
			hidden, _ := act["hide_invocation"].(bool)
			out = append(out, hidden)
		}
	}
	return out
}

func TestHideToggle(t *testing.T) {
	bot, hs := newTestBot(t)

	sendActions := func() []bool {
		bot.HandleEvent(ctx(), textCmd(t, "!actions"))
		return commandButtonsHidden(t, hs.take())
	}
	// Default: the actions demo mixes visible and hidden command buttons.
	def := sendActions()
	if !slicesContain(def, true) || !slicesContain(def, false) {
		t.Fatalf("default mode should mix hidden and visible buttons, got %v", def)
	}

	cases := []struct {
		input string
		want  HideMode
	}{
		{"!hide on", HideOn},
		{"/hide off", HideOff},
		{"!hide", HideOn},  // toggle off -> on
		{"!hide", HideOff}, // toggle on -> off
		{"!hide_invocation default", HideDefault},
		{"!hide", HideOn}, // toggle default -> on
	}
	for _, c := range cases {
		bot.HandleEvent(ctx(), textCmd(t, c.input))
		events := hs.take()
		if got := bot.HideMode(); got != c.want {
			t.Fatalf("%q: mode = %s, want %s", c.input, got, c.want)
		}
		// The command descriptions are republished to match.
		descs := 0
		for _, e := range events {
			if e.Type != "org.matrix.msc4391.command_description" {
				continue
			}
			descs++
			hidden, _ := e.Content["hide_invocation"].(bool)
			cmd := e.Content["command"].(string)
			want := c.want == HideOn || (c.want == HideDefault && hiddenCommands[cmd])
			if hidden != want {
				t.Errorf("%q: description %q hide_invocation = %v, want %v", c.input, cmd, hidden, want)
			}
		}
		if descs == 0 {
			t.Errorf("%q: command descriptions were not republished", c.input)
		}
		got := sendActions()
		for _, h := range got {
			if c.want == HideOn && !h || c.want == HideOff && h {
				t.Errorf("%q: buttons not forced %s: %v", c.input, c.want, got)
				break
			}
		}
	}

	bot.HandleEvent(ctx(), textCmd(t, "!hide sideways"))
	if bot.HideMode() != HideOn {
		t.Errorf("invalid mode changed state to %s", bot.HideMode())
	}
}

func TestHideAppliesToCounterEdits(t *testing.T) {
	bot, hs := newTestBot(t)
	bot.SetHideMode(HideOff)
	bot.HandleEvent(ctx(), textCmd(t, "!counter"))
	for _, h := range commandButtonsHidden(t, hs.take()) {
		if h {
			t.Fatal("counter buttons should be visible when forced off")
		}
	}
	var counterID id.EventID
	for k := range bot.counters {
		counterID = k
	}
	// A visible invocation of a counter button still edits the counter.
	bot.HandleEvent(ctx(), makeEvent(t, event.EventMessage, map[string]any{
		"msgtype": "m.text", "body": `Clicked "+1"`,
		"m.mentions":   map[string]any{"user_ids": []string{botUser.String()}},
		BotCommandKey:  map[string]any{"command": "counter inc"},
		ButtonPressKey: map[string]any{"event_id": counterID, "button_id": "inc"},
	}))
	ev := hs.take()
	if len(ev) != 1 {
		t.Fatalf("expected 1 edit, got %d", len(ev))
	}
	nc := ev[0].Content["m.new_content"].(map[string]any)
	if !strings.HasPrefix(nc["body"].(string), "Counter: 1.") {
		t.Errorf("unexpected body %q", nc["body"])
	}
	if hidden := commandButtonsHidden(t, []sent{{Content: nc}}); slicesContain(hidden, true) {
		t.Errorf("edited counter buttons should stay visible: %v", hidden)
	}
}

func slicesContain(s []bool, v bool) bool {
	for _, x := range s {
		if x == v {
			return true
		}
	}
	return false
}

func TestTextArguments(t *testing.T) {
	bot, hs := newTestBot(t)
	bot.HandleEvent(ctx(), textCmd(t, "!meow 3"))
	ev := hs.take()
	if len(ev) != 1 || !strings.Contains(ev[0].Content["body"].(string), "meow meow meow") ||
		strings.Contains(ev[0].Content["body"].(string), "meow meow meow meow") {
		t.Fatalf("!meow 3 didn't meow three times: %v", ev)
	}
	bot.HandleEvent(ctx(), textCmd(t, "!meow"))
	ev = hs.take()
	if len(ev) != 1 || strings.Contains(ev[0].Content["body"].(string), "meow meow") {
		t.Fatalf("!meow didn't meow once: %v", ev)
	}
}
