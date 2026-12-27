package dbclient

import (
	"fmt"
	"regexp"
	"strings"
)

var reSQLIdent = regexp.MustCompile(`^[a-zA-Z0-9_]{1,64}$`)

// ValidateSQLIdent prevents SQL injection on table/column/database/user identifiers.
func ValidateSQLIdent(s string) error {
	if !reSQLIdent.MatchString(s) {
		return fmt.Errorf("invalid SQL identifier %q", s)
	}
	return nil
}

// TableInfo summarizes a database table.
type TableInfo struct {
	Name   string `json:"name"`
	Rows   string `json:"rows"`
	Size   string `json:"size"`
	Engine string `json:"engine"`
}

// ColumnInfo summarizes a single table column.
type ColumnInfo struct {
	Name     string `json:"name"`
	Type     string `json:"type"`
	Nullable bool   `json:"nullable"`
	Default  string `json:"default"`
	IsPK     bool   `json:"is_pk"`
}

// SlowQueryEntry represents a slow SQL query record.
type SlowQueryEntry struct {
	Query      string `json:"query"`
	Calls      string `json:"calls"`
	AvgTimeMs  string `json:"avg_time_ms"`
	TotalTime  string `json:"total_time"`
}

// ListTables lists tables inside dbName for postgres / mysql / mariadb.
func (m *Manager) ListTables(serverID, dbName string) ([]TableInfo, error) {
	if err := ValidateSQLIdent(dbName); err != nil {
		return nil, err
	}
	srv, pw, err := m.loadServer(serverID)
	if err != nil {
		return nil, err
	}
	if isMockDBMode() {
		return []TableInfo{
			{Name: "users", Rows: "42", Size: "64 kB", Engine: srv.Engine},
			{Name: "audit_logs", Rows: "1280", Size: "512 kB", Engine: srv.Engine},
		}, nil
	}
	var sqlText string
	switch srv.Engine {
	case "postgresql":
		sqlText = `SELECT tablename, COALESCE(n_live_tup::text,'0'), pg_size_pretty(pg_total_relation_size(schemaname||'.'||tablename)), 'pg' FROM pg_tables t LEFT JOIN pg_stat_user_tables s ON t.tablename=s.relname WHERE schemaname='public' ORDER BY tablename;`
	case "mysql", "mariadb":
		sqlText = fmt.Sprintf(`SELECT table_name, COALESCE(table_rows,0), COALESCE(ROUND((data_length+index_length)/1024,1),0), COALESCE(engine,'') FROM information_schema.tables WHERE table_schema='%s' ORDER BY table_name;`, dbName)
	default:
		return nil, fmt.Errorf("table browser not supported for engine %s", srv.Engine)
	}
	raw, err := m.runSQLRaw(srv, pw, dbName, sqlText)
	if err != nil {
		return nil, err
	}
	out := make([]TableInfo, 0)
	for _, ln := range strings.Split(strings.TrimSpace(raw), "\n") {
		ln = strings.TrimSpace(ln)
		if ln == "" {
			continue
		}
		parts := strings.Split(ln, "\t")
		if len(parts) < 2 {
			parts = strings.Split(ln, "|")
		}
		if len(parts) >= 1 {
			ti := TableInfo{Name: strings.TrimSpace(parts[0])}
			if len(parts) >= 2 {
				ti.Rows = strings.TrimSpace(parts[1])
			}
			if len(parts) >= 3 {
				ti.Size = strings.TrimSpace(parts[2])
			}
			if len(parts) >= 4 {
				ti.Engine = strings.TrimSpace(parts[3])
			}
			out = append(out, ti)
		}
	}
	return out, nil
}

// GetTableSchema returns columns for a table.
func (m *Manager) GetTableSchema(serverID, dbName, table string) ([]ColumnInfo, error) {
	if err := ValidateSQLIdent(dbName); err != nil {
		return nil, err
	}
	if err := ValidateSQLIdent(table); err != nil {
		return nil, err
	}
	srv, _, err := m.loadServer(serverID)
	if err != nil {
		return nil, err
	}
	if isMockDBMode() {
		return []ColumnInfo{
			{Name: "id", Type: "bigint", Nullable: false, IsPK: true},
			{Name: "name", Type: "varchar(128)", Nullable: false},
			{Name: "created_at", Type: "timestamp", Nullable: true},
		}, nil
	}
	var sqlText string
	switch srv.Engine {
	case "postgresql":
		sqlText = fmt.Sprintf(`SELECT column_name, data_type, is_nullable, COALESCE(column_default,'') FROM information_schema.columns WHERE table_schema='public' AND table_name='%s' ORDER BY ordinal_position;`, table)
	case "mysql", "mariadb":
		sqlText = fmt.Sprintf(`SELECT column_name, column_type, is_nullable, COALESCE(column_default,''), column_key FROM information_schema.columns WHERE table_schema='%s' AND table_name='%s' ORDER BY ordinal_position;`, dbName, table)
	default:
		return nil, fmt.Errorf("schema inspect not supported for engine %s", srv.Engine)
	}
	_, pw, _ := m.loadServer(serverID)
	raw, err := m.runSQLRaw(srv, pw, dbName, sqlText)
	if err != nil {
		return nil, err
	}
	out := make([]ColumnInfo, 0)
	for _, ln := range strings.Split(strings.TrimSpace(raw), "\n") {
		parts := strings.Split(ln, "\t")
		if len(parts) < 2 {
			parts = strings.Split(ln, "|")
		}
		if len(parts) >= 3 {
			c := ColumnInfo{
				Name:     strings.TrimSpace(parts[0]),
				Type:     strings.TrimSpace(parts[1]),
				Nullable: strings.EqualFold(strings.TrimSpace(parts[2]), "YES"),
			}
			if len(parts) >= 4 {
				c.Default = strings.TrimSpace(parts[3])
			}
			if len(parts) >= 5 && strings.EqualFold(strings.TrimSpace(parts[4]), "PRI") {
				c.IsPK = true
			}
			out = append(out, c)
		}
	}
	return out, nil
}

// ListTableRows returns paginated rows for table.
func (m *Manager) ListTableRows(serverID, dbName, table string, page, pageSize int) (string, error) {
	if err := ValidateSQLIdent(dbName); err != nil {
		return "", err
	}
	if err := ValidateSQLIdent(table); err != nil {
		return "", err
	}
	if page < 1 {
		page = 1
	}
	if pageSize <= 0 || pageSize > 200 {
		pageSize = 50
	}
	offset := (page - 1) * pageSize
	srv, pw, err := m.loadServer(serverID)
	if err != nil {
		return "", err
	}
	if isMockDBMode() {
		return fmt.Sprintf("id\tname\tcreated_at\n1\tdemo-row\t2026-12-27 00:00:00\n"), nil
	}
	var sqlText string
	if srv.Engine == "postgresql" {
		sqlText = fmt.Sprintf(`SELECT * FROM "%s" LIMIT %d OFFSET %d;`, table, pageSize, offset)
	} else {
		sqlText = fmt.Sprintf("SELECT * FROM `%s` LIMIT %d OFFSET %d;", table, pageSize, offset)
	}
	return m.runSQLRaw(srv, pw, dbName, sqlText)
}

// ListSlowQueries returns top slow queries when enabled.
func (m *Manager) ListSlowQueries(serverID string) ([]SlowQueryEntry, error) {
	srv, pw, err := m.loadServer(serverID)
	if err != nil {
		return nil, err
	}
	if isMockDBMode() {
		return []SlowQueryEntry{
			{Query: "SELECT * FROM audit_logs ORDER BY created_at DESC LIMIT 100", Calls: "18", AvgTimeMs: "142.5", TotalTime: "2565 ms"},
		}, nil
	}
	var sqlText string
	switch srv.Engine {
	case "postgresql":
		sqlText = `SELECT LEFT(query, 240), calls::text, ROUND(mean_exec_time::numeric,2)::text, ROUND(total_exec_time::numeric,2)::text FROM pg_stat_statements ORDER BY mean_exec_time DESC LIMIT 20;`
	case "mysql", "mariadb":
		sqlText = `SELECT LEFT(sql_text, 240), '1', query_time, lock_time FROM mysql.slow_log ORDER BY start_time DESC LIMIT 20;`
	default:
		return []SlowQueryEntry{}, nil
	}
	raw, err := m.runSQLRaw(srv, pw, "", sqlText)
	if err != nil {
		return nil, err
	}
	out := make([]SlowQueryEntry, 0)
	for _, ln := range strings.Split(strings.TrimSpace(raw), "\n") {
		parts := strings.Split(ln, "\t")
		if len(parts) < 2 {
			parts = strings.Split(ln, "|")
		}
		if len(parts) >= 3 {
			e := SlowQueryEntry{Query: strings.TrimSpace(parts[0]), Calls: strings.TrimSpace(parts[1]), AvgTimeMs: strings.TrimSpace(parts[2])}
			if len(parts) >= 4 {
				e.TotalTime = strings.TrimSpace(parts[3])
			}
			out = append(out, e)
		}
	}
	return out, nil
}

// loadServer loads server metadata and decrypted password from store.
func (m *Manager) loadServer(id string) (Server, string, error) {
	var s Server
	var pwEnc string
	err := m.st.DB.QueryRow(`SELECT id, node_id, name, engine, deploy_mode, host, port, admin_user, admin_password_enc, COALESCE(image,''), COALESCE(service_name,''), status FROM db_servers WHERE id=?`, id).
		Scan(&s.ID, &s.NodeID, &s.Name, &s.Engine, &s.DeployMode, &s.Host, &s.Port, &s.AdminUser, &pwEnc, &s.Image, &s.ServiceName, &s.Status)
	if err != nil {
		return s, "", err
	}
	pw, _ := m.st.Vault.Decrypt(pwEnc)
	return s, pw, nil
}

func (m *Manager) runSQLRaw(srv Server, pw, dbName, sqlText string) (string, error) {
	_ = pw
	out, _, err := m.ExecSQL(srv.ID, dbName, sqlText)
	return out, err
}
