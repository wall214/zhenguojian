package core

import (
	"context"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"
)

// 黄果AI（huangguoai.com）的可用地址由站点发布页 publish.js 公布：一批「字母前缀 + 尾巴域名」
// 组成的镜像，外加两条 CloudFront 高速线路。
// 站点会整体更换尾巴域名（2026-12-21：*.ediayikma.cc / *.agdkczeyx.cc / *.kovhqpvfbfi.cc 陆续失效，
// 当前发布页公布的是 *.haogbbbwrsa.cc / *.ptbfjrhdzn.cc），所以这里运行时会抓一次发布页并缓存，
// 自动把新尾巴补进候选镜像，避免每次换域名都得重新发版。

const (
	huangguoAIMirrorRefreshInterval = 30 * time.Minute
	huangguoAIMirrorRetryInterval   = 5 * time.Minute
	huangguoAIMirrorFetchTimeout    = 4 * time.Second
	huangguoAIMirrorMaxTails        = 3
	huangguoAIMirrorMaxPrefixes     = 2
)

// 静态种子：2026-12-21 发布页公布的内容。发布页抓不到时至少还能走这些。
var (
	huangguoAIMirrorSeedTails    = []string{"haogbbbwrsa.cc", "ptbfjrhdzn.cc"}
	huangguoAIMirrorSeedPrefixes = []string{"thu", "pku", "fdu"}
	huangguoAIHighSpeedSeed      = []string{"https://d2f1636icqru0f.cloudfront.net", "https://d2prlw64zv3q3a.cloudfront.net"}
	huangguoAILegacyMirrorTails  = []string{"kovhqpvfbfi.cc", "ediayikma.cc", "agdkczeyx.cc"}
	huangguoAIPublishPages       = []string{
		"https://huangguo88.pages.dev/publish.js",
		"https://huang-guo.pages.dev/publish.js",
		"https://huangguoai.pages.dev/publish.js",
	}

	rePublishQuoted = regexp.MustCompile(`['"]([^'"]+)['"]`)
	rePublishPrefix = regexp.MustCompile(`^[a-z][a-z0-9]{1,8}$`)
	rePublishTail   = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*(\.[a-z0-9-]+)+$`)
)

type huangguoAIMirrorSnapshot struct {
	tails     []string
	prefixes  []string
	highSpeed []string
	fetchedAt time.Time
}

var huangguoAIMirrorCache struct {
	sync.Mutex
	snapshot   huangguoAIMirrorSnapshot
	lastTry    time.Time
	refreshing bool
}

// huangguoAIMirrorSeeds 静态镜像候选：永久域名 + 两条 CloudFront 高速线路 + 发布页里的前缀×尾巴。
func huangguoAIMirrorSeeds() []string {
	out := []string{"https://huangguoai.com"}
	out = append(out, huangguoAIHighSpeedSeed...)
	for _, tail := range huangguoAIMirrorSeedTails {
		for _, prefix := range huangguoAIMirrorSeedPrefixes {
			out = append(out, "https://"+prefix+"."+tail)
		}
	}
	return out
}

// huangguoAIMirrorExtraBases 返回运行时从发布页发现、且不在静态种子里的镜像。
func huangguoAIMirrorExtraBases() []string {
	huangguoAIMirrorCache.Lock()
	snapshot := huangguoAIMirrorCache.snapshot
	huangguoAIMirrorCache.Unlock()
	if len(snapshot.tails) == 0 && len(snapshot.highSpeed) == 0 {
		return nil
	}
	seen := map[string]bool{}
	for _, base := range huangguoAIMirrorSeeds() {
		seen[strings.ToLower(base)] = true
	}
	var out []string
	add := func(base string) {
		base = strings.TrimRight(base, "/")
		if base == "" || seen[strings.ToLower(base)] {
			return
		}
		seen[strings.ToLower(base)] = true
		out = append(out, base)
	}
	prefixes := snapshot.prefixes
	if len(prefixes) == 0 {
		prefixes = huangguoAIMirrorSeedPrefixes
	}
	if len(prefixes) > huangguoAIMirrorMaxPrefixes {
		prefixes = prefixes[:huangguoAIMirrorMaxPrefixes]
	}
	for _, high := range snapshot.highSpeed {
		add(high)
	}
	for _, tail := range snapshot.tails {
		for _, prefix := range prefixes {
			add("https://" + prefix + "." + tail)
		}
	}
	return out
}

// huangguoAIPrimaryMirrorTail 给 generatedHuangguoAIMirrors 用的当前尾巴。
func huangguoAIPrimaryMirrorTail() string {
	huangguoAIMirrorCache.Lock()
	tails := huangguoAIMirrorCache.snapshot.tails
	huangguoAIMirrorCache.Unlock()
	if len(tails) > 0 {
		return tails[0]
	}
	return huangguoAIMirrorSeedTails[0]
}

// isHuangguoAIHost 判断主机名是否属于黄果AI（永久域名、新旧镜像尾巴、CloudFront 高速线路）。
func isHuangguoAIHost(host string) bool {
	host = strings.ToLower(strings.TrimSuffix(strings.TrimSpace(host), "."))
	if host == "" {
		return false
	}
	if host == "huangguoai.com" || strings.HasSuffix(host, ".huangguoai.com") || host == "huangguoai.ai" {
		return true
	}
	for _, high := range huangguoAIHighSpeedSeed {
		if parsed, err := url.Parse(high); err == nil && strings.EqualFold(parsed.Hostname(), host) {
			return true
		}
	}
	staticTails := append(append([]string{}, huangguoAIMirrorSeedTails...), huangguoAILegacyMirrorTails...)
	for _, tail := range staticTails {
		if host == tail || strings.HasSuffix(host, "."+tail) {
			return true
		}
	}
	huangguoAIMirrorCache.Lock()
	discovered := append([]string{}, huangguoAIMirrorCache.snapshot.tails...)
	discoveredHigh := append([]string{}, huangguoAIMirrorCache.snapshot.highSpeed...)
	huangguoAIMirrorCache.Unlock()
	for _, tail := range discovered {
		if host == tail || strings.HasSuffix(host, "."+tail) {
			return true
		}
	}
	for _, high := range discoveredHigh {
		if parsed, err := url.Parse(high); err == nil && strings.EqualFold(parsed.Hostname(), host) {
			return true
		}
	}
	return false
}

// publishJSArray 取出 publish.js 里 `name = [ ... ]` 方括号内的原文。
func publishJSArray(source, name string) (string, bool) {
	re := regexp.MustCompile(`(?s)\b` + regexp.QuoteMeta(name) + `\s*=\s*\[`)
	loc := re.FindStringIndex(source)
	if loc == nil {
		return "", false
	}
	rest := source[loc[1]:]
	end := strings.Index(rest, "]")
	if end < 0 {
		return "", false
	}
	return rest[:end], true
}

// parseHuangguoAIPublishJS 从发布页脚本里解析出尾巴域名、字母前缀与高速线路。
// 例：var subdomains = ['thu', // 清华大学 ...];  var urls=['haogbbbwrsa.cc/', ...];
//
//	var highSpeedUrls = ['https://d2f1636icqru0f.cloudfront.net/', ...];
func parseHuangguoAIPublishJS(source string) huangguoAIMirrorSnapshot {
	var snapshot huangguoAIMirrorSnapshot
	if block, ok := publishJSArray(source, "subdomains"); ok {
		// subdomains 数组每行带 // 中文注释，先剥掉行注释再取字符串。
		cleaned := regexp.MustCompile(`(?m)//[^\n]*`).ReplaceAllString(block, "")
		for _, item := range rePublishQuoted.FindAllStringSubmatch(cleaned, -1) {
			prefix := strings.ToLower(strings.TrimSpace(item[1]))
			if rePublishPrefix.MatchString(prefix) && len(snapshot.prefixes) < 8 {
				snapshot.prefixes = append(snapshot.prefixes, prefix)
			}
		}
	}
	if block, ok := publishJSArray(source, "urls"); ok {
		for _, item := range rePublishQuoted.FindAllStringSubmatch(block, -1) {
			tail := strings.ToLower(strings.Trim(strings.TrimSpace(item[1]), "/"))
			tail = strings.TrimPrefix(tail, "https://")
			tail = strings.TrimPrefix(tail, "http://")
			if rePublishTail.MatchString(tail) && !containsString(snapshot.tails, tail) && len(snapshot.tails) < huangguoAIMirrorMaxTails {
				snapshot.tails = append(snapshot.tails, tail)
			}
		}
	}
	if block, ok := publishJSArray(source, "highSpeedUrls"); ok {
		for _, item := range rePublishQuoted.FindAllStringSubmatch(block, -1) {
			raw := strings.TrimRight(strings.TrimSpace(item[1]), "/")
			parsed, err := url.Parse(raw)
			if err != nil || parsed.Scheme != "https" || parsed.Hostname() == "" || containsString(snapshot.highSpeed, raw) || len(snapshot.highSpeed) >= 4 {
				continue
			}
			snapshot.highSpeed = append(snapshot.highSpeed, raw)
		}
	}
	return snapshot
}

func containsString(list []string, target string) bool {
	for _, item := range list {
		if item == target {
			return true
		}
	}
	return false
}

// maybeRefreshHuangguoAIMirrors 在后台刷新发布页解析出的镜像列表；带缓存与失败退避，不阻塞调用方。
func (d *Downloader) maybeRefreshHuangguoAIMirrors() {
	if d == nil || d.client == nil {
		return
	}
	// 离线单测会把 d.client.Transport 换成假传输，此时不抓发布页，免得干扰用例。
	if _, ok := d.client.Transport.(*huangguoBrowserTransport); !ok {
		return
	}
	now := time.Now()
	huangguoAIMirrorCache.Lock()
	if huangguoAIMirrorCache.refreshing {
		huangguoAIMirrorCache.Unlock()
		return
	}
	if !huangguoAIMirrorCache.snapshot.fetchedAt.IsZero() && now.Sub(huangguoAIMirrorCache.snapshot.fetchedAt) < huangguoAIMirrorRefreshInterval {
		huangguoAIMirrorCache.Unlock()
		return
	}
	if !huangguoAIMirrorCache.lastTry.IsZero() && now.Sub(huangguoAIMirrorCache.lastTry) < huangguoAIMirrorRetryInterval {
		huangguoAIMirrorCache.Unlock()
		return
	}
	huangguoAIMirrorCache.lastTry = now
	huangguoAIMirrorCache.refreshing = true
	huangguoAIMirrorCache.Unlock()
	go func() {
		defer func() {
			huangguoAIMirrorCache.Lock()
			huangguoAIMirrorCache.refreshing = false
			huangguoAIMirrorCache.Unlock()
		}()
		if snapshot, ok := d.fetchHuangguoAIMirrorPublish(); ok {
			huangguoAIMirrorCache.Lock()
			huangguoAIMirrorCache.snapshot = snapshot
			huangguoAIMirrorCache.Unlock()
		}
	}()
}

func (d *Downloader) fetchHuangguoAIMirrorPublish() (huangguoAIMirrorSnapshot, bool) {
	for _, page := range huangguoAIPublishPages {
		ctx, cancel := context.WithTimeout(context.Background(), huangguoAIMirrorFetchTimeout)
		request, err := http.NewRequestWithContext(ctx, http.MethodGet, page, nil)
		if err != nil {
			cancel()
			continue
		}
		request.Header.Set("User-Agent", userAgent)
		request.Header.Set("Accept-Language", "zh-CN,zh;q=0.9")
		response, err := d.doCatalogRequestWithTimeout(request, huangguoAIMirrorFetchTimeout)
		if err != nil {
			cancel()
			continue
		}
		body, readErr := io.ReadAll(io.LimitReader(response.Body, 512*1024))
		closeErr := response.Body.Close()
		cancel()
		if readErr != nil || closeErr != nil || response.StatusCode != http.StatusOK {
			continue
		}
		snapshot := parseHuangguoAIPublishJS(string(body))
		if len(snapshot.tails) == 0 {
			continue
		}
		snapshot.fetchedAt = time.Now()
		return snapshot, true
	}
	return huangguoAIMirrorSnapshot{}, false
}
