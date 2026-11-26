package main

import (
	"context"
	"embed"
	"errors"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"
)

//go:embed frontend
var frontendFS embed.FS

func main() {
	log.SetPrefix("[wannianli] ")
	dataDir := os.Getenv("WL_DATA_DIR")
	if dataDir == "" {
		dataDir = "./data"
	}
	port := os.Getenv("WL_PORT")
	if port == "" {
		port = "18791"
	}
	sock := os.Getenv("WL_SOCK")

	store := newStore(dataDir)

	subFS, err := fs.Sub(frontendFS, "frontend")
	if err != nil {
		log.Fatalf("static not embedded: %v", err)
	}
	fileServer := http.FileServer(http.FS(subFS))

	mux := http.NewServeMux()
	mux.HandleFunc("/api/", store.handleAPI)
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/" || strings.HasSuffix(r.URL.Path, ".html") {
			w.Header().Set("Cache-Control", "no-store")
		}
		fileServer.ServeHTTP(w, r)
	})

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()

	// 提醒检查：启动时跑一次，之后每分钟跑一次，收到退出信号时干净退出
	go func() {
		store.checkDue()
		t := time.NewTicker(time.Minute)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				store.checkDue()
			}
		}
	}()

	if sock != "" {
		// TCP 端口仅用于飞牛常驻存活检测，绝不暴露 /api/，避免局域网绕过飞牛网关访问
		healthMux := http.NewServeMux()
		healthMux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("ok"))
		})
		healthSrv := &http.Server{
			Handler:           healthMux,
			ReadHeaderTimeout: 5 * time.Second,
			ReadTimeout:       10 * time.Second,
			WriteTimeout:      10 * time.Second,
			IdleTimeout:       30 * time.Second,
		}
		go func() {
			ln, err := net.Listen("tcp", "0.0.0.0:"+port)
			if err != nil {
				log.Printf("WARNING: TCP 健康检查端口 %s 监听失败（可能被占），应用继续跑：%v", port, err)
				return
			}
			log.Printf("health check listening on http://0.0.0.0:%s", port)
			if err := healthSrv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
				log.Printf("WARNING: TCP 健康检查服务退出：%v", err)
			}
		}()

		usrv := &http.Server{
			Handler:           stripAppPrefix("/app/wannianli", mux),
			ReadHeaderTimeout: 10 * time.Second,
			ReadTimeout:       30 * time.Second,
			WriteTimeout:      60 * time.Second,
			IdleTimeout:       60 * time.Second,
		}
		_ = os.Remove(sock)
		ln, err := net.Listen("unix", sock)
		if err != nil {
			log.Fatalf("listen unix %s: %v", sock, err)
		}
		_ = os.Chmod(sock, 0660)
		log.Printf("listening on unix socket %s, data=%s", sock, dataDir)

		go func() {
			<-ctx.Done()
			log.Printf("shutting down...")
			shutCtx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
			defer cancel()
			_ = usrv.Shutdown(shutCtx)
			_ = healthSrv.Shutdown(shutCtx)
			_ = os.Remove(sock)
		}()

		if err := usrv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("serve unix: %v", err)
		}
		return
	}

	// 本地开发调试模式：仅绑定本机回环
	srv := &http.Server{
		Addr:              "127.0.0.1:" + port,
		Handler:           mux,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	go func() {
		<-ctx.Done()
		shutCtx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutCtx)
	}()
	log.Printf("listening on http://127.0.0.1:%s, data=%s", port, dataDir)
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatalf("serve: %v", err)
	}
}

// stripAppPrefix 剥掉飞牛网关前缀（与飞牛原生应用一致的做法）。
func stripAppPrefix(prefix string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, prefix) {
			if r.URL.Path == prefix {
				http.Redirect(w, r, prefix+"/", http.StatusFound)
				return
			}
			r.URL.Path = strings.TrimPrefix(r.URL.Path, prefix)
			if r.URL.Path == "" {
				r.URL.Path = "/"
			}
		}
		next.ServeHTTP(w, r)
	})
}
