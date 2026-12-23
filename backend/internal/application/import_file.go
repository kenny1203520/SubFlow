package application

import (
	"bytes"
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"errors"
	"io"
	"strings"
	"unicode/utf8"

	"subflow/internal/domain"
)

const (
	// MaxImportBytes and MaxImportRows bound one uploaded file.
	MaxImportBytes = 2 << 20
	MaxImportRows  = 2000
)

// ImportError rejects a whole import with a code the client can translate.
type ImportError struct {
	Code string
	err  error
}

func (e *ImportError) Error() string { return "import rejected: " + e.Code }
func (e *ImportError) Unwrap() error { return e.err }

func importError(code string) error { return &ImportError{Code: code, err: domain.ErrInvalid} }

// csvRecord is one record of the uploaded file and the line it starts on.
type csvRecord struct {
	line  int
	cells []string
}

func fileHash(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// readCSV decodes an upload into non-blank records, without the byte order
// mark Excel writes and without the export's formula guard.
func readCSV(data []byte) ([]csvRecord, error) {
	if len(data) > MaxImportBytes {
		return nil, importError("file_too_large")
	}
	data = bytes.TrimPrefix(data, []byte("\xEF\xBB\xBF"))
	if !utf8.Valid(data) {
		return nil, importError("not_utf8")
	}
	reader := csv.NewReader(bytes.NewReader(data))
	reader.FieldsPerRecord = -1
	records := make([]csvRecord, 0)
	for {
		cells, err := reader.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, importError("invalid_csv")
		}
		blank := true
		for i := range cells {
			cells[i] = strings.TrimSpace(unguardFormulaCell(cells[i]))
			blank = blank && cells[i] == ""
		}
		if blank {
			continue
		}
		line, _ := reader.FieldPos(0)
		records = append(records, csvRecord{line: line, cells: cells})
		// Two extra records leave room for the export's note and header rows.
		if len(records) > MaxImportRows+2 {
			return nil, importError("too_many_rows")
		}
	}
	if len(records) == 0 {
		return nil, importError("no_rows")
	}
	return records, nil
}
