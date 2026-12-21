package core

import "testing"

func TestHuangguoVideoCandidatesCoverRenamedDomain(t *testing.T) {
	candidates := providerURLCandidates("https://huangguoai.world/videos?sort=hot")
	if len(candidates) != 3 {
		t.Fatalf("剧场候选域名数量异常：%v", candidates)
	}
	if candidates[0] != "https://huangguoai.world/videos?sort=hot" ||
		candidates[1] != "https://huangguoai.store/videos?sort=hot" ||
		candidates[2] != "https://huangguoai.fit/videos?sort=hot" {
		t.Fatalf("剧场候选域名顺序异常：%v", candidates)
	}
	if providerSourceForURL("https://huangguoai.world/series/abc") != sourceHuangguoVideo {
		t.Fatal("新域名没有归到剧场站源")
	}
	if providerSourceForURL("https://huangguoai.store/series/abc") != sourceHuangguoVideo {
		t.Fatal("备用域名 huangguoai.store 没有归到剧场站源")
	}
	if source := providerSourceForURL("https://huangguoai.fit/series/abc"); source != sourceHuangguoVideo {
		t.Fatal("旧域名没有归到剧场站源", source)
	}
	if canonicalProviderSource("huangguoai.store") != sourceHuangguoVideo {
		t.Fatal("canonicalProviderSource 不认 huangguoai.store")
	}
}

func TestHuangdouHostsAndRotation(t *testing.T) {
	if huangdouBaseURL != "https://ferncider.cc" {
		t.Fatalf("黄豆主域名未更新：%s", huangdouBaseURL)
	}
	for _, host := range []string{"ferncider.cc", "onyxripple.cc", "reeflumen.cc", "niniharbor.top", "halomeadow.top", "larksummit.icu", "tideember.cc", "xqjurgek.top"} {
		if providerSourceForURL("https://"+host+"/api/drama/list") != sourceHuangdou {
			t.Fatal("域名未识别为黄豆", host)
		}
		if canonicalProviderSource(host) != sourceHuangdou {
			t.Fatal("canonicalProviderSource 未识别黄豆域名", host)
		}
		if !isHuangdouHost(host) {
			t.Fatal("isHuangdouHost 未识别黄豆域名", host)
		}
	}
	if nextHuangdouSiteURL("https://ferncider.cc") != "https://onyxripple.cc" {
		t.Fatal("黄豆域名轮换顺序异常")
	}
	if nextHuangdouSiteURL("https://larksummit.icu") != "https://ferncider.cc" {
		t.Fatal("黄豆域名轮换没有回环")
	}
	if nextHuangdouSiteURL("https://tideember.cc") != "https://ferncider.cc" {
		t.Fatal("旧域名应轮换到当前主域名")
	}
	if nextHuangdouSiteURL("https://unknown.example") != "https://ferncider.cc" {
		t.Fatal("未知域名应回到当前主域名")
	}
}
