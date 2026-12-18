package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"reflect"
	"syscall"
	"time"

	"github.com/rs/zerolog"

	"maunium.net/go/mautrix"
	"maunium.net/go/mautrix/event"
)

func init() {
	// Hidden MSC4391 invocations carry message-like content (m.mentions, m.bot.command, m.button_press).
	event.TypeMap[EventCommandInvocation] = reflect.TypeFor[event.MessageEventContent]()
}

func main() {
	configPath := flag.String("config", "config.yaml", "path to the config file")
	flag.Parse()

	stat, _ := os.Stdout.Stat()
	noColor := stat == nil || stat.Mode()&os.ModeCharDevice == 0 // no ANSI codes in docker logs
	log := zerolog.New(zerolog.ConsoleWriter{Out: os.Stdout, TimeFormat: time.DateTime, NoColor: noColor}).With().Timestamp().Logger()
	cfg, err := LoadConfig(*configPath)
	if err != nil {
		log.Fatal().Err(err).Msg("Failed to load config")
	}
	if lvl, err := zerolog.ParseLevel(cfg.LogLevel); err == nil {
		log = log.Level(lvl)
	}

	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	ctx = log.WithContext(ctx)

	cli, err := connect(ctx, cfg)
	if err != nil {
		log.Fatal().Err(err).Msg("Failed to log in")
	}
	cli.Log = log
	log.Info().Stringer("user_id", cli.UserID).Stringer("device_id", cli.DeviceID).Msg("Logged in")

	join, err := cli.JoinRoom(ctx, cfg.RoomID.String(), nil)
	if err != nil {
		log.Fatal().Err(err).Stringer("room_id", cfg.RoomID).Msg("Failed to join room")
	}
	cfg.RoomID = join.RoomID

	bot := NewBot(cli, cfg)
	bot.Init(ctx)

	startTS := time.Now().Add(-5 * time.Second).UnixMilli()
	syncer := cli.Syncer.(*mautrix.DefaultSyncer)
	handle := func(ctx context.Context, evt *event.Event) {
		// Only obey the configured room, ignore ourselves and any backlog from before startup.
		if evt.RoomID != cfg.RoomID || evt.Sender == cli.UserID || evt.Timestamp < startTS {
			return
		}
		go bot.HandleEvent(log.WithContext(ctx), evt)
	}
	syncer.OnEventType(event.EventMessage, handle)
	syncer.OnEventType(EventCommandInvocation, handle)

	log.Info().Stringer("room_id", cfg.RoomID).Strs("prefixes", cfg.Prefixes).Msg("Starting sync")
	go func() {
		<-ctx.Done()
		cli.StopSync()
	}()
	for ctx.Err() == nil {
		if err = cli.SyncWithContext(ctx); err != nil && ctx.Err() == nil {
			log.Err(err).Msg("Sync failed, retrying in 5 seconds")
			time.Sleep(5 * time.Second)
		}
	}
	log.Info().Msg("Shutting down")
}

// connect reuses the persisted session if it's still valid, otherwise logs in with the password.
func connect(ctx context.Context, cfg *Config) (*mautrix.Client, error) {
	log := zerolog.Ctx(ctx)
	if sess := cfg.LoadSession(); sess != nil {
		cli, err := mautrix.NewClient(cfg.ServerURL, sess.UserID, sess.AccessToken)
		if err != nil {
			return nil, err
		}
		cli.DeviceID = sess.DeviceID
		if _, err = cli.Whoami(ctx); err == nil {
			return cli, nil
		} else if !errors.Is(err, mautrix.MUnknownToken) {
			return nil, fmt.Errorf("failed to validate stored session: %w", err)
		}
		log.Warn().Msg("Stored access token is no longer valid, logging in again")
		cfg.ClearSession()
	}

	cli, err := mautrix.NewClient(cfg.ServerURL, "", "")
	if err != nil {
		return nil, err
	}
	resp, err := cli.Login(ctx, &mautrix.ReqLogin{
		Type:                     mautrix.AuthTypePassword,
		Identifier:               mautrix.UserIdentifier{Type: mautrix.IdentifierTypeUser, User: cfg.User},
		Password:                 cfg.Pass,
		InitialDeviceDisplayName: cfg.DeviceName,
		StoreCredentials:         true,
	})
	if err != nil {
		return nil, err
	}
	err = cfg.SaveSession(&Session{
		ServerURL:   cfg.ServerURL,
		UserID:      resp.UserID,
		DeviceID:    resp.DeviceID,
		AccessToken: resp.AccessToken,
	})
	if err != nil {
		log.Warn().Err(err).Msg("Failed to persist session, a new device will be created on next start")
	}
	return cli, nil
}
