package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"os/signal"
	"strings"
	"sync/atomic"
	"syscall"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase"
	"ganigeorgiev.com/pocketbase/pocketbase/cmd"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	_ "ganigeorgiev.com/pocketbase/pocketbase/migrations"

	"subflow/internal/adapters"
	pbadapter "subflow/internal/adapters/pocketbase"
	"subflow/internal/application"
	"subflow/internal/chatbot"
	_ "subflow/internal/chatbot/discord"
	_ "subflow/internal/chatbot/line"
	_ "subflow/internal/chatbot/telegram"
	"subflow/internal/config"
	"subflow/internal/domain"
	"subflow/internal/exchange"
	"subflow/internal/mailer"
	"subflow/internal/realtime"
	"subflow/internal/security"
	"subflow/internal/transport/httpapi"
	"subflow/internal/upgrade"
	"subflow/internal/web"
)

func setupStartupNotice(link string) string {
	if link == "" {
		return ""
	}
	return fmt.Sprintf("\n\033[1;97;42m  FIRST-RUN SETUP REQUIRED  \033[0m\n\033[1;32m╔══════════════════════════════════════════════════════════════╗\n║ Open this one-time setup link in your browser:               ║\n╚══════════════════════════════════════════════════════════════╝\033[0m\n\033[1;97m%s\033[0m\n", link)
}

// withSetupNoticeAfterBanner prints the one-time setup link after PocketBase's
// own "Server started" banner, the last startup output, so later log lines
// cannot push it out of view. With the banner disabled it prints immediately.
func withSetupNoticeAfterBanner(e *core.ServeEvent, notice func() string, out io.Writer) {
	previous := e.StartBannerFunc
	if previous == nil {
		_, _ = io.WriteString(out, notice())
		return
	}
	e.StartBannerFunc = func(baseURL string) {
		previous(baseURL)
		_, _ = io.WriteString(out, notice())
	}
}

func main() {
	if len(os.Args) > 1 && os.Args[1] == "healthcheck" {
		runtime := config.LoadRuntime()
		certificates, err := security.LoadServerCertificateManager(config.DataDirFromArgs(os.Args))
		if err != nil {
			log.Print("readiness check failed: HTTPS certificate is unavailable")
			os.Exit(1)
		}
		if err := checkHealth(config.AppURL("", runtime.HTTPPort)+"/api/ready", certificates.HealthClient(2*time.Second)); err != nil {
			log.Print(err)
			os.Exit(1)
		}
		return
	}
	args, err := config.LoadEnvFile(os.Args)
	if err != nil {
		log.Fatal(err)
	}
	os.Args = args
	runtime := config.LoadRuntime()
	for _, name := range config.DeprecatedEnvironmentNames() {
		log.Printf("deprecated environment setting %s is ignored; configure it in PocketBase or remove it", name)
	}
	args, err = config.WithServeAddress(os.Args, runtime.HTTPPort)
	if err != nil {
		log.Fatal(err)
	}
	os.Args = args
	if _, err = adapters.New("pocketbase", nil); err != nil {
		log.Fatal(err)
	}
	pbVersion, err := upgrade.PocketBaseVersion()
	if err != nil {
		log.Fatal(err)
	}
	if pbVersion != upgrade.RequiredPocketBaseVersion {
		log.Fatalf("binary uses PocketBase %s; this release requires %s", pbVersion, upgrade.RequiredPocketBaseVersion)
	}
	if handled, dispatchErr := dispatchUpgradeCommand(os.Args, "pocketbase", runtime.Environment, runtime.HTTPPort, runtime.EncryptionKey); handled {
		if dispatchErr != nil {
			log.Fatal(dispatchErr)
		}
		return
	}
	if safePocketBaseCommand(os.Args) {
		if err := pocketbase.New().Start(); err != nil {
			log.Fatal(err)
		}
		return
	}
	if _, err := security.DeriveKeyring(runtime.EncryptionKey); err != nil {
		log.Fatal(err)
	}
	setupURL := config.AppURL("", runtime.HTTPPort)
	manager, err := upgrade.New(config.DataDirFromArgs(os.Args))
	if err != nil {
		log.Fatal(err)
	}
	isServe := len(os.Args) > 1 && os.Args[1] == "serve"
	stopProgress := manager.StartProgress(log.Printf)
	defer stopProgress()
	acquireErr := manager.Acquire()
	if acquireErr != nil && !errors.Is(acquireErr, upgrade.ErrRestoreRecovered) && !manager.HasLock() {
		log.Fatal(acquireErr)
	}
	var statusServer *upgrade.StatusServer
	var certificates *security.ServerCertificateManager
	if isServe {
		certificates, err = security.OpenServerCertificateManager(config.DataDirFromArgs(os.Args))
		if err != nil {
			_ = manager.Close()
			log.Fatal("cannot initialize HTTPS certificate: ", err)
		}
		address, addressErr := config.ServeHTTPSAddress(os.Args)
		if addressErr != nil {
			_ = manager.Close()
			log.Fatal(addressErr)
		}
		statusServer, err = upgrade.StartStatusServer(address, manager, certificates)
		if err != nil {
			// A listener that cannot bind says nothing about the data: leave
			// the upgrade state alone so the next start is not locked.
			_ = manager.Close()
			log.Fatal("cannot start maintenance status service: ", err)
		}
	}
	defer manager.Close()
	if statusServer != nil {
		defer statusServer.Close()
	}
	if errors.Is(acquireErr, upgrade.ErrRestoreRecovered) {
		stopProgress()
		log.Printf("SubFlow restore recovery completed; start the matching older binary before continuing")
		if statusServer != nil {
			waitForShutdown()
		}
		return
	}
	if acquireErr != nil {
		stopProgress()
		log.Printf("SubFlow restore recovery stopped in maintenance mode: %v", acquireErr)
		if statusServer != nil {
			waitForShutdown()
		} else {
			log.Fatal(acquireErr)
		}
		return
	}
	reclaimPocketBaseBackupTemporary(manager)
	if err := manager.BeginStartup(); err != nil {
		_ = manager.Fail("upgrade_state_unavailable")
		_ = manager.Close()
		log.Fatal("cannot prepare upgrade status: ", err)
	}
	if err := manager.Prepare(upgrade.AppVersion(), pbVersion, false); err != nil {
		if manager.HasLock() && !errors.Is(err, upgrade.ErrPreviousFailure) {
			if auditErr := manager.Fail(problemCode(err)); auditErr != nil {
				log.Printf("could not persist upgrade failure: %v", auditErr)
			}
		}
		stopProgress()
		if errors.Is(err, upgrade.ErrPreviousFailure) || errors.Is(err, upgrade.ErrUnsupportedDowngrade) {
			log.Printf("SubFlow upgrade stopped: %v", err)
		} else {
			log.Printf("SubFlow upgrade stopped (%s)", problemCode(err))
		}
		if statusServer != nil {
			waitForShutdown()
		}
		return
	}
	app := pocketbase.New()
	registerPocketBaseSettingsAudit(app, runtime.EncryptionKey)
	registerUsersRecordAudit(app, runtime.EncryptionKey)
	events := realtime.NewBus()
	realtime.BindRecordEvents(app, events)
	background, stopBackground := backgroundContext(app)
	defer stopBackground()
	// Set once the upgrade has completed; later serve errors are runtime
	// failures and must not be recorded as a failed upgrade.
	var ready atomic.Bool
	if !isServe {
		// Bound outermost so it runs once migrations and verification are done.
		completeUpgradeOnBootstrap(app, manager, "pocketbase", runtime.EncryptionKey, &ready)
	}
	setupLink := registerUpgradeBootstrap(app, manager, "pocketbase", setupURL, runtime.EncryptionKey)
	app.OnServe().BindFunc(func(e *core.ServeEvent) error {
		e.Server.TLSConfig = certificates.TLSConfig()
		stores, err := adapters.New("pocketbase", e.App)
		if err != nil {
			return err
		}
		base := application.New(stores, runtime.EncryptionKey)
		base.Events = events
		base.Rates = exchange.NewOpenERAPIProvider()
		registerOAuthAudit(e, base)
		base.PocketBaseApplication = func() (string, string) {
			settings := e.App.Settings().Meta
			return settings.AppName, settings.AppURL
		}
		registerAccountSecurityRoutes(e, base)
		registerAccountSecurityMailerAudit(e.App, base)
		registerAccountSecurityConfirmationHooks(app, base, events, runtime.EncryptionKey)
		// Password login has no built-in hook of its own -- fires after
		// identity lookup but before the password is even checked, so a
		// rejected captcha short-circuits before that check runs. Disabled by
		// default (see captchaFlowsFrom's migration defaults), so existing
		// installs see no behavior change until an admin opts in.
		app.OnRecordAuthWithPasswordRequest("users").BindFunc(func(event *core.RecordAuthWithPasswordRequestEvent) error {
			ctx := auditRequestContext(event.RequestEvent)
			if err := base.VerifyCaptcha(ctx, domain.CaptchaFlowLogin, event.Request.Header.Get("X-SubFlow-Captcha"), event.RealIP()); err != nil {
				return event.BadRequestError("captcha_verification_failed", nil)
			}
			return event.Next()
		})
		app.OnRecordAuthWithOAuth2Request("users").BindFunc(func(event *core.RecordAuthWithOAuth2RequestEvent) error {
			if event.IsNewRecord {
				settings, settingsErr := base.SetupStatus(event.Request.Context())
				if settingsErr != nil || !settings.Initialized || !settings.AllowOIDCRegistration {
					return event.ForbiddenError("New user registration is disabled", nil)
				}
				if event.OAuth2User == nil || event.OAuth2User.Email == "" {
					return event.BadRequestError("oidc_verified_email_required", nil)
				}
			}
			return event.Next()
		})
		app.Cron().MustAdd("subflow_exchange_rates", "15 */6 * * *", guardBackground(background, "subflow_exchange_rates", log.Printf, func(ctx context.Context) {
			if refreshErr := base.RefreshReferenceRates(ctx); refreshErr != nil {
				app.Logger().Warn("exchange rate refresh failed", "error", refreshErr)
			}
			if refreshErr := base.RefreshAutomaticSubscriptions(ctx); refreshErr != nil {
				app.Logger().Warn("subscription rate refresh failed", "operation", "refresh_automatic_subscriptions", "error", refreshErr)
			}
		}))
		app.Cron().MustAdd("subflow_subscription_posting", "* * * * *", guardBackground(background, "subflow_subscription_posting", log.Printf, func(ctx context.Context) {
			if postErr := base.PostDueSubscriptions(ctx); postErr != nil {
				app.Logger().Warn("subscription posting failed", "operation", "post_due_subscriptions", "error", postErr)
			}
			if postErr := base.PostDueRecurringIncomes(ctx); postErr != nil {
				app.Logger().Warn("recurring income posting failed", "operation", "post_due_recurring_incomes", "error", postErr)
			}
		}))
		notificationDelivery := application.NewNotificationDeliveryService(stores.Notifications, stores.NotificationEmails, stores.Transactions, stores.Users, base.RecordAudit, &mailer.Native{App: e.App}, nil)
		app.Cron().MustAdd("subflow_notification_email_delivery", "* * * * *", guardBackground(background, "subflow_notification_email_delivery", log.Printf, func(ctx context.Context) {
			if deliveryErr := notificationDelivery.ProcessDue(ctx); deliveryErr != nil {
				app.Logger().Warn("notification email delivery failed", "operation", "deliver_notification_emails", "error", deliveryErr)
			}
		}))
		(&httpapi.API{Service: base, Upgrades: manager, Certificates: certificates, PasswordResetAvailable: func() bool {
			return passwordResetAvailable(e.App, base, context.Background())
		}}).RegisterRoutes(e)
		(&httpapi.CollaborationAPI{Service: &application.CollaborationService{Base: base, Events: events, Mailer: &mailer.Native{App: e.App}, Environment: runtime.Environment, ApplicationURL: func() string { return e.App.Settings().Meta.AppURL }}}).RegisterRoutes(e)
		chat := &application.ChatService{Base: base, Platforms: chatbot.DefaultRegistry, ApplicationURL: func() string { return e.App.Settings().Meta.AppURL }}
		chatDispatcher := chatbot.NewDispatcher(chat, chatbot.DefaultRegistry, nil)
		(&httpapi.ChatAPI{Chat: chat, Dispatcher: chatDispatcher}).RegisterRoutes(e)
		app.Cron().MustAdd("subflow_chat_prune", "40 3 * * *", guardBackground(background, "subflow_chat_prune", log.Printf, func(ctx context.Context) {
			if pruneErr := chat.Prune(ctx); pruneErr != nil {
				app.Logger().Warn("chat pruning failed", "error", pruneErr)
			}
		}))
		web.Register(e)
		if *setupLink == "" {
				// Migrations only issue the link on a fresh database; until setup
				// completes, every later start issues a new one.
				link, linkErr := pbadapter.IssueSetupLink(e.App, setupURL)
				if linkErr != nil {
					return linkErr
				}
				*setupLink = link
			}
			withSetupNoticeAfterBanner(e, func() string { return setupStartupNotice(*setupLink) }, os.Stdout)
		if err := manager.Complete(func() error {
			return upgrade.ReconcileDurableEvents(context.Background(), e.App, "pocketbase", manager.Dir, runtime.EncryptionKey)
		}); err != nil {
			return err
		}
		ready.Store(true)
		// Subscribed after completion, so upgrade writes are never announced.
		chatEvents, _ := events.SubscribeAll(background)
		go guardBackground(background, "chat_push", log.Printf, func(ctx context.Context) {
			chatbot.NewObserver(chat, chatDispatcher.Factory()).Run(ctx, chatEvents)
		})()
		stopProgress()
		if statusServer != nil {
			// The upgrade is complete; a listener that fails to close surfaces
			// as a bind error below instead of undoing the upgrade.
			if err := statusServer.Close(); err != nil {
				log.Printf("SubFlow maintenance status service did not close cleanly: %v", err)
			}
		}
		// Started only after completion: a failed startup releases the
		// database, and a refresh already in flight would query a nil handle.
		go guardBackground(background, "initial_exchange_rates", log.Printf, func(ctx context.Context) {
			if refreshErr := base.RefreshReferenceRates(ctx); refreshErr != nil {
				app.Logger().Warn("initial exchange rate refresh failed", "error", refreshErr)
			}
		})()
		return e.Next()
	})
	if err := app.Start(); err != nil {
		stopProgress()
		code := recordServeFailure(manager, ready.Load(), err, log.Printf)
		if !isServe {
			// A command reports its failure to the caller. Once the upgrade is
			// complete it says nothing about the data.
			log.Printf("SubFlow command failed: %v", err)
			_ = manager.Close()
			os.Exit(1)
		}
		if ready.Load() {
			// The data is at a completed version: exit so the supervisor can
			// restart, and leave the upgrade state alone.
			log.Printf("SubFlow stopped after startup (%s): %v", code, err)
			_ = manager.Close()
			os.Exit(1)
		}
		if code == "audit_unavailable" {
			// The code alone does not say which audit write failed or why.
			log.Printf("SubFlow stopped (%s): %v", code, err)
		} else {
			log.Printf("SubFlow stopped (%s)", code)
		}
		if statusServer != nil {
			waitForShutdown()
		}
		return
	}
}

func safePocketBaseCommand(args []string) bool {
	for _, arg := range args[1:] {
		if arg == "--help" || arg == "-h" || arg == "--version" || arg == "version" || strings.HasPrefix(arg, "--help=") {
			return true
		}
	}
	return unknownPocketBaseCommand(args)
}

// unknownPocketBaseCommand reports a command PocketBase rejects without opening
// the database, so it must not start an upgrade or be recorded as a failed one.
func unknownPocketBaseCommand(args []string) bool {
	app := pocketbase.New()
	app.RootCmd.AddCommand(cmd.NewSuperuserCommand(app), cmd.NewServeCommand(app, false))
	_, _, err := app.RootCmd.Find(args[1:])
	return err != nil
}

func waitForShutdown() {
	shutdown := make(chan os.Signal, 1)
	signal.Notify(shutdown, os.Interrupt, syscall.SIGTERM)
	<-shutdown
	signal.Stop(shutdown)
}
