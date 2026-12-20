package api

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"panel/internal/agentcore/dbclient"
	"panel/internal/auth"
)

// ==================== DATABASES, BACKUPS & STORAGES ====================

func (s *Server) handleListDBServers(w http.ResponseWriter, r *http.Request) {
	list, err := s.dbm.ListServers(r.URL.Query().Get("engine"))
	if err != nil {
		auth.WriteJSON(w, 500, 50001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, list, "ok")
}

func (s *Server) handleInstallDBEngine(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Engine     string `json:"engine"`
		Version    string `json:"version"`
		DeployMode string `json:"deploy_mode"`
		BindAddr   string `json:"bind_addr"`
		Port       int    `json:"port"`
		External   bool   `json:"external"`
		Host       string `json:"host"`
		User       string `json:"admin_user"`
		Password   string `json:"password"`
		PurgeData  bool   `json:"purge_data"`
	}
	if err := decodeBody(r, &req); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	mode := strings.ToLower(strings.TrimSpace(req.DeployMode))
	if req.External {
		mode = "external"
	}
	if mode == "" {
		mode = "container"
	}
	if mode != "container" && mode != "native" && mode != "external" {
		auth.WriteJSON(w, 400, 40001, nil, "deploy_mode must be container, native, or external")
		return
	}
	if mode == "container" && req.PurgeData && !auth.RequireConfirm(w, r) {
		return
	}
	opts := dbclient.InstallOptions{
		Engine:     req.Engine,
		Version:    req.Version,
		DeployMode: mode,
		BindAddr:   req.BindAddr,
		Port:       req.Port,
		External:   mode == "external",
		Host:       req.Host,
		AdminUser:  req.User,
		Password:   req.Password,
		PurgeData:  mode == "container" && req.PurgeData,
	}
	if mode == "external" {
		srv, err := s.dbm.Install(opts, nil)
		if err != nil {
			auth.WriteJSON(w, 400, 40001, nil, err.Error())
			return
		}
		auth.WriteJSON(w, 200, 0, srv, "ok")
		return
	}
	taskType := "install_db"
	modeLabel := "容器"
	if mode == "native" {
		taskType = "install_db_native"
		modeLabel = "原生 systemd"
	}
	title := fmt.Sprintf("安装数据库 %s %s [%s] (:%d)", req.Engine, req.Version, modeLabel, req.Port)
	tsk := s.taskMgr.StartAsyncStreamContext("local", taskType, title, func(ctx context.Context, appendLog func(string)) error {
		srv, err := s.dbm.InstallContext(ctx, opts, appendLog)
		if err != nil {
			return err
		}
		appendLog(fmt.Sprintf("installed %s [%s] (%s:%d)\n", srv.Name, srv.DeployMode, srv.Host, srv.Port))
		return nil
	})
	auth.WriteJSON(w, 200, 0, tsk, "ok")
}

func (s *Server) handleDeleteDBServer(w http.ResponseWriter, r *http.Request) {
	if !auth.RequireConfirm(w, r) {
		return
	}
	removeVol := r.URL.Query().Get("remove_volume") == "1"
	_ = s.dbm.DeleteServer(r.PathValue("id"), removeVol)
	auth.WriteJSON(w, 200, 0, nil, "ok")
}

func (s *Server) handleDBRevealPassword(w http.ResponseWriter, r *http.Request) {
	pw, err := s.dbm.RevealPassword(r.PathValue("id"))
	if err != nil {
		auth.WriteJSON(w, 404, 40404, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, map[string]string{"password": pw}, "ok")
}

func (s *Server) handleDBListDatabases(w http.ResponseWriter, r *http.Request) {
	list, err := s.dbm.ListDatabases(r.PathValue("id"))
	if err != nil {
		auth.WriteJSON(w, 500, 50001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, list, "ok")
}

func (s *Server) handleDBCreateDatabase(w http.ResponseWriter, r *http.Request) {
	var req struct {
		DBName   string `json:"db_name"`
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := decodeBody(r, &req); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	item, err := s.dbm.CreateDatabase(r.PathValue("id"), req.DBName, req.Username, req.Password)
	if err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, item, "ok")
}

func (s *Server) handleDBDeleteDatabase(w http.ResponseWriter, r *http.Request) {
	if !auth.RequireConfirm(w, r) {
		return
	}
	if err := s.dbm.DeleteDatabase(r.PathValue("id"), r.PathValue("name")); err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, nil, "ok")
}

func (s *Server) handleDBRevealDatabasePassword(w http.ResponseWriter, r *http.Request) {
	if p, ok := auth.GetPrincipal(r); (ok && p.IsViewer()) || strings.EqualFold(r.Header.Get("X-Panel-Role"), "viewer") {
		auth.WriteJSON(w, http.StatusForbidden, 40304, nil, "read-only role does not permit viewing database passwords")
		return
	}
	serverID := r.PathValue("id")
	dbName := r.PathValue("name")
	pw, err := s.dbm.RevealDatabasePassword(serverID, dbName)
	if err != nil {
		auth.WriteJSON(w, 404, 40404, nil, err.Error())
		return
	}
	uid, uname := s.actor(r)
	s.st.WriteAudit(uid, uname, "security", "local", "databases", "db_reveal_password", serverID+"/"+dbName, s.authSvc.ClientIP(r), r.UserAgent(), 200, 0, "{}")
	auth.WriteJSON(w, 200, 0, map[string]string{"password": pw}, "ok")
}

func (s *Server) handleDBRedisInspect(w http.ResponseWriter, r *http.Request) {
	res, err := s.dbm.RedisInspect(r.PathValue("id"), r.URL.Query().Get("pattern"))
	if err != nil {
		auth.WriteJSON(w, 400, 40001, nil, err.Error())
		return
	}
	auth.WriteJSON(w, 200, 0, res, "ok")
}

