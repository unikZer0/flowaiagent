package services

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestOdooReadAndPrepareTaskChange(t *testing.T) {
	calls := 0
	odoo := &demoOdoo{origin: "https://odoo.example", database: "test_db", key: "test-key"}
	odoo.client.Transport = googleTransport(func(req *http.Request) (*http.Response, error) {
		calls++
		if req.Method != "POST" || req.URL.Path != "/json/2/project.task/search_read" ||
			req.Header.Get("Authorization") != "Bearer test-key" || req.Header.Get("X-Odoo-Database") != "test_db" {
			t.Fatal("unexpected Odoo request")
		}
		var body struct {
			Domain [][]any
			Limit  int
		}
		if err := json.NewDecoder(req.Body).Decode(&body); err != nil || body.Limit != 1 || len(body.Domain) != 1 ||
			body.Domain[0][0] != "id" || body.Domain[0][2] != float64(42) {
			t.Fatal("unexpected Odoo record filter")
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`[{"id":42,"name":"Before","stage_id":[5,"In progress"],"write_date":"2026-12-16 01:02:03"}]`))}, nil
	})
	if _, err := odoo.search(t.Context(), odooReadInput{Model: "res.users"}); err == nil {
		t.Fatal("unexpected model access")
	}
	edit, err := odoo.prepare(t.Context(), odooTaskInput{Action: "update", RecordID: 42, Name: "After"})
	if err != nil || calls != 1 || edit.Name != "After" || edit.PreviousName != "Before" || edit.PreviousStageID != 5 || edit.Revision == "" {
		t.Fatalf("unexpected proposal: %+v, %v", edit, err)
	}
}

func TestLocalizeOdooAttendance(t *testing.T) {
	location, err := time.LoadLocation("Asia/Bangkok")
	if err != nil {
		t.Fatal(err)
	}
	records := []map[string]any{
		{"check_in": "2026-12-10 01:31:07", "check_out": false, "date_deadline": "2026-12-10"},
		{"check_in": "2026-12-09 01:27:29", "check_out": "2026-12-09 23:00:00"},
	}
	localizeOdooRecords(records, location)
	if records[0]["check_in"] != "2026-12-10T08:31:07+07:00" || records[1]["check_in"] != "2026-12-09T08:27:29+07:00" ||
		records[1]["check_out"] != "2026-12-10T06:00:00+07:00" || records[0]["check_out"] != false || records[0]["date_deadline"] != "2026-12-10" {
		t.Fatalf("unexpected localized records: %v", records)
	}
}
