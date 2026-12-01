package httpapi_test

import (
	"context"
	"net/url"
	"testing"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tests"

	"subflow/internal/adapters"
	"subflow/internal/application"
	"subflow/internal/domain"
	"subflow/internal/security"
	"subflow/internal/transport/httpapi"
	"subflow/internal/upgrade"
)

// apiFixture wires a PocketBase test app + Service exactly like the
// application package's own fixtures (e.g. newHistoricalFixture), and adds
// what tests.ApiScenario needs to drive requests through the real HTTP
// router instead of calling Service methods directly.
type apiFixture struct {
	app                *tests.TestApp
	stores             adapters.Stores
	service            *application.Service
	certificates       *security.ServerCertificateManager
	certificateDataDir string
}

// newAPITestApp seeds schema only (no users/groups) so each test file can
// seed exactly the fixture data its scenarios need.
func newAPITestApp(t *testing.T) *apiFixture {
	t.Helper()
	app, err := tests.NewTestApp()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(app.Cleanup)
	applyLatestTestMigrations(t, app, nil)
	stores, err := adapters.New("pocketbase", app)
	if err != nil {
		t.Fatal(err)
	}
	service := application.New(stores, "test-only-root-key")
	service.Cipher = security.NewSettingsCipher("test-share-settings-key")
	return &apiFixture{app: app, stores: stores, service: service}
}

// newUninitializedAPITestApp is like newAPITestApp but also captures the
// one-time setup link's token, for exercising the setup/initialize flow
// which newAPITestApp's plain EnsureSchema call discards.
func newUninitializedAPITestApp(t *testing.T) (*apiFixture, string) {
	t.Helper()
	app, err := tests.NewTestApp()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(app.Cleanup)
	setupLink := ""
	applyLatestTestMigrations(t, app, &setupLink)
	parsed, err := url.Parse(setupLink)
	if err != nil {
		t.Fatal(err)
	}
	stores, err := adapters.New("pocketbase", app)
	if err != nil {
		t.Fatal(err)
	}
	service := application.New(stores, "test-only-root-key")
	service.Cipher = security.NewSettingsCipher("test-share-settings-key")
	return &apiFixture{app: app, stores: stores, service: service}, parsed.Query().Get("token")
}

func applyLatestTestMigrations(t *testing.T, app *tests.TestApp, setupLink *string) {
	t.Helper()
	manager, err := upgrade.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := manager.Close(); err != nil {
			t.Errorf("close test migration manager: %v", err)
		}
	})
	if err := upgrade.RunMigrations(
		context.Background(),
		app,
		manager,
		upgrade.Migrations("pocketbase", "https://localhost:8080", setupLink),
		upgrade.MigrationAudit("pocketbase", "test-only-root-key"),
	); err != nil {
		t.Fatal(err)
	}
}

// factory adapts this fixture's already-seeded app into a
// tests.ApiScenario.TestAppFactory, so scenarios reuse it instead of each
// getting a fresh empty one.
func (f *apiFixture) factory() func(t testing.TB) *tests.TestApp {
	return func(t testing.TB) *tests.TestApp { return f.app }
}

// beforeTest registers the real API routes exactly like
// cmd/subflow/main.go's OnServe hook does, so scenarios exercise routing,
// auth middleware, and handler wiring, not just Service methods directly.
func (f *apiFixture) beforeTest() func(t testing.TB, app *tests.TestApp, e *core.ServeEvent) {
	return func(t testing.TB, app *tests.TestApp, e *core.ServeEvent) {
		(&httpapi.API{Service: f.service, Certificates: f.certificates}).RegisterRoutes(e)
		(&httpapi.CollaborationAPI{Service: &application.CollaborationService{Base: f.service, Environment: "development", AppURL: "https://localhost:8080"}}).RegisterRoutes(e)
	}
}

func (f *apiFixture) enableCertificateManagement(t *testing.T) {
	t.Helper()
	f.certificateDataDir = t.TempDir()
	manager, err := security.OpenServerCertificateManager(f.certificateDataDir)
	if err != nil {
		t.Fatal(err)
	}
	f.certificates = manager
}

func (f *apiFixture) assignSystemAdmin(t *testing.T, user *core.Record) {
	t.Helper()
	roles, err := f.stores.Roles.List(context.Background(), "system", "")
	if err != nil {
		t.Fatal(err)
	}
	for _, role := range roles {
		if role.Key != "admin" {
			continue
		}
		record, findErr := f.app.FindRecordById("users", user.Id)
		if findErr != nil {
			t.Fatal(findErr)
		}
		record.Set("system_role", role.ID)
		if saveErr := f.app.Save(record); saveErr != nil {
			t.Fatal(saveErr)
		}
		return
	}
	t.Fatal("expected seeded system administrator role")
}

func (f *apiFixture) createUser(t *testing.T, email string) *core.Record {
	t.Helper()
	users, err := f.app.FindCollectionByNameOrId("users")
	if err != nil {
		t.Fatal(err)
	}
	record := core.NewRecord(users)
	record.Set("email", email)
	record.Set("name", email)
	record.Set("timezone", "UTC")
	record.SetPassword("correct-horse-battery-staple")
	if err = f.app.Save(record); err != nil {
		t.Fatal(err)
	}
	return record
}

func (f *apiFixture) token(t *testing.T, record *core.Record) string {
	t.Helper()
	token, err := record.NewAuthToken()
	if err != nil {
		t.Fatal(err)
	}
	return token
}

// seedGroup creates a group owned by owner, with member (if non-empty)
// added as a regular member.
func (f *apiFixture) seedGroup(t *testing.T, owner, member string) *domain.Group {
	t.Helper()
	ctx := context.Background()
	group := &domain.Group{Name: "API Test Group", Currency: domain.CurrencyTWD, Color: "#7057e8", OwnerID: owner, Timezone: "UTC"}
	if err := f.stores.Groups.Create(ctx, group); err != nil {
		t.Fatal(err)
	}
	if err := f.stores.Memberships.Create(ctx, &domain.Membership{GroupID: group.ID, UserID: owner, Role: domain.RoleOwner}); err != nil {
		t.Fatal(err)
	}
	if member != "" {
		if err := f.stores.Memberships.Create(ctx, &domain.Membership{GroupID: group.ID, UserID: member, Role: domain.RoleMember}); err != nil {
			t.Fatal(err)
		}
	}
	return group
}
