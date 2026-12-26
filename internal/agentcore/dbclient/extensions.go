package dbclient

import (
	"compress/gzip"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"

	"panel/internal/agentcore/hostsys"
)

var (
	reDangerousSQLMeta = regexp.MustCompile(`(?im)^\s*(\\!|\\copy|\\i|\\o|\\w|system\b|source\b)`)
	reDBIdentSafe      = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_-]{0,63}$`)
)

func (m *Manager) ExecSQL(serverID, dbName, query string) (string, int64, error) {
	query = strings.TrimSpace(query)
	if query == "" || len(query) > 16384 {
		return "", 0, errors.New("query must be 1..16384 bytes")
	}
	if reDangerousSQLMeta.MatchString(query) {
		return "", 0, errors.New("meta-commands (\\!, \\copy, \\i, system, source) are blocked for security")
	}
	var eng, host, admUser, pwEnc, deployMode, cid string
	var port int
	if err := m.st.DB.QueryRow(
		`SELECT engine, host, port, admin_user, admin_password_enc, deploy_mode, container_id FROM db_servers WHERE id=?`,
		serverID,
	).Scan(&eng, &host, &port, &admUser, &pwEnc, &deployMode, &cid); err != nil {
		return "", 0, fmt.Errorf("database server not found: %w", err)
	}
	if eng != "postgresql" && eng != "mysql" && eng != "mariadb" {
		return "", 0, fmt.Errorf("SQL console is not supported for %s", eng)
	}

	start := time.Now()
	if runtime.GOOS != "linux" || hostsys.ForceMock {
		return "id | name\n---+-----\n1  | mock-row\n(1 row)\n", time.Since(start).Milliseconds(), nil
	}
	if deployMode != "native" && deployMode != "external" && deployMode != "container" && cid == "" {
		return "", 0, errors.New("SQL console requires a container, native, or external instance")
	}

	pw, _ := m.st.Vault.Decrypt(pwEnc)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	var cmd *exec.Cmd
	dbName = strings.TrimSpace(dbName)
	execQuery := query
	switch eng {
	case "postgresql":
		execQuery = "SET statement_timeout = 15000;\n" + query
	case "mysql":
		execQuery = "SET SESSION max_execution_time = 15000;\n" + query
	}
	if deployMode == "native" || deployMode == "external" {
		ch := connectHost(host)
		pStr := strconv.Itoa(port)
		switch eng {
		case "postgresql":
			args := []string{"-h", ch, "-p", pStr, "-U", admUser}
			if dbName != "" {
				args = append(args, "-d", dbName)
			}
			cmd = exec.CommandContext(ctx, "psql", args...)
			cmd.Env = append(os.Environ(), "PGPASSWORD="+pw)
		case "mysql":
			args := []string{"-h", ch, "-P", pStr, "-u" + admUser}
			if dbName != "" {
				args = append(args, dbName)
			}
			cmd = exec.CommandContext(ctx, "mysql", args...)
			if pw != "" {
				cmd.Env = append(os.Environ(), "MYSQL_PWD="+pw)
			}
		case "mariadb":
			args := []string{"-h", ch, "-P", pStr, "-u" + admUser}
			if dbName != "" {
				args = append(args, dbName)
			}
			cmd = exec.CommandContext(ctx, "mariadb", args...)
			if pw != "" {
				cmd.Env = append(os.Environ(), "MYSQL_PWD="+pw)
			}
		}
	} else {
		cname := cid
		if cname == "" {
			cname = fmt.Sprintf("panel-%s-%d", eng, port)
		}
		switch eng {
		case "postgresql":
			args := []string{"exec", "-i", "-e", "PGPASSWORD=" + pw, cname, "psql", "-U", admUser}
			if dbName != "" {
				args = append(args, "-d", dbName)
			}
			cmd = exec.CommandContext(ctx, "docker", args...)
		case "mysql":
			args := []string{"exec", "-i", "-e", "MYSQL_PWD=" + pw, cname, "mysql", "-u" + admUser}
			if dbName != "" {
				args = append(args, dbName)
			}
			cmd = exec.CommandContext(ctx, "docker", args...)
		case "mariadb":
			args := []string{"exec", "-i", "-e", "MYSQL_PWD=" + pw, cname, "mariadb", "-u" + admUser}
			if dbName != "" {
				args = append(args, dbName)
			}
			cmd = exec.CommandContext(ctx, "docker", args...)
		}
	}
	cmd.Stdin = strings.NewReader(execQuery + "\n")
	out, err := cmd.CombinedOutput()
	if len(out) > 256*1024 {
		out = out[:256*1024]
	}
	return string(out), time.Since(start).Milliseconds(), err
}

func validateSQLitePath(rawPath string) (string, error) {
	p := strings.TrimSpace(rawPath)
	if p == "" || strings.Contains(p, "..") {
		return "", errors.New("invalid sqlite file path")
	}
	ext := strings.ToLower(filepath.Ext(p))
	if ext != ".db" && ext != ".sqlite" && ext != ".sqlite3" {
		return "", errors.New("file extension must be .db, .sqlite, or .sqlite3")
	}
	abs, err := filepath.Abs(p)
	if err != nil {
		return "", err
	}
	info, err := os.Stat(abs)
	if err != nil || !info.Mode().IsRegular() {
		return "", errors.New("sqlite file not found")
	}
	if info.Size() > 200*1024*1024 {
		return "", errors.New("sqlite file exceeds 200MB limit")
	}
	return abs, nil
}

func openSQLiteFile(absPath string, readOnly bool) (*sql.DB, error) {
	mode := "rw"
	if readOnly {
		mode = "ro"
	}
	slashPath := filepath.ToSlash(absPath)
	if !strings.HasPrefix(slashPath, "/") {
		slashPath = "/" + slashPath
	}
	u := url.URL{
		Scheme:   "file",
		Path:     slashPath,
		RawQuery: "mode=" + mode + "&_pragma=busy_timeout(3000)",
	}
	return sql.Open("sqlite", u.String())
}

func scanRowsToMaps(rows *sql.Rows, limit int) ([]string, []map[string]any, error) {
	cols, err := rows.Columns()
	if err != nil {
		return nil, nil, err
	}
	out := make([]map[string]any, 0)
	for rows.Next() {
		if len(out) >= limit {
			break
		}
		vals := make([]any, len(cols))
		ptrs := make([]any, len(cols))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			return cols, out, err
		}
		row := make(map[string]any, len(cols))
		for i, c := range cols {
			v := vals[i]
			if b, ok := v.([]byte); ok {
				row[c] = string(b)
			} else {
				row[c] = v
			}
		}
		out = append(out, row)
	}
	return cols, out, nil
}

func (m *Manager) SQLiteInspect(filePath, table string, limit int) (map[string]any, error) {
	abs, err := validateSQLitePath(filePath)
	if err != nil {
		return nil, err
	}
	if limit <= 0 {
		limit = 50
	}
	if limit > 200 {
		limit = 200
	}

	db, err := openSQLiteFile(abs, true)
	if err != nil {
		return nil, err
	}
	defer db.Close()

	rows, err := db.Query(`SELECT name FROM sqlite_master WHERE type='table' AND name NOT LIKE 'sqlite_%' ORDER BY name`)
	if err != nil {
		return nil, err
	}
	tables := make([]string, 0)
	tableSet := make(map[string]bool)
	for rows.Next() {
		var name string
		if rows.Scan(&name) == nil {
			tables = append(tables, name)
			tableSet[name] = true
		}
	}
	_ = rows.Close()

	res := map[string]any{
		"path":    abs,
		"tables":  tables,
		"columns": []string{},
		"rows":    []map[string]any{},
		"total":   0,
	}

	table = strings.TrimSpace(table)
	if table == "" && len(tables) > 0 {
		table = tables[0]
	}
	if table != "" {
		if !tableSet[table] {
			return nil, fmt.Errorf("table %q not found", table)
		}
		quoted := `"` + strings.ReplaceAll(table, `"`, `""`) + `"`
		var total int64
		_ = db.QueryRow(`SELECT COUNT(1) FROM ` + quoted).Scan(&total)
		qRows, err := db.Query(fmt.Sprintf(`SELECT * FROM %s LIMIT ?`, quoted), limit)
		if err != nil {
			return nil, err
		}
		cols, data, serr := scanRowsToMaps(qRows, limit)
		_ = qRows.Close()
		if serr != nil {
			return nil, serr
		}
		res["table"] = table
		res["total"] = total
		res["columns"] = cols
		res["rows"] = data
	}
	return res, nil
}

func (m *Manager) SQLiteQuery(filePath, query string, readOnly bool) (map[string]any, error) {
	abs, err := validateSQLitePath(filePath)
	if err != nil {
		return nil, err
	}
	query = strings.TrimSpace(query)
	if query == "" || len(query) > 16384 {
		return nil, errors.New("query must be 1..16384 bytes")
	}
	db, err := openSQLiteFile(abs, readOnly)
	if err != nil {
		return nil, err
	}
	defer db.Close()

	start := time.Now()
	upper := strings.ToUpper(query)
	isQuery := strings.HasPrefix(upper, "SELECT") ||
		strings.HasPrefix(upper, "PRAGMA") ||
		strings.HasPrefix(upper, "EXPLAIN") ||
		strings.HasPrefix(upper, "WITH")

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	if isQuery {
		qRows, err := db.QueryContext(ctx, query)
		if err != nil {
			return nil, err
		}
		cols, data, serr := scanRowsToMaps(qRows, 200)
		_ = qRows.Close()
		if serr != nil {
			return nil, serr
		}
		return map[string]any{
			"columns":     cols,
			"rows":        data,
			"row_count":   len(data),
			"duration_ms": time.Since(start).Milliseconds(),
		}, nil
	}

	if readOnly {
		return nil, errors.New("write statements are blocked in read-only mode")
	}
	execRes, err := db.ExecContext(ctx, query)
	if err != nil {
		return nil, err
	}
	aff, _ := execRes.RowsAffected()
	return map[string]any{
		"columns":       []string{},
		"rows":          []map[string]any{},
		"rows_affected": aff,
		"duration_ms":   time.Since(start).Milliseconds(),
	}, nil
}

// ValidateDBName validates a single database name before passing to CLI dump/import commands.
func ValidateDBName(name string) error {
	n := strings.TrimSpace(name)
	if !reDBIdentSafe.MatchString(n) {
		return fmt.Errorf("invalid database name: %q", name)
	}
	return nil
}

// DumpDatabase dumps a single PostgreSQL/MySQL/MariaDB database into a gzipped SQL file at outPath.
func (m *Manager) DumpDatabase(serverID, dbName, outPath string) error {
	dbName = strings.TrimSpace(dbName)
	if err := ValidateDBName(dbName); err != nil {
		return err
	}
	var eng, dm, host, admUser, pwEnc, cid string
	var port int
	if err := m.st.DB.QueryRow(`SELECT engine, deploy_mode, host, port, admin_user, admin_password_enc, container_id FROM db_servers WHERE id=?`, serverID).
		Scan(&eng, &dm, &host, &port, &admUser, &pwEnc, &cid); err != nil {
		return err
	}
	if eng != "postgresql" && eng != "mysql" && eng != "mariadb" {
		return fmt.Errorf("single-database SQL export is not supported for %s", eng)
	}
	if isMockDBMode() {
		f, err := os.Create(outPath)
		if err != nil {
			return err
		}
		gw := gzip.NewWriter(f)
		_, _ = fmt.Fprintf(gw, "-- mock dump for %s (%s)\nSELECT 1;\n", dbName, eng)
		_ = gw.Close()
		return f.Close()
	}
	pw, _ := m.st.Vault.Decrypt(pwEnc)
	var cmdStr string
	var cmdEnv []string
	if dm == "native" || dm == "external" {
		ch := connectHost(host)
		switch eng {
		case "postgresql":
			cmdEnv = append(cmdEnv, "PGPASSWORD="+pw)
			cmdStr = fmt.Sprintf("pg_dump -h %s -p %d -U %s -d %s | gzip > %s", shQuote(ch), port, shQuote(admUser), shQuote(dbName), shQuote(outPath))
		case "mysql":
			cmdEnv = append(cmdEnv, "MYSQL_PWD="+pw)
			cmdStr = fmt.Sprintf("mysqldump --single-transaction --quick -h %s -P %d -u%s %s | gzip > %s", shQuote(ch), port, shQuote(admUser), shQuote(dbName), shQuote(outPath))
		case "mariadb":
			cmdEnv = append(cmdEnv, "MYSQL_PWD="+pw)
			cmdStr = fmt.Sprintf("mariadb-dump --single-transaction --quick -h %s -P %d -u%s %s | gzip > %s", shQuote(ch), port, shQuote(admUser), shQuote(dbName), shQuote(outPath))
		}
	} else {
		cname := cid
		if cname == "" {
			cname = fmt.Sprintf("panel-%s-%d", eng, port)
		}
		switch eng {
		case "postgresql":
			cmdEnv = append(cmdEnv, "PGPASSWORD="+pw)
			cmdStr = fmt.Sprintf("docker exec -e PGPASSWORD %s pg_dump -U %s -d %s | gzip > %s", shQuote(cname), shQuote(admUser), shQuote(dbName), shQuote(outPath))
		case "mysql":
			cmdEnv = append(cmdEnv, "MYSQL_PWD="+pw)
			cmdStr = fmt.Sprintf("docker exec -e MYSQL_PWD %s mysqldump --single-transaction --quick -u%s %s | gzip > %s", shQuote(cname), shQuote(admUser), shQuote(dbName), shQuote(outPath))
		case "mariadb":
			cmdEnv = append(cmdEnv, "MYSQL_PWD="+pw)
			cmdStr = fmt.Sprintf("docker exec -e MYSQL_PWD %s mariadb-dump --single-transaction --quick -u%s %s | gzip > %s", shQuote(cname), shQuote(admUser), shQuote(dbName), shQuote(outPath))
		}
	}
	cmd := shellPipeCmd(cmdStr)
	if len(cmdEnv) > 0 {
		cmd.Env = append(os.Environ(), cmdEnv...)
	}
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("export %s/%s failed: %s (%w)", eng, dbName, strings.TrimSpace(string(out)), err)
	}
	return nil
}

// ImportDatabase imports a .sql or .sql.gz file into a single PostgreSQL/MySQL/MariaDB database.
func (m *Manager) ImportDatabase(serverID, dbName, filePath string, isGzip bool) error {
	dbName = strings.TrimSpace(dbName)
	if err := ValidateDBName(dbName); err != nil {
		return err
	}
	if _, err := os.Stat(filePath); err != nil {
		return err
	}
	var eng, dm, host, admUser, pwEnc, cid string
	var port int
	if err := m.st.DB.QueryRow(`SELECT engine, deploy_mode, host, port, admin_user, admin_password_enc, container_id FROM db_servers WHERE id=?`, serverID).
		Scan(&eng, &dm, &host, &port, &admUser, &pwEnc, &cid); err != nil {
		return err
	}
	if eng != "postgresql" && eng != "mysql" && eng != "mariadb" {
		return fmt.Errorf("SQL import is not supported for %s", eng)
	}
	if isMockDBMode() {
		return nil
	}
	f, err := os.Open(filePath)
	if err != nil {
		return err
	}
	defer f.Close()
	var reader io.Reader = f
	if isGzip {
		gr, gerr := gzip.NewReader(f)
		if gerr != nil {
			return fmt.Errorf("invalid gzip file: %w", gerr)
		}
		defer gr.Close()
		reader = gr
	}
	pw, _ := m.st.Vault.Decrypt(pwEnc)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	var cmd *exec.Cmd
	if dm == "native" || dm == "external" {
		ch := connectHost(host)
		pStr := strconv.Itoa(port)
		switch eng {
		case "postgresql":
			cmd = exec.CommandContext(ctx, "psql", "-v", "ON_ERROR_STOP=1", "-h", ch, "-p", pStr, "-U", admUser, "-d", dbName)
			cmd.Env = append(os.Environ(), "PGPASSWORD="+pw)
		case "mysql":
			cmd = exec.CommandContext(ctx, "mysql", "-h", ch, "-P", pStr, "-u"+admUser, dbName)
			if pw != "" {
				cmd.Env = append(os.Environ(), "MYSQL_PWD="+pw)
			}
		case "mariadb":
			cmd = exec.CommandContext(ctx, "mariadb", "-h", ch, "-P", pStr, "-u"+admUser, dbName)
			if pw != "" {
				cmd.Env = append(os.Environ(), "MYSQL_PWD="+pw)
			}
		}
	} else {
		cname := cid
		if cname == "" {
			cname = fmt.Sprintf("panel-%s-%d", eng, port)
		}
		switch eng {
		case "postgresql":
			cmd = exec.CommandContext(ctx, "docker", "exec", "-i", "-e", "PGPASSWORD="+pw, cname, "psql", "-v", "ON_ERROR_STOP=1", "-U", admUser, "-d", dbName)
		case "mysql":
			args := []string{"exec", "-i"}
			if pw != "" {
				args = append(args, "-e", "MYSQL_PWD="+pw)
			}
			args = append(args, cname, "mysql", "-u"+admUser, dbName)
			cmd = exec.CommandContext(ctx, "docker", args...)
		case "mariadb":
			args := []string{"exec", "-i"}
			if pw != "" {
				args = append(args, "-e", "MYSQL_PWD="+pw)
			}
			args = append(args, cname, "mariadb", "-u"+admUser, dbName)
			cmd = exec.CommandContext(ctx, "docker", args...)
		}
	}
	cmd.Stdin = reader
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("import %s/%s failed: %s (%w)", eng, dbName, strings.TrimSpace(string(out)), err)
	}
	return nil
}

func (m *Manager) runRedisArgs(serverID string, args ...string) (string, error) {
	var eng, dm, host, pwEnc, cid string
	var port int
	if err := m.st.DB.QueryRow(`SELECT engine, deploy_mode, host, port, admin_password_enc, container_id FROM db_servers WHERE id=?`, serverID).
		Scan(&eng, &dm, &host, &port, &pwEnc, &cid); err != nil {
		return "", err
	}
	if eng != "redis" {
		return "", fmt.Errorf("server is %s, not redis", eng)
	}
	pw, _ := m.st.Vault.Decrypt(pwEnc)
	var cmd *exec.Cmd
	if dm == "native" || dm == "external" {
		full := append([]string{"-h", connectHost(host), "-p", strconv.Itoa(port), "--no-auth-warning"}, args...)
		cmd = exec.Command("redis-cli", full...)
		if pw != "" {
			cmd.Env = append(os.Environ(), "REDISCLI_AUTH="+pw)
		}
	} else {
		cname := cid
		if cname == "" {
			cname = fmt.Sprintf("panel-redis-%d", port)
		}
		full := []string{"exec"}
		if pw != "" {
			full = append(full, "-e", "REDISCLI_AUTH="+pw)
		}
		full = append(full, cname, "redis-cli", "--no-auth-warning")
		full = append(full, args...)
		cmd = exec.Command("docker", full...)
	}
	out, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("redis command failed: %s (%w)", strings.TrimSpace(string(out)), err)
	}
	return strings.TrimRight(string(out), "\r\n"), nil
}

// RedisGetKey returns type, TTL, and formatted value for a Redis key.
func (m *Manager) RedisGetKey(serverID, key string) (map[string]any, error) {
	key = strings.TrimSpace(key)
	if key == "" || len(key) > 512 {
		return nil, errors.New("key must be 1..512 bytes")
	}
	if isMockDBMode() {
		return map[string]any{
			"key":   key,
			"type":  "string",
			"ttl":   int64(-1),
			"value": "mock-value-for-" + key,
		}, nil
	}
	kType, err := m.runRedisArgs(serverID, "TYPE", key)
	if err != nil {
		return nil, err
	}
	kType = strings.TrimSpace(kType)
	if kType == "none" {
		return nil, errors.New("key not found")
	}
	ttlStr, _ := m.runRedisArgs(serverID, "TTL", key)
	ttl, _ := strconv.ParseInt(strings.TrimSpace(ttlStr), 10, 64)
	var val string
	switch kType {
	case "string":
		val, err = m.runRedisArgs(serverID, "GET", key)
	case "hash":
		val, err = m.runRedisArgs(serverID, "HGETALL", key)
	case "list":
		val, err = m.runRedisArgs(serverID, "LRANGE", key, "0", "199")
	case "set":
		val, err = m.runRedisArgs(serverID, "SMEMBERS", key)
	case "zset":
		val, err = m.runRedisArgs(serverID, "ZRANGE", key, "0", "199", "WITHSCORES")
	default:
		val = "(type " + kType + " preview not supported)"
	}
	if err != nil {
		return nil, err
	}
	if len(val) > 256*1024 {
		val = val[:256*1024]
	}
	return map[string]any{
		"key":   key,
		"type":  kType,
		"ttl":   ttl,
		"value": val,
	}, nil
}

// RedisSetKey writes a string value to a Redis key and applies optional TTL (>0 seconds, -1 to persist).
func (m *Manager) RedisSetKey(serverID, key, value string, ttl int64) error {
	key = strings.TrimSpace(key)
	if key == "" || len(key) > 512 {
		return errors.New("key must be 1..512 bytes")
	}
	if isMockDBMode() {
		return nil
	}
	if _, err := m.runRedisArgs(serverID, "SET", key, value); err != nil {
		return err
	}
	return m.RedisExpireKey(serverID, key, ttl)
}

// RedisExpireKey updates a Redis key TTL (>0 sets EXPIRE, <=0 removes expiration via PERSIST).
func (m *Manager) RedisExpireKey(serverID, key string, ttl int64) error {
	key = strings.TrimSpace(key)
	if key == "" {
		return errors.New("key is required")
	}
	if isMockDBMode() {
		return nil
	}
	if ttl > 0 {
		_, err := m.runRedisArgs(serverID, "EXPIRE", key, strconv.FormatInt(ttl, 10))
		return err
	}
	if ttl == -1 {
		_, err := m.runRedisArgs(serverID, "PERSIST", key)
		return err
	}
	return nil
}

// RedisDeleteKey deletes a key from Redis.
func (m *Manager) RedisDeleteKey(serverID, key string) error {
	key = strings.TrimSpace(key)
	if key == "" {
		return errors.New("key is required")
	}
	if isMockDBMode() {
		return nil
	}
	_, err := m.runRedisArgs(serverID, "DEL", key)
	return err
}
