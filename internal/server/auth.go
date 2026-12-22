package server

import "net/http"

// handleStatus 返回服务状态。本服务按自用/局域网场景设计，不设登录密码。
func (s *Server) handleStatus(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "version": s.opt.Version})
}
