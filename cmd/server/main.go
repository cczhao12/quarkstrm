package main

import (
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/cczhao12/quarkstrm/internal/server"
)

// version 可在编译时通过 -ldflags "-X main.version=x.y.z" 覆盖。
var version = "0.1.0"

func envStr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func envInt(key string, def int) int {
	if v := os.Getenv(key); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return def
}

func main() {
	port := flag.Int("port", envInt("QSTRM_PORT", 28090), "HTTP 监听端口")
	dataDir := flag.String("data", envStr("QSTRM_DATA", "data"), "数据目录（配置、密钥、记录）")
	strmDir := flag.String("strm", envStr("QSTRM_STRM_DIR", "strm"), "STRM 文件输出目录")
	flag.Parse()

	absData, err := filepath.Abs(*dataDir)
	if err != nil {
		log.Fatalf("解析数据目录失败: %v", err)
	}
	absStrm, err := filepath.Abs(*strmDir)
	if err != nil {
		log.Fatalf("解析 STRM 目录失败: %v", err)
	}

	srv, err := server.New(server.Options{
		DataDir: absData,
		StrmDir: absStrm,
		Version: version,
	})
	if err != nil {
		log.Fatalf("启动失败: %v", err)
	}

	addr := fmt.Sprintf(":%d", *port)
	log.Printf("QuarkStrm v%s 已启动", version)
	log.Printf("  管理界面: http://localhost:%d", *port)
	log.Printf("  数据目录: %s", absData)
	log.Printf("  STRM 目录: %s", absStrm)

	httpSrv := &http.Server{
		Addr:              addr,
		Handler:           srv,
		ReadHeaderTimeout: 15 * time.Second,
		IdleTimeout:       120 * time.Second,
	}
	if err := httpSrv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatalf("监听失败: %v", err)
	}
}
