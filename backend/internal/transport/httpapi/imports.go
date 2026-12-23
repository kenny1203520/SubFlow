package httpapi

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"subflow/internal/application"
)

// maxImportRequest leaves room for the options and multipart framing around
// the file.
const maxImportRequest = application.MaxImportBytes + 256<<10

// importCodePrefix namespaces import rejection codes for the client.
const importCodePrefix = "import_"

type importUpload struct {
	data    []byte
	options application.ImportOptions
}

// readImportUpload reads the multipart "file" and "options" fields. A non
// empty code says why the request was refused.
func readImportUpload(e *core.RequestEvent) (importUpload, string) {
	var upload importUpload
	e.Request.Body = http.MaxBytesReader(e.Response, e.Request.Body, maxImportRequest)
	if err := e.Request.ParseMultipartForm(maxImportRequest); err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			return upload, "file_too_large"
		}
		return upload, "invalid_upload"
	}
	defer func() {
		// Leftover temporary files must not fail an upload that was already read.
		if err := e.Request.MultipartForm.RemoveAll(); err != nil {
			e.App.Logger().Warn("remove import upload temporary files", "error", err)
		}
	}()
	file, _, err := e.Request.FormFile("file")
	if err != nil {
		return upload, "missing_file"
	}
	defer file.Close()
	if upload.data, err = io.ReadAll(io.LimitReader(file, application.MaxImportBytes+1)); err != nil {
		return upload, "invalid_upload"
	}
	if len(upload.data) > application.MaxImportBytes {
		return upload, "file_too_large"
	}
	if raw := e.Request.FormValue("options"); raw != "" {
		if err := json.Unmarshal([]byte(raw), &upload.options); err != nil {
			return upload, "invalid_upload"
		}
	}
	return upload, ""
}

func (a *API) previewImport(e *core.RequestEvent) error {
	upload, code := readImportUpload(e)
	if code != "" {
		return fail(e, a.Service.RejectImport(e.Request.Context(), authID(e), groupID(e), application.ImportPreviewAction, code))
	}
	preview, err := a.Service.PreviewImport(e.Request.Context(), authID(e), groupID(e), upload.data, upload.options)
	if err != nil {
		return fail(e, err)
	}
	return ok(e, http.StatusOK, preview, nil)
}

func (a *API) commitImport(e *core.RequestEvent) error {
	upload, code := readImportUpload(e)
	if code != "" {
		return fail(e, a.Service.RejectImport(e.Request.Context(), authID(e), groupID(e), application.ImportCommitAction, code))
	}
	result, err := a.Service.CommitImport(e.Request.Context(), authID(e), groupID(e), upload.data, upload.options)
	if err != nil {
		return fail(e, err)
	}
	return ok(e, http.StatusCreated, result, nil)
}
