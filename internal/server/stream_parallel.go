package server

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

// 并行分块代理（v0.1.33）。
//
// 背景：高峰期实测单条连接只有约 0.9–1.6MB/s，而 1080p 剧集（视频 8076kbps + 音频 192kbps）
// 需要约 1.03MB/s，供给刚好卡在需求之下，所以「看一看就卡」。块大小已证明与速度无关
// （2.9MB 与 4.9MB 的块都是 0.92MB/s），唯一还能提的只有把多条连接的带宽聚合起来。
//
// 做法：同一响应内并发拉取相邻的若干块（各自独立连接 + 封闭 Range），按位置顺序写给播放器；
// 首块仍然流式转发以保证起播延迟。是否真的能提速取决于夸克的限速是「按连接」还是「按账号/IP」——
// 若是前者可近似线性提升，若是后者则无效（甚至略慢），所以做成可开关便于实测对比。
//
// 并发深度由环境变量 QSTRM_STREAM_PARALLEL 控制（1–4）。默认 1，即原有顺序分块、行为完全不变；
// 设为 2 及以上才启用并行分块——因为是否真能提速取决于夸克限速是「按连接」还是「按账号/IP」，
// 必须实测对比，默认不开启以免对现有播放产生回归。

var (
	streamParallel             = envInt("QSTRM_STREAM_PARALLEL", 1, 1, 4)
	chunkParallelMaxSize int64 = 8 << 20 // 并行时单块上限，控制内存占用（深度 × 单块）
)

func envInt(name string, def, min, max int) int {
	if v := strings.TrimSpace(os.Getenv(name)); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n >= min && n <= max {
			return n
		}
		log.Printf("环境变量 %s=%q 无效（应为 %d-%d），改用默认值 %d", name, v, min, max, def)
	}
	return def
}

// clampParallelSize 把并行模式下的块大小夹在 [下限, min(8MB, 全局上限)] 内。
func clampParallelSize(size int64) int64 {
	max := chunkParallelMaxSize
	if max > streamChunkSize {
		max = streamChunkSize
	}
	if max <= 0 {
		max = 1
	}
	min := chunkMinSize
	if min > max {
		min = max
	}
	if size < min {
		return min
	}
	if size > max {
		return max
	}
	return size
}

type chunkJob struct {
	pos     int64
	data    []byte
	err     error
	elapsed time.Duration
	done    chan struct{}
}

func (s *Server) startChunkJob(ctx context.Context, fid string, link linkEntry, pos, end, size int64) *chunkJob {
	job := &chunkJob{pos: pos, done: make(chan struct{})}
	go func() {
		defer close(job.done)
		job.data, job.elapsed, job.err = s.fetchChunkFull(ctx, fid, link, pos, end, size)
	}()
	return job
}

// fetchChunkFull 把 [pos, pos+size-1]（不超过 end）整块下载到内存；中途断流或被慢连接检测掐掉时，
// 从已下载位置换新连接续传（与顺序分块相同的语义），返回已拿到的字节。
func (s *Server) fetchChunkFull(ctx context.Context, fid string, link linkEntry, pos, end, size int64) ([]byte, time.Duration, error) {
	target := pos + size - 1
	if target > end {
		target = end
	}
	need := target - pos + 1
	if need <= 0 {
		return nil, 0, nil
	}
	buf := make([]byte, 0, need)
	cur := pos
	stalls := 0
	t0 := time.Now()
	tmp := make([]byte, 64*1024)
	for cur <= target {
		remain := target - cur + 1
		resp, l, cancel, err := s.openChunkCancelable(ctx, fid, link, cur, target, remain)
		if err != nil {
			cancel()
			return buf, time.Since(t0), err
		}
		link = l
		if resp.StatusCode != http.StatusPartialContent {
			st := resp.StatusCode
			resp.Body.Close()
			cancel()
			return buf, time.Since(t0), fmt.Errorf("夸克 CDN 返回异常状态 %d", st)
		}
		watch := startChunkWatch(cancel)
		var got int64
		var rerr error
		for got < remain {
			n, err := resp.Body.Read(tmp)
			if n > 0 {
				buf = append(buf, tmp[:n]...)
				got += int64(n)
				watch.add(int64(n))
			}
			if err != nil {
				rerr = err
				break
			}
		}
		aborted := watch.aborted()
		watch.close()
		resp.Body.Close()
		cancel()
		cur += got
		if cur > target {
			break
		}
		if got > 0 {
			stalls = 0
		} else {
			stalls++
			if stalls > 6 {
				return buf, time.Since(t0), fmt.Errorf("分块下载连续无进展: %v", rerr)
			}
			if err := sleepCtx(ctx, chunkRetryDelay(stalls)); err != nil {
				return buf, time.Since(t0), err
			}
		}
		if aborted {
			log.Printf("并行分块慢连接中断 fid=%s pos=%d 已下载=%d/%d", fid, pos, cur-pos, need)
		}
	}
	return buf, time.Since(t0), nil
}

func (s *Server) proxyChunkedParallel(w http.ResponseWriter, r *http.Request, fid, name string, link linkEntry, rg rangeSpec) {
	ctx := r.Context()
	start := int64(0)
	if rg.hasRange {
		start = rg.start
	}
	total, link, err := s.probeTotal(ctx, fid, link, start)
	if err != nil {
		log.Printf("代理拉流失败 fid=%s start=%d: %v", fid, start, err)
		code, msg := quarkErr(err)
		http.Error(w, msg, code)
		return
	}
	if start >= total {
		w.Header().Set("Content-Range", fmt.Sprintf("bytes */%d", total))
		w.WriteHeader(http.StatusRequestedRangeNotSatisfiable)
		return
	}
	end := total - 1
	if rg.hasRange && rg.end >= 0 && rg.end < end {
		end = rg.end
	}

	// 首块仍流式转发，保证起播延迟（不整块缓冲）。
	firstSize := clampParallelSize(initialChunkSize())
	cur, _, chunkCancel, err := s.openChunkCancelable(ctx, fid, link, start, end, firstSize)
	if err != nil {
		chunkCancel()
		log.Printf("代理拉流失败 fid=%s start=%d: %v", fid, start, err)
		code, msg := quarkErr(err)
		http.Error(w, msg, code)
		return
	}
	if cur.StatusCode != http.StatusPartialContent {
		st := cur.StatusCode
		cur.Body.Close()
		chunkCancel()
		log.Printf("代理拉流失败 fid=%s start=%d: 夸克 CDN 返回异常状态 %d", fid, start, st)
		if st == http.StatusRequestedRangeNotSatisfiable {
			w.Header().Set("Content-Range", fmt.Sprintf("bytes */%d", total))
			w.WriteHeader(st)
			return
		}
		http.Error(w, fmt.Sprintf("夸克 CDN 返回异常状态 %d", st), http.StatusBadGateway)
		return
	}

	if ct := cur.Header.Get("Content-Type"); ct != "" {
		w.Header().Set("Content-Type", ct)
	} else {
		w.Header().Set("Content-Type", mimeByExt(name))
	}
	if et := cur.Header.Get("ETag"); et != "" {
		w.Header().Set("ETag", et)
	}
	if lm := cur.Header.Get("Last-Modified"); lm != "" {
		w.Header().Set("Last-Modified", lm)
	}
	w.Header().Set("Accept-Ranges", "bytes")
	w.Header().Set("Content-Length", strconv.FormatInt(end-start+1, 10))
	w.Header().Set("Cache-Control", "no-store")
	status := http.StatusOK
	if rg.hasRange {
		status = http.StatusPartialContent
		w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", start, end, total))
	}
	w.WriteHeader(status)
	sess := s.beginPlay(r, fid, name, "服务端代理", status, start, total, false)

	need := end - start + 1
	if need > firstSize {
		need = firstSize
	}
	watch := startChunkWatch(chunkCancel)
	t0 := time.Now()
	written, clientGone, _ := copyToClientWatch(w, cur.Body, need, watch.add)
	elapsed := time.Since(t0)
	aborted := watch.aborted()
	watch.close()
	cur.Body.Close()
	chunkCancel()
	if written > 0 {
		s.playProgress(sess, start, written)
	}
	if shouldLogChunk(written, elapsed, aborted) {
		logChunk(fid, start, written, elapsed, need, aborted, "首块")
	}
	pos := start + written
	if pos > end || clientGone || ctx.Err() != nil {
		return
	}

	// 其余块：并发拉取（深度 streamParallel），按位置顺序写给播放器。
	pctx, pcancel := context.WithCancel(ctx)
	defer pcancel()
	jobs := make(chan *chunkJob, streamParallel)
	var sizeHint int64 = clampParallelSize(chunkMinSize)
	go func() {
		defer close(jobs)
		p := pos
		for p <= end {
			size := clampParallelSize(atomic.LoadInt64(&sizeHint))
			if p+size-1 > end {
				size = end - p + 1
			}
			job := s.startChunkJob(pctx, fid, link, p, end, size)
			select {
			case jobs <- job:
			case <-pctx.Done():
				return
			}
			p += size
		}
	}()

	for job := range jobs {
		select {
		case <-job.done:
		case <-pctx.Done():
			return
		}
		if len(job.data) > 0 {
			n, werr := w.Write(job.data)
			if n > 0 {
				s.playProgress(sess, job.pos, int64(n))
			}
			if werr != nil {
				log.Printf("代理拉流中断 fid=%s pos=%d: 客户端写入失败: %v", fid, job.pos, werr)
				return
			}
			if n < len(job.data) {
				log.Printf("代理拉流中断 fid=%s pos=%d: 短写 %d/%d", fid, job.pos, n, len(job.data))
				return
			}
		}
		if shouldLogChunk(int64(len(job.data)), job.elapsed, false) {
			logChunk(fid, job.pos, int64(len(job.data)), job.elapsed, int64(len(job.data)), false, "并行")
		}
		if job.err != nil {
			log.Printf("代理拉流中断 fid=%s pos=%d: %v", fid, job.pos, job.err)
			return
		}
		if job.elapsed > 0 && len(job.data) > 0 {
			speed := float64(len(job.data)) / job.elapsed.Seconds()
			atomic.StoreInt64(&sizeHint, int64(speed*chunkTargetSecs))
		}
		if ctx.Err() != nil {
			return
		}
	}
}

// logChunk 统一输出每块日志，便于高峰期实测对比（顺序/并行）。
func logChunk(fid string, pos, written int64, elapsed time.Duration, planned int64, aborted bool, tag string) {
	speed := float64(0)
	if elapsed > 0 {
		speed = float64(written) / elapsed.Seconds() / (1 << 20)
	}
	log.Printf("分块代理[%s] fid=%s pos=%d 本块=%d 用时=%s 速度=%.2fMB/s 计划块=%d 慢连接中断=%v",
		tag, fid, pos, written, elapsed.Round(time.Millisecond), speed, planned, aborted)
}
