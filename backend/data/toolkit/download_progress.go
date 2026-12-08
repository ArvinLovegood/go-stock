package toolkit

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// 通用带进度回调的 HTTP 下载工具，app 层使用。

// ProgressCallback 周期性回调（每 500ms 或下载完成时调用）。
// downloaded: 已下载字节数; total: 总字节数;
// percentage: 0-100; currentSpeed: 瞬时速度(bytes/s); avgSpeed: 平均速度(bytes/s)。
type ProgressCallback func(downloaded, total int64, percentage, currentSpeed, avgSpeed float64)

const progressEmitInterval = 500 * time.Millisecond

// progressReader 包装 io.ReadCloser，在读取过程中追踪进度并周期性调用回调。
type progressReader struct {
	reader        io.ReadCloser
	total         int64
	downloaded    int64
	callback      ProgressCallback
	startTime     time.Time
	lastEmitTime  time.Time
	lastEmitBytes int64
}

func newProgressReader(reader io.ReadCloser, total int64, cb ProgressCallback) *progressReader {
	now := time.Now()
	return &progressReader{
		reader:       reader,
		total:        total,
		callback:     cb,
		startTime:    now,
		lastEmitTime: now,
	}
}

func (pr *progressReader) Read(p []byte) (int, error) {
	n, err := pr.reader.Read(p)
	if n > 0 {
		pr.downloaded += int64(n)
	}

	now := time.Now()
	shouldEmit := now.Sub(pr.lastEmitTime) >= progressEmitInterval || err != nil
	if shouldEmit && pr.callback != nil {
		elapsed := now.Sub(pr.lastEmitTime).Seconds()
		currentSpeed := float64(0)
		if elapsed > 0 {
			currentSpeed = float64(pr.downloaded-pr.lastEmitBytes) / elapsed
		}
		avgElapsed := now.Sub(pr.startTime).Seconds()
		avgSpeed := float64(0)
		if avgElapsed > 0 {
			avgSpeed = float64(pr.downloaded) / avgElapsed
		}
		percentage := float64(0)
		if pr.total > 0 {
			percentage = float64(pr.downloaded) * 100 / float64(pr.total)
			if percentage > 100 {
				percentage = 100
			}
		}
		pr.callback(pr.downloaded, pr.total, percentage, currentSpeed, avgSpeed)
		pr.lastEmitTime = now
		pr.lastEmitBytes = pr.downloaded
	}

	return n, err
}

func (pr *progressReader) Close() error {
	return pr.reader.Close()
}

// DownloadWithProgress 从 url 下载到 tmpPath，每 500ms 调用 progressCB。
// totalSize 为预期大小（来自 GitHub API asset.Size），为 0 时用 Content-Length。
// 使用 net/http 直接请求（非 resty），避免 resty 重试干扰进度追踪。
func DownloadWithProgress(ctx context.Context, url string, tmpPath string, totalSize int64, progressCB ProgressCallback) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return fmt.Errorf("创建请求失败: %w", err)
	}
	req.Header.Set("User-Agent", "go-stock-updater")

	transport := &http.Transport{
		DialContext: (&net.Dialer{
			Timeout:   30 * time.Second,
			KeepAlive: 30 * time.Second,
		}).DialContext,
		MaxIdleConns:          5,
		MaxIdleConnsPerHost:   2,
		MaxConnsPerHost:       2,
		IdleConnTimeout:       120 * time.Second,
		TLSHandshakeTimeout:   15 * time.Second,
		ResponseHeaderTimeout: 60 * time.Second,
		ExpectContinueTimeout: 1 * time.Second,
		ForceAttemptHTTP2:     true,
		// 下载走 GitHub 镜像源（gh-proxy 等国内可达反代节点），保持直连，不使用配置的代理
		Proxy: nil,
	}
	client := &http.Client{Transport: transport}

	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("下载请求失败: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusPartialContent {
		return fmt.Errorf("下载失败, HTTP状态: %d", resp.StatusCode)
	}

	total := totalSize
	if total <= 0 {
		total = resp.ContentLength
	}

	out, err := os.Create(tmpPath)
	if err != nil {
		return fmt.Errorf("创建临时文件失败: %w", err)
	}
	defer out.Close()

	pr := newProgressReader(resp.Body, total, progressCB)
	_, err = io.Copy(out, pr)
	if err != nil {
		return fmt.Errorf("下载写入失败: %w", err)
	}

	// 发射最终进度事件确保用户看到 100%
	if progressCB != nil {
		avgElapsed := time.Since(pr.startTime).Seconds()
		avgSpeed := float64(0)
		if avgElapsed > 0 {
			avgSpeed = float64(pr.downloaded) / avgElapsed
		}
		percentage := float64(100)
		if total > 0 && pr.downloaded < total {
			percentage = float64(pr.downloaded) * 100 / float64(total)
		}
		progressCB(pr.downloaded, total, percentage, 0, avgSpeed)
	}

	return nil
}

// ErrChunkedUnsupported 所有下载源均不支持 Range 分片（预期情况，调用方回退单流即可）。
var ErrChunkedUnsupported = errors.New("下载源不支持 Range 分片下载")

const (
	// ChunkedMinSize 文件小于该值时直接走单流，分片开销不划算。
	ChunkedMinSize = 5 * 1024 * 1024
	chunkSize      = 4 * 1024 * 1024    // 单个分片大小（小粒度利于快源负载均衡）
	chunkedMaxChunks  = 32              // 分片数上限
	chunkedMaxWorkers = 8               // 并发 worker 上限
	chunkConnsPerSource = 2            // 每源并发连接数（多连接可叠加镜像带宽）
	chunkRetry        = 2               // 分片额外重试余量（超过源数+余量判定整体失败）
	probeTimeout      = 10 * time.Second
	probeAttempts     = 2               // Range 已确认但没测到速度时的重试次数（共用同一超时预算）
	probeBytes        = 1024 * 1024     // 探测/测速拉取字节数（无测速提示时）
	// probeSpeedRatio 探测阶段只剔除接近死亡的源：镜像测速是突发速度且波动极大，
	// 严格的比例筛选会导致快源被误杀（慢源突发额度可能恰好覆盖探测请求）
	probeSpeedRatio = 0.05
	// chunkDormantRatio 分片实测持续速度低于最快源该比例时，worker 休眠退出
	chunkDormantRatio = 0.25
	probeMinSpeed     = 64 * 1024 // 探测速度绝对下限
)

// chunkDeadlineFloor 分片超时下限（var 便于测试调整）。
// 镜像测速多为 2MB 突发速度，持续下载常会限速降速，超时的分片会被取消
// 换源重试、慢源 worker 休眠，避免个别慢源拖满全程。
var chunkDeadlineFloor = 6 * time.Second

// chunkStaggerStep 源排名每降一位的启动延迟（var 便于测试调整）。
// 让测速最快的源先建立连接、用真实分片校准实测速度，排名靠后的源延迟启动，
// 避免慢源在速度未校准前抢占分片、超时被取消造成重复下载浪费。
var chunkStaggerStep = 1500 * time.Millisecond

// DownloadSource 分片下载的一个候选源（同一文件的镜像地址）。
type DownloadSource struct {
	URL   string
	Proxy string  // 源标签，仅用于日志
	Speed float64 // 测速提示（bytes/s，如来自 RankProxies 的突发测速），>0 时跳过测速探测
}

// chunkedClient 分片下载共用的 HTTP 客户端：并发分片需要更高的单主机连接数。
func chunkedClient() *http.Client {
	maxConns := chunkedMaxWorkers + 4
	return &http.Client{Transport: &http.Transport{
		DialContext: (&net.Dialer{
			Timeout:   30 * time.Second,
			KeepAlive: 30 * time.Second,
		}).DialContext,
		MaxIdleConns:          maxConns,
		MaxIdleConnsPerHost:   maxConns,
		MaxConnsPerHost:       maxConns,
		IdleConnTimeout:       120 * time.Second,
		TLSHandshakeTimeout:   15 * time.Second,
		ResponseHeaderTimeout: 60 * time.Second,
		ExpectContinueTimeout: 1 * time.Second,
		ForceAttemptHTTP2:     true,
		// 下载走 GitHub 镜像源，保持直连，不使用配置的代理
		Proxy: nil,
	}}
}

// probeSource 探测源是否支持 Range 并获取速度。
//
// 返回 (文件总大小, 速度 bytes/s, 是否支持 Range)：
//   - 「是否支持 Range」只由 206 + 有效 Content-Range 决定，测速失败不再影响这个结论；
//   - speed<=0 表示「确认支持 Range，但这次没测出速度」，调用方应按未知速度保留该源，
//     而不是当作不支持剔除。
//
// 为什么要把两者解耦：镜像偶发空响应/瞬时断流时会读到 0 字节，旧实现据此判定
// 「不支持 Range」直接丢弃该源，导致更新器在所有镜像同时抽风时静默退化成单流
// （没有报错、没有提示，只是变慢）。这里加一次重试，仍测不到就按未知速度返回。
func probeSource(ctx context.Context, client *http.Client, src DownloadSource) (int64, float64, bool) {
	pctx, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()

	var total int64
	for attempt := 1; attempt <= probeAttempts; attempt++ {
		t, speed, ok := probeSourceOnce(pctx, client, src)
		if !ok {
			if total > 0 {
				// 前一次已确认支持 Range，这次失败只当测速失败，不下「不支持」的结论。
				return total, 0, true
			}
			return 0, 0, false
		}
		total = t
		if speed > 0 {
			return total, speed, true
		}
	}
	return total, 0, total > 0
}

// probeSourceOnce 单次探测：请求 bytes=0-(probeBytes-1)，统计实际接收字节数与耗时。
// 已有测速提示（Speed>0）时仅做 1 字节 Range 探测，速度直接采用提示值。
func probeSourceOnce(ctx context.Context, client *http.Client, src DownloadSource) (int64, float64, bool) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, src.URL, nil)
	if err != nil {
		return 0, 0, false
	}
	req.Header.Set("User-Agent", "go-stock-updater")
	if src.Speed > 0 {
		req.Header.Set("Range", "bytes=0-0")
	} else {
		req.Header.Set("Range", fmt.Sprintf("bytes=0-%d", probeBytes-1))
	}
	resp, err := client.Do(req)
	if err != nil {
		return 0, 0, false
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusPartialContent {
		return 0, 0, false
	}
	// Content-Range: bytes 0-x/12345
	cr := resp.Header.Get("Content-Range")
	total := int64(0)
	if idx := strings.LastIndex(cr, "/"); idx >= 0 {
		if v, err := strconv.ParseInt(cr[idx+1:], 10, 64); err == nil {
			total = v
		}
	}
	if total <= 0 {
		return 0, 0, false
	}
	if src.Speed > 0 {
		return total, src.Speed, true
	}
	start := time.Now()
	downloaded := int64(0)
	buf := make([]byte, 64*1024)
	for {
		n, err := resp.Body.Read(buf)
		downloaded += int64(n)
		if err != nil || downloaded >= probeBytes {
			break
		}
	}
	elapsed := time.Since(start).Seconds()
	if downloaded <= 0 || elapsed <= 0 {
		// Range 已确认（206 + total），只是没读到数据：返回未知速度，交给重试。
		return total, 0, true
	}
	return total, float64(downloaded) / elapsed, true
}

// counterReader 包装 io.Reader，读取字节数同时累加到全局进度与分片本地计数
// （分片失败/超时回退时，调用方从全局扣减本地计数，避免重复统计）。
type counterReader struct {
	r      io.Reader
	global *atomic.Int64
	local  atomic.Int64
}

func (c *counterReader) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	if n > 0 {
		c.local.Add(int64(n))
		c.global.Add(int64(n))
	}
	return n, err
}

// chunkDebug 分片下载调试日志钩子（nil 时关闭，测试用）。
var chunkDebug func(format string, args ...any)

// downloadOneChunk 从 src 下载 [start, end] 分片，用 WriteAt 写入 out 的对应偏移。
// 服务端必须返回 206（返回 200 说明不支持 Range，视为失败换源重试）。
// 返回本分片实际接收的字节数（用于失败时从全局进度扣减）与错误。
func downloadOneChunk(ctx context.Context, client *http.Client, src DownloadSource, start, end int64, out *os.File, global *atomic.Int64) (int64, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, src.URL, nil)
	if err != nil {
		return 0, err
	}
	req.Header.Set("User-Agent", "go-stock-updater")
	req.Header.Set("Range", fmt.Sprintf("bytes=%d-%d", start, end))
	resp, err := client.Do(req)
	if err != nil {
		return 0, err
	}
	// 无论成功失败都必须排空响应体（受 ctx 取消保护），否则半读的响应
	// 会污染持久连接，导致后续请求与对端互相等待而死锁
	defer func() {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 512*1024*1024))
		_ = resp.Body.Close()
	}()
	if resp.StatusCode != http.StatusPartialContent {
		return 0, fmt.Errorf("源 %s 分片请求返回 HTTP %d, 期望 206", src.Proxy, resp.StatusCode)
	}

	want := end - start + 1
	offset := start
	buf := make([]byte, 64*1024)
	// LimitReader 防止服务端响应超出请求范围，写入相邻分片的区域
	cr := &counterReader{r: io.LimitReader(resp.Body, want), global: global}
	for {
		n, err := cr.Read(buf)
		if n > 0 {
			if _, werr := out.WriteAt(buf[:n], offset); werr != nil {
				return cr.local.Load(), fmt.Errorf("分片写入失败: %w", werr)
			}
			offset += int64(n)
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			return cr.local.Load(), err
		}
	}
	if offset-start != want {
		return cr.local.Load(), fmt.Errorf("分片不完整: %d/%d 字节", offset-start, want)
	}
	return cr.local.Load(), nil
}

// speedTracker 跟踪各 worker 实测下载速度，用于动态分片超时与慢源休眠判定。
type speedTracker struct {
	mu           sync.Mutex
	speeds       []float64 // 各 worker 实测持续速度 bytes/s（休眠判定依据）
	fastest      float64   // 最快实测持续速度
	deadlineBase float64   // 测速提示（突发速度），仅用于初始超时估算，不参与休眠判定
}

func (t *speedTracker) update(idx int, speed float64) {
	if speed <= 0 {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	t.speeds[idx] = speed
	if speed > t.fastest {
		t.fastest = speed
	}
}

// setDeadlineBase 用测速提示设定初始超时基准（突发速度可能虚高，故只影响超时估算）。
func (t *speedTracker) setDeadlineBase(speed float64) {
	if speed <= 0 {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if speed > t.deadlineBase {
		t.deadlineBase = speed
	}
}

// fastestSnapshot 读取当前最快实测速度（调试用）。
func (t *speedTracker) fastestSnapshot() float64 {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.fastest
}

// qualifies 判断 worker 实测持续速度是否仍达到参考速度的 chunkDormantRatio 比例。
// 参考速度取「最快实测持续速度」与「测速提示」中的较大者：首次测量会把慢源
// 速度写入 fastest，若只看 fastest，慢源会以自身为基准通过判定。
func (t *speedTracker) qualifies(idx int) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	ref := t.fastest
	if t.deadlineBase > ref {
		ref = t.deadlineBase
	}
	if ref <= 0 || t.speeds[idx] <= 0 {
		return true
	}
	return t.speeds[idx] >= ref*chunkDormantRatio
}

// deadline 分片超时时限：3×按当前基准速度的理想耗时，下限 chunkDeadlineFloor。
// 基准速度取「最快实测持续速度」与「测速提示」中的较大者（都偏保守）。
func (t *speedTracker) deadline() time.Duration {
	t.mu.Lock()
	base := t.fastest
	if t.deadlineBase > base {
		base = t.deadlineBase
	}
	t.mu.Unlock()
	d := time.Duration(0)
	if base > 0 {
		d = time.Duration(3 * float64(chunkSize) / base * float64(time.Second))
	}
	if d < chunkDeadlineFloor {
		d = chunkDeadlineFloor
	}
	return d
}

// DownloadChunked 多源分片并行下载：并发探测各源的 Range 支持与速度，剔除明显
// 偏慢的源（避免慢源分片成为尾延迟瓶颈），文件按 chunkSize 均匀切片后放入全局
// 分片队列，每个源一个 worker 竞争领取——快源先空闲自然多承担分片（WriteAt 按
// 偏移写入同一临时文件）。失败分片回队列由其他源重试，重试超上限判定整体失败
// 返回错误，由调用方删除临时文件并回退单流下载（DownloadWithProgress）。
// totalSize 为预期大小（GitHub API asset.Size），为 0 时取探测到的最大值。
func DownloadChunked(ctx context.Context, sources []DownloadSource, tmpPath string, totalSize int64, progressCB ProgressCallback) error {
	// 按 URL 去重
	seen := map[string]bool{}
	var unique []DownloadSource
	for _, s := range sources {
		if s.URL != "" && !seen[s.URL] {
			seen[s.URL] = true
			unique = append(unique, s)
		}
	}
	if len(unique) == 0 {
		return errors.New("无可用下载源")
	}

	client := chunkedClient()

	// 并发探测 Range 支持 + 测速
	type probeResult struct {
		src   DownloadSource
		total int64
		speed float64
	}
	probes := make([]probeResult, len(unique))
	var wg sync.WaitGroup
	for i, s := range unique {
		wg.Add(1)
		go func(idx int, src DownloadSource) {
			defer wg.Done()
			total, speed, ok := probeSource(ctx, client, src)
			if ok {
				probes[idx] = probeResult{src, total, speed}
			}
		}(i, s)
	}
	wg.Wait()

	var candidates []probeResult
	maxProbed := int64(0)
	fastest := float64(0)
	for _, p := range probes {
		if p.total > maxProbed {
			maxProbed = p.total
		}
		if p.speed > fastest {
			fastest = p.speed
		}
		if p.total > 0 {
			candidates = append(candidates, p)
		}
	}
	if len(candidates) == 0 {
		return ErrChunkedUnsupported
	}
	if totalSize <= 0 {
		totalSize = maxProbed
	}
	if totalSize <= 0 {
		return errors.New("无法确定文件总大小")
	}

	// 濒死源过滤：仅剔除探测速度极低（接近死亡）的源，突发测速波动大，
	// 慢源的进一步淘汰交给分片实测速度驱动的休眠机制
	sort.SliceStable(candidates, func(i, j int) bool { return candidates[i].speed > candidates[j].speed })
	var supported []DownloadSource
	for _, p := range candidates {
		switch {
		case p.speed <= 0:
			// 支持 Range 但没测到速度：保留（排序后已在队尾），
			// 剔除会让并发退化成少量源甚至单流，而它分片测速后可能并不慢。
			supported = append(supported, p.src)
		case p.speed >= fastest*probeSpeedRatio && p.speed >= probeMinSpeed:
			supported = append(supported, p.src)
		}
	}
	if len(supported) == 0 {
		// 兜底：防御 speed 全为 0 的极端情况，保留第一个可用源
		supported = append(supported, candidates[0].src)
	}
	if chunkDebug != nil {
		for _, p := range candidates {
			chunkDebug("probe %s: total=%d speed=%.0f", p.src.Proxy, p.total, p.speed)
		}
		chunkDebug("supported=%d", len(supported))
	}

	// 分片数：按总大小均匀切分，保证每个分片至少 1 字节
	numChunks := int((totalSize + chunkSize - 1) / chunkSize)
	if numChunks < 2 {
		numChunks = 2
	}
	if numChunks > chunkedMaxChunks {
		numChunks = chunkedMaxChunks
	}
	if int64(numChunks) > totalSize {
		numChunks = int(totalSize)
	}

	out, err := os.OpenFile(tmpPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return fmt.Errorf("创建临时文件失败: %w", err)
	}
	defer out.Close()
	if err := out.Truncate(totalSize); err != nil {
		return fmt.Errorf("预分配文件失败: %w", err)
	}

	// 共享进度：所有分片累加同一原子计数器，由单一 goroutine 周期性回调
	var downloaded atomic.Int64
	startTime := time.Now()
	lastEmitTime := startTime
	lastEmitBytes := int64(0)
	emit := func(now time.Time) {
		if progressCB == nil {
			return
		}
		dl := downloaded.Load()
		elapsed := now.Sub(lastEmitTime).Seconds()
		currentSpeed := float64(0)
		if elapsed > 0 {
			currentSpeed = float64(dl-lastEmitBytes) / elapsed
		}
		avgElapsed := now.Sub(startTime).Seconds()
		avgSpeed := float64(0)
		if avgElapsed > 0 {
			avgSpeed = float64(dl) / avgElapsed
		}
		percentage := float64(0)
		if totalSize > 0 {
			percentage = float64(dl) * 100 / float64(totalSize)
			if percentage > 100 {
				percentage = 100
			}
		}
		progressCB(dl, totalSize, percentage, currentSpeed, avgSpeed)
		lastEmitTime = now
		lastEmitBytes = dl
	}

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	stopEmit := make(chan struct{})
	go func() {
		ticker := time.NewTicker(progressEmitInterval)
		defer ticker.Stop()
		for {
			select {
			case <-stopEmit:
				return
			case now := <-ticker.C:
				emit(now)
			}
		}
	}()

	// 全局分片队列：pending 存待下载分片，retries 存失败/超时重试分片。
	pending := make(chan int, numChunks)
	for i := 0; i < numChunks; i++ {
		pending <- i
	}
	retries := make(chan int, numChunks)

	var fatalErr error
	var errMu sync.Mutex
	attempts := sync.Map{} // chunk idx → *int32 真实失败次数
	numWorkers := len(supported) * chunkConnsPerSource
	if numWorkers > chunkedMaxWorkers {
		numWorkers = chunkedMaxWorkers
	}
	maxAttempts := numWorkers + chunkRetry

	// worker 速度跟踪：休眠判定全部以分片实测持续速度为准（探测/测速提示是
	// 突发速度，不能作为基准）；测速提示仅用于初始超时估算。
	// 每源开 chunkConnsPerSource 个连接（多连接可叠加镜像带宽），worker 从全局
	// 分片队列竞争领取，快源先空闲自然多拉分片，实现按实际速度负载均衡
	tracker := &speedTracker{speeds: make([]float64, numWorkers)}
	for _, p := range candidates {
		tracker.setDeadlineBase(p.speed)
	}
	timeouts := sync.Map{} // chunk idx → *int32 超时重排队次数

	// 预设存活 worker 数（启动前一次性写入，避免启动竞态导致误判"仅剩自己"）
	var activeWorkers atomic.Int64
	activeWorkers.Store(int64(numWorkers))
	for w := 0; w < numWorkers; w++ {
		wg.Add(1)
		go func(srcIdx int) {
			defer wg.Done()
			defer activeWorkers.Add(-1)
			// 错峰启动：源排名（按测速速度降序）每降一位延迟一个阶梯再开工
			if delay := time.Duration(srcIdx%len(supported)) * chunkStaggerStep; delay > 0 {
				if delay > 6*time.Second {
					delay = 6 * time.Second
				}
				select {
				case <-time.After(delay):
				case <-ctx.Done():
					return
				}
			}
			if ctx.Err() != nil {
				return
			}
			src := supported[srcIdx%len(supported)]
			for {
				var idx int
				select {
				case idx = <-retries: // 优先处理重试分片
				default:
					select {
					case idx = <-pending:
					default:
						return // 两个队列都空，当前 worker 收工
					}
				}
				if ctx.Err() != nil {
					return
				}
				// 均匀切分：start = idx*total/N，end = (idx+1)*total/N - 1，每个分片非空
				start := int64(idx) * totalSize / int64(numChunks)
				end := int64(idx+1)*totalSize/int64(numChunks) - 1

				// 分片级超时：超过按当前最快实测速度估算的时限（3×理想耗时）则取消
				// 本次请求回队列换源重试；仅剩自己一个 worker 时放宽为 5×，防止响应
				// 异常时永久挂起；同一分片超时重排队满 2 次后不再设超时，避免所有源
				// 都偏慢时无限取消循环
				tAny, _ := timeouts.LoadOrStore(idx, new(int32))
				armTimer := atomic.LoadInt32(tAny.(*int32)) < 2
				chunkStart := time.Now()
				cctx, ccancel := context.WithCancel(ctx)
				var timer *time.Timer
				if armTimer {
					d := tracker.deadline()
					if activeWorkers.Load() <= 1 {
						d *= 5
					}
					timer = time.AfterFunc(d, ccancel)
				}
				if chunkDebug != nil {
					chunkDebug("worker[%s] chunk %d start (%d-%d)", src.Proxy, idx, start, end)
				}
				received, err := downloadOneChunk(cctx, client, src, start, end, out, &downloaded)
				if timer != nil {
					timer.Stop()
				}
				ccancel()
				if chunkDebug != nil {
					chunkDebug("worker[%s] chunk %d finished: received=%d elapsed=%s err=%v fastest=%.0f measured=%.0f",
						src.Proxy, idx, received, time.Since(chunkStart).Round(time.Millisecond), err,
						tracker.fastestSnapshot(), float64(received)/time.Since(chunkStart).Seconds())
				}

				if err == nil {
					tracker.update(srcIdx, float64(end-start+1)/time.Since(chunkStart).Seconds())
					continue
				}
				// 未完成分片的已计字节数从全局进度扣减（该分片将整体重下）
				downloaded.Add(-received)
				if ctx.Err() != nil {
					return
				}
				if cctx.Err() != nil {
					// 分片超时被取消：记录实测速度，慢源休眠退出（不计入失败上限）。
					// 若自己是最后一个存活 worker（5×长超时仍失败），计入失败上限，
					// 避免同一分片无限重排队
					tracker.update(srcIdx, float64(received)/time.Since(chunkStart).Seconds())
					atomic.AddInt32(tAny.(*int32), 1)
					if activeWorkers.Load() > 1 {
						retries <- idx
						if !tracker.qualifies(srcIdx) {
							return
						}
						continue
					}
					pAny, _ := attempts.LoadOrStore(idx, new(int32))
					n := atomic.AddInt32(pAny.(*int32), 1)
					if int(n) > maxAttempts {
						errMu.Lock()
						if fatalErr == nil {
							fatalErr = fmt.Errorf("分片 %d (bytes=%d-%d) 反复超时失败: %w", idx, start, end, err)
							cancel()
						}
						errMu.Unlock()
						return
					}
					retries <- idx
					continue
				}
				// 真实下载失败：计入失败上限，超限判定整体失败（调用方回退单流）
				pAny, _ := attempts.LoadOrStore(idx, new(int32))
				n := atomic.AddInt32(pAny.(*int32), 1)
				if int(n) > maxAttempts {
					errMu.Lock()
					if fatalErr == nil {
						fatalErr = fmt.Errorf("分片 %d (bytes=%d-%d) 多源重试均失败: %w", idx, start, end, err)
						cancel()
					}
					errMu.Unlock()
					return
				}
				retries <- idx
			}
		}(w)
	}
	wg.Wait()
	close(stopEmit)

	if fatalErr != nil {
		return fatalErr
	}

	// 完整性校验：实际写入字节数与文件大小必须等于预期总大小
	if downloaded.Load() != totalSize {
		return fmt.Errorf("分片下载字节数不符: %d/%d", downloaded.Load(), totalSize)
	}
	if fi, statErr := out.Stat(); statErr != nil || fi.Size() != totalSize {
		return fmt.Errorf("分片下载文件大小不符: %d/%d", fiSize(fi), totalSize)
	}

	emit(time.Now())
	return nil
}

func fiSize(fi os.FileInfo) int64 {
	if fi == nil {
		return -1
	}
	return fi.Size()
}
