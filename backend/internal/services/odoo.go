package services

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"flow-ai-workforce/backend/internal/models"
	"flow-ai-workforce/backend/internal/repositories"

	"google.golang.org/adk/v2/agent"
	"google.golang.org/adk/v2/tool"
	"google.golang.org/adk/v2/tool/functiontool"
)

const odooReadTool = "search_odoo_records"

type demoOdoo struct {
	memberID, companyID                string
	origin, database, key, fingerprint string
	client                             http.Client
}

func (s *DemoChat) EnableDemoOdoo(owner repositories.DemoMember, baseURL, database, key string) error {
	if strings.TrimSpace(key) == "" {
		return nil
	}
	target, err := url.Parse(strings.TrimSpace(baseURL))
	if err != nil || target.Scheme != "https" || target.Hostname() == "" || target.User != nil ||
		(target.Path != "" && target.Path != "/") || target.RawQuery != "" || target.Fragment != "" {
		return errors.New("ODOO_BASE_URL must be an HTTPS origin without credentials or a path")
	}
	origin := strings.TrimRight(target.String(), "/")
	database, key = strings.TrimSpace(database), strings.TrimSpace(key)
	digest := sha256.Sum256([]byte(origin + "\x00" + database + "\x00" + key))
	s.engine.odoo = &demoOdoo{
		memberID: owner.ID, companyID: owner.Company.ID, origin: origin, database: database, key: key,
		fingerprint: hex.EncodeToString(digest[:]),
		client:      http.Client{Timeout: 12 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }},
	}
	return nil
}

func (o *demoOdoo) available(item repositories.ClaimedExecution) bool {
	return o != nil && o.companyID == item.CompanyID && o.memberID == item.MemberID
}

var odooReadFields = map[string][]string{
	"sale.order":            {"id", "name", "state", "date_order", "amount_total", "currency_id"},
	"crm.lead":              {"id", "name", "stage_id", "expected_revenue", "date_deadline"},
	"stock.quant":           {"id", "product_id", "location_id", "quantity", "reserved_quantity"},
	"account.move":          {"id", "name", "move_type", "state", "invoice_date", "amount_total", "currency_id"},
	"purchase.order":        {"id", "name", "state", "date_order", "amount_total", "currency_id"},
	"project.project":       {"id", "name", "active"},
	"project.task":          {"id", "name", "project_id", "stage_id", "date_deadline", "write_date"},
	"hr.employee":           {"id", "name", "job_title", "department_id"},
	"hr.attendance":         {"id", "employee_id", "check_in", "check_out", "worked_hours"},
	"account.analytic.line": {"id", "name", "date", "project_id", "task_id", "unit_amount"},
}

type odooRequestError struct{ status int }

func (e odooRequestError) Error() string {
	return fmt.Sprintf("Odoo returned HTTP %d. Check the API key, database and model permissions.", e.status)
}

func (o *demoOdoo) call(ctx context.Context, model, method string, input any, result any) error {
	body, err := json.Marshal(input)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, o.origin+"/json/2/"+model+"/"+method, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+o.key)
	req.Header.Set("Content-Type", "application/json")
	if o.database != "" {
		req.Header.Set("X-Odoo-Database", o.database)
	}
	response, err := o.client.Do(req)
	if err != nil {
		return errors.New("could not reach the configured Odoo server")
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return odooRequestError{response.StatusCode}
	}
	const maxResponse = 128 * 1024
	data, err := io.ReadAll(io.LimitReader(response.Body, maxResponse+1))
	if err != nil || len(data) > maxResponse || json.Unmarshal(data, result) != nil {
		return errors.New("Odoo response could not be verified")
	}
	return nil
}

type odooReadInput struct {
	Model        string `json:"model"`
	NameContains string `json:"name_contains,omitempty"`
	ID           int64  `json:"id,omitempty"`
	Limit        int    `json:"limit,omitempty"`
}

func (o *demoOdoo) search(ctx context.Context, in odooReadInput) ([]map[string]any, error) {
	fields, ok := odooReadFields[in.Model]
	if !ok || len(in.NameContains) > 160 || in.ID < 0 || in.Limit < 0 || in.Limit > 50 {
		return nil, errors.New("choose a supported Odoo model, an optional ID or name, and a limit up to 50")
	}
	domain := [][]any{}
	if in.ID > 0 {
		domain = append(domain, []any{"id", "=", in.ID})
	}
	if in.NameContains != "" {
		domain = append(domain, []any{"display_name", "ilike", in.NameContains})
	}
	if in.Limit == 0 {
		in.Limit = 20
	}
	var records []map[string]any
	err := o.call(ctx, in.Model, "search_read", map[string]any{"domain": domain, "fields": fields, "limit": in.Limit, "order": "id desc"}, &records)
	return records, err
}

type odooTaskInput struct {
	Action    string `json:"action"`
	RecordID  int64  `json:"record_id,omitempty"`
	ProjectID int64  `json:"project_id,omitempty"`
	Name      string `json:"name,omitempty"`
	StageID   int64  `json:"stage_id,omitempty"`
}

type odooProposal struct {
	Change       models.OdooTaskChange
	DriveID      string
	AgentVersion int64
}

func (o *demoOdoo) prepare(ctx context.Context, input odooTaskInput) (models.OdooTaskChange, error) {
	edit := models.OdooTaskChange{Action: input.Action, RecordID: input.RecordID, ProjectID: input.ProjectID,
		Name: strings.TrimSpace(input.Name), StageID: input.StageID, ConnectionFingerprint: o.fingerprint}
	if len(edit.Name) > 240 || strings.ContainsRune(edit.Name, 0) || edit.StageID < 0 {
		return edit, errors.New("provide a valid task name or stage")
	}
	switch input.Action {
	case "create":
		if edit.ProjectID <= 0 || edit.RecordID != 0 || edit.Name == "" {
			return edit, errors.New("creating a task requires a project ID and task name")
		}
	case "update":
		if edit.RecordID <= 0 || edit.ProjectID != 0 || (edit.Name == "" && edit.StageID == 0) {
			return edit, errors.New("updating a task requires its record ID and a new name or stage")
		}
		rows, err := o.search(ctx, odooReadInput{Model: "project.task", ID: edit.RecordID, Limit: 1})
		if err != nil {
			return edit, err
		}
		if len(rows) != 1 {
			return edit, errors.New("the Odoo task was not found or is unavailable")
		}
		edit.PreviousName, _ = rows[0]["name"].(string)
		edit.Revision, _ = rows[0]["write_date"].(string)
		edit.PreviousStageID = odooRelationID(rows[0]["stage_id"])
		if edit.Revision == "" {
			return edit, errors.New("Odoo task revision is unavailable")
		}
	default:
		return edit, errors.New("choose create or update")
	}
	return edit, nil
}

func odooRelationID(value any) int64 {
	pair, ok := value.([]any)
	if !ok || len(pair) == 0 {
		return 0
	}
	id, _ := pair[0].(float64)
	return int64(id)
}

func localizeOdooRecords(records []map[string]any, location *time.Location) {
	for _, record := range records {
		for _, field := range []string{"check_in", "check_out", "date_order", "write_date", "date_deadline"} {
			value, ok := record[field].(string)
			if !ok {
				continue
			}
			instant, err := time.Parse("2006-01-02 15:04:05", value)
			if err != nil {
				instant, err = time.Parse(time.RFC3339, value)
			}
			if err == nil {
				record[field] = instant.In(location).Format(time.RFC3339Nano)
			}
		}
	}
}

func (o *demoOdoo) recordURL(model string, id int64) string {
	return fmt.Sprintf("%s/web#id=%d&model=%s&view_type=form", o.origin, id, model)
}

func (o *demoOdoo) readTool(timezone string) (tool.Tool, error) {
	location, err := time.LoadLocation(timezone)
	if err != nil {
		return nil, err
	}
	return functiontool.New(functiontool.Config{Name: odooReadTool, Description: "Read recent Odoo records for summaries. Models: sale.order, crm.lead, stock.quant, account.move, purchase.order, project.project, project.task, hr.employee, hr.attendance, account.analytic.line. Filter by ID or name if known. Results have a bounded limit; do not treat them as complete totals."},
		func(ctx agent.Context, in odooReadInput) (map[string]any, error) {
			records, err := o.search(ctx, in)
			if err != nil {
				return map[string]any{"error": err.Error()}, nil
			}
			localizeOdooRecords(records, location)
			for _, record := range records {
				id, ok := record["id"].(float64)
				if ok && id > 0 && id <= 1<<53 && id == float64(int64(id)) {
					record["source_url"] = o.recordURL(in.Model, int64(id))
				}
			}
			return map[string]any{"records": records, "timezone": timezone}, nil
		})
}

func (o *demoOdoo) taskTool(propose func(models.OdooTaskChange) error) (tool.Tool, error) {
	return functiontool.New(functiontool.Config{Name: models.ChangeOdooTask, Description: "Propose creating an Odoo project task or updating a task name or stage. Resolve record or project IDs from Odoo and ask when ambiguous. This tool only proposes a change for human approval."},
		func(ctx agent.Context, in odooTaskInput) (map[string]string, error) {
			edit, err := o.prepare(ctx, in)
			if err == nil {
				err = propose(edit)
			}
			if err != nil {
				return map[string]string{"error": err.Error()}, nil
			}
			return map[string]string{"status": "awaiting_human_approval"}, nil
		})
}

func (s *DemoChat) odooPreview(ctx context.Context, approval models.GmailApproval) (models.OdooTaskChange, error) {
	var edit models.OdooTaskChange
	raw, err := s.approvalPayload(ctx, approval)
	if err != nil {
		return edit, err
	}
	defer clear(raw)
	if json.Unmarshal(raw, &edit) != nil {
		return edit, repositories.ErrApprovalUnavailable
	}
	o := s.engine.odoo
	if !o.available(repositories.ClaimedExecution{CompanyID: approval.CompanyID, MemberID: approval.MemberID}) ||
		edit.ConnectionFingerprint != o.fingerprint {
		return edit, repositories.ErrApprovalUnavailable
	}
	return edit, nil
}

func (s *DemoChat) applyApprovedOdoo(ctx context.Context, item repositories.ClaimedExecution, approval models.GmailApproval) (string, bool, error) {
	if _, err := s.auth.activeMember(ctx, item.MemberID, true); err != nil {
		return "", false, err
	}
	if err := s.engine.checkLineAccess(ctx, item); err != nil {
		return "", false, err
	}
	edit, err := s.odooPreview(ctx, approval)
	if err != nil {
		return "", false, err
	}
	o := s.engine.odoo
	vals := map[string]any{}
	if edit.Name != "" {
		vals["name"] = edit.Name
	}
	if edit.StageID > 0 {
		vals["stage_id"] = edit.StageID
	}
	id := edit.RecordID
	if edit.Action == "update" {
		current, err := o.search(ctx, odooReadInput{Model: "project.task", ID: id, Limit: 1})
		if err != nil {
			return "", false, err
		}
		if len(current) != 1 || current[0]["write_date"] != edit.Revision || current[0]["name"] != edit.PreviousName ||
			odooRelationID(current[0]["stage_id"]) != edit.PreviousStageID {
			return "", false, errOdooTaskChanged
		}
	} else {
		vals["project_id"] = edit.ProjectID
	}
	if err := s.store.ConsumeGmailApproval(ctx, approval); err != nil {
		return "", false, err
	}
	if edit.Action == "create" {
		var ids []int64
		err = o.call(ctx, "project.task", "create", map[string]any{"vals_list": []any{vals}}, &ids)
		if err == nil && len(ids) == 1 {
			id = ids[0]
		}
	} else {
		var updated bool
		err = o.call(ctx, "project.task", "write", map[string]any{"ids": []int64{id}, "vals": vals}, &updated)
		if err == nil && !updated {
			err = errors.New("Odoo did not confirm the update")
		}
	}
	if err != nil || id <= 0 {
		return "", true, ErrGoogleVerify
	}
	rows, err := o.search(ctx, odooReadInput{Model: "project.task", ID: id, Limit: 1})
	if err != nil || len(rows) != 1 || (edit.Name != "" && rows[0]["name"] != edit.Name) ||
		(edit.StageID > 0 && odooRelationID(rows[0]["stage_id"]) != edit.StageID) ||
		(edit.ProjectID > 0 && odooRelationID(rows[0]["project_id"]) != edit.ProjectID) {
		return "", true, ErrGoogleVerify
	}
	return o.recordURL("project.task", id), true, nil
}

var errOdooTaskChanged = errors.New("Odoo task changed after the proposal")
