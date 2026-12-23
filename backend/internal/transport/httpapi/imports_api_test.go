package httpapi_test

import (
	"bytes"
	"mime/multipart"
	"net/http"
	"strings"
	"testing"

	"ganigeorgiev.com/pocketbase/pocketbase/tests"
)

func importBody(t *testing.T, data, options string) (*bytes.Buffer, string) {
	t.Helper()
	body := &bytes.Buffer{}
	writer := multipart.NewWriter(body)
	part, err := writer.CreateFormFile("file", "ledger.csv")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write([]byte(data)); err != nil {
		t.Fatal(err)
	}
	if err := writer.WriteField("options", options); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	return body, writer.FormDataContentType()
}

func TestImportEndpoints(t *testing.T) {
	f := newAPITestApp(t)
	owner := f.createUser(t, "import-owner@example.com")
	group := f.seedGroup(t, owner.Id, "")
	base := "/api/subflow/v1/groups/" + group.ID + "/imports"
	const csv = "date,title,amount\n2026-08-01,Lunch,100\n"
	const options = `{"mapping":{"date":"date","title":"title","amount":"amount"}}`

	for _, tc := range []struct {
		name, url, data, options string
		auth                     bool
		status                   int
		expect                   []string
		action, outcome          string
	}{
		{"preview", base + "/preview", csv, options, true, http.StatusOK, []string{`"canCommit":true`, `"fileHash"`}, "import.previewed", "success"},
		{"unconfirmed commit", base, csv, options, true, http.StatusUnprocessableEntity, []string{`"code":"import_file_changed"`}, "import.completed", "failure"},
		{"bad options", base + "/preview", csv, "{", true, http.StatusUnprocessableEntity, []string{`"code":"import_invalid_upload"`}, "import.previewed", "failure"},
		{"oversized", base, strings.Repeat("x", 3<<20), options, true, http.StatusUnprocessableEntity, []string{`"code":"import_file_too_large"`}, "import.completed", "failure"},
		{"anonymous", base + "/preview", csv, options, false, http.StatusUnauthorized, []string{`"status":401`}, "", ""},
	} {
		body, contentType := importBody(t, tc.data, tc.options)
		headers := map[string]string{"Content-Type": contentType}
		if tc.auth {
			headers["Authorization"] = f.token(t, owner)
		}
		before := 0
		if tc.action != "" {
			before = f.auditCount(t, tc.action, tc.outcome)
		}
		(&tests.ApiScenario{Name: tc.name, Method: http.MethodPost, URL: tc.url, Body: body, Headers: headers, ExpectedStatus: tc.status, ExpectedContent: tc.expect, TestAppFactory: f.factory(), BeforeTestFunc: f.beforeTest(), DisableTestAppCleanup: true}).Test(t)
		if tc.action != "" && f.auditCount(t, tc.action, tc.outcome) != before+1 {
			t.Errorf("%s: no %s %s audit", tc.name, tc.action, tc.outcome)
		}
	}
}

func (f *apiFixture) auditCount(t *testing.T, action, outcome string) int {
	t.Helper()
	records, err := f.app.FindRecordsByFilter("audit_logs", "action='"+action+"' && outcome='"+outcome+"'", "", 0, 0, nil)
	if err != nil {
		t.Fatal(err)
	}
	return len(records)
}
