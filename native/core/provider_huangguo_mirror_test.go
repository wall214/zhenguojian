package core

import (
	"strings"
	"testing"
)

func TestParseHuangguoAIPublishJS(t *testing.T) {
	const source = `var subdomains = [
    'thu',  // 清华大学 (Tsinghua University)
    'pku',  // 北京大学 (Peking University)
];
var urls=[
	'haogbbbwrsa.cc/',
	'kovhqpvfbfi.cc/',
];
var otherUrls = ['https://huangguoai.pages.dev'];
var highSpeedUrls = [
    'https://d2f1636icqru0f.cloudfront.net/',
    'https://d2prlw64zv3q3a.cloudfront.net/',
];
var foreverUrls = ['https://huangguoai.com'];`
	snapshot := parseHuangguoAIPublishJS(source)
	if len(snapshot.tails) != 2 || snapshot.tails[0] != "haogbbbwrsa.cc" || snapshot.tails[1] != "kovhqpvfbfi.cc" {
		t.Fatal("tails parsed wrong", snapshot.tails)
	}
	if len(snapshot.prefixes) != 2 || snapshot.prefixes[0] != "thu" || snapshot.prefixes[1] != "pku" {
		t.Fatal("prefixes parsed wrong", snapshot.prefixes)
	}
	if len(snapshot.highSpeed) != 2 || snapshot.highSpeed[0] != "https://d2f1636icqru0f.cloudfront.net" {
		t.Fatal("high speed urls parsed wrong", snapshot.highSpeed)
	}
}

func TestHuangguoAIHostsCoverNewMirrors(t *testing.T) {
	for _, host := range []string{"huangguoai.com", "thu.haogbbbwrsa.cc", "pku.kovhqpvfbfi.cc", "d2f1636icqru0f.cloudfront.net", "d2prlw64zv3q3a.cloudfront.net", "thu.ediayikma.cc"} {
		if providerSourceForURL("https://"+host+"/api/videos/category/ai-duanju") != sourceHuangguoAI {
			t.Fatal("host not recognised as huangguoai", host)
		}
	}
	if providerSourceForURL("https://huangguoai.world/") != sourceHuangguoVideo {
		t.Fatal("huangguo-video domain regressed")
	}
}

func TestProviderURLCandidatesIncludeNewMirrors(t *testing.T) {
	for _, raw := range []string{
		"https://huangguoai.com/api/videos/category/ai-duanju?sort=hot&page=1&size=24",
		"https://thu.haogbbbwrsa.cc/api/videos/category/ai-duanju?sort=hot&page=1&size=24",
	} {
		candidates := providerURLCandidates(raw)
		joined := strings.Join(candidates, "\n")
		for _, want := range []string{"https://thu.haogbbbwrsa.cc/api/videos/category/ai-duanju", "https://thu.kovhqpvfbfi.cc/api/videos/category/ai-duanju", "https://d2f1636icqru0f.cloudfront.net/api/videos/category/ai-duanju"} {
			if !strings.Contains(joined, want) {
				t.Fatal("candidate missing", want, "for", raw)
			}
		}
		if strings.Contains(joined, "ediayikma.cc") {
			t.Fatal("stale mirror still generated", joined)
		}
	}
}

func TestParseHuangguoAIEpisodeItems(t *testing.T) {
	html := `<div><a class="hg-play__ep-item is-active" data-ep-id="1" href="/video/12/">01</a>` +
		`<a class="hg-play__ep-item" data-ep-id="2" href="/video/12/ep-2/">02</a>` +
		`<a class="hg-play__ep-item" data-ep-id="3" href="/video/12/ep-3/">03</a>` +
		`<a class="hg-play__ep-item" data-ep-id="9" href="/video/999/ep-9/">广告</a>` +
		`<a class="hg-language-switch__option" href="/video/12/">简体中文</a></div>`
	episodes := parseHuangguoAIEpisodeItems(html, "https://huangguoai.com/video/12/", "12")
	if len(episodes) != 3 {
		t.Fatal("episode items parsed wrong", len(episodes), episodes)
	}
	for i, ep := range episodes {
		index := i + 1
		if ep.Index != index || ep.Key != strings.TrimSpace(ep.Key) || ep.Key == "" {
			t.Fatal("episode index/key wrong", i, ep)
		}
	}
	if episodes[0].URL != "https://huangguoai.com/video/12/" || episodes[1].URL != "https://huangguoai.com/video/12/ep-2/" {
		t.Fatal("episode urls wrong", episodes[0].URL, episodes[1].URL)
	}
}
