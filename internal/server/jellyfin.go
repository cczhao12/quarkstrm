package server

import (
	"context"
	"io"
	"log"
	"net/http"
	"strings"
	"time"
)

// notifyJellyfin 在刮削任务全部结束后通知 Jellyfin 刷新媒体库（POST /Library/Refresh）。
// 未开启开关或未配置地址/Key 时静默跳过；失败只记日志，不影响刮削结果与任务状态。
func (s *Server) notifyJellyfin() {
	cfg := s.st.Config()
	if !cfg.JellyfinNotify {
		return
	}
	base := strings.TrimRight(strings.TrimSpace(cfg.JellyfinURL), "/")
	key := strings.TrimSpace(cfg.JellyfinAPIKey)
	if base == "" || key == "" {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+"/Library/Refresh", nil)
	if err != nil {
		log.Printf("通知 Jellyfin 扫盘失败: %v", err)
		return
	}
	req.Header.Set("X-Emby-Token", key)
	req.Header.Set("Authorization", `MediaBrowser Token="`+key+`"`)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		log.Printf("通知 Jellyfin 扫盘失败: %v", err)
		return
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	if resp.StatusCode/100 != 2 {
		log.Printf("通知 Jellyfin 扫盘失败: HTTP %d", resp.StatusCode)
		return
	}
	log.Printf("已通知 Jellyfin 刷新媒体库")
}
