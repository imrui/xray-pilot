package types

import "testing"

func TestEffectiveRealitySNI(t *testing.T) {
	cases := []struct {
		name    string
		profile *VlessRealitySettings
		key     *RealityKeyMaterial
		want    string
	}{
		{"节点覆盖优先", &VlessRealitySettings{SNI: "tpl.com"}, &RealityKeyMaterial{SNI: "node.com"}, "node.com"},
		{"节点空回退模板", &VlessRealitySettings{SNI: "tpl.com"}, &RealityKeyMaterial{}, "tpl.com"},
		{"模板节点都空用默认", &VlessRealitySettings{}, &RealityKeyMaterial{}, "www.apple.com"},
		{"key 为 nil 用模板", &VlessRealitySettings{SNI: "tpl.com"}, nil, "tpl.com"},
		{"全 nil 用默认", nil, nil, "www.apple.com"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := EffectiveRealitySNI(c.profile, c.key); got != c.want {
				t.Fatalf("EffectiveRealitySNI = %q, want %q", got, c.want)
			}
		})
	}
}

func TestEffectiveRealityFingerprint(t *testing.T) {
	cases := []struct {
		name    string
		profile *VlessRealitySettings
		key     *RealityKeyMaterial
		want    string
	}{
		{"节点覆盖优先", &VlessRealitySettings{Fingerprint: "firefox"}, &RealityKeyMaterial{Fingerprint: "safari"}, "safari"},
		{"节点空回退模板", &VlessRealitySettings{Fingerprint: "firefox"}, &RealityKeyMaterial{}, "firefox"},
		{"模板节点都空用默认", &VlessRealitySettings{}, &RealityKeyMaterial{}, DefaultRealityFingerprint},
		{"全 nil 用默认", nil, nil, DefaultRealityFingerprint},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := EffectiveRealityFingerprint(c.profile, c.key); got != c.want {
				t.Fatalf("EffectiveRealityFingerprint = %q, want %q", got, c.want)
			}
		})
	}
}

func TestEffectiveRealityClientVerAndTimeDiff(t *testing.T) {
	if got := EffectiveRealityMinClientVer(&VlessRealitySettings{MinClientVer: "1.8.0"}, &RealityKeyMaterial{MinClientVer: "1.8.2"}); got != "1.8.2" {
		t.Fatalf("minClientVer override = %q, want 1.8.2", got)
	}
	if got := EffectiveRealityMinClientVer(&VlessRealitySettings{MinClientVer: "1.8.0"}, &RealityKeyMaterial{}); got != "1.8.0" {
		t.Fatalf("minClientVer fallback = %q, want 1.8.0", got)
	}
	if got := EffectiveRealityMaxClientVer(&VlessRealitySettings{MaxClientVer: "26.0.0"}, &RealityKeyMaterial{MaxClientVer: "26.11.9"}); got != "26.11.9" {
		t.Fatalf("maxClientVer override = %q, want 26.11.9", got)
	}
	if got := EffectiveRealityMaxTimeDiff(&VlessRealitySettings{MaxTimeDiff: 60000}, &RealityKeyMaterial{MaxTimeDiff: 30000}); got != 30000 {
		t.Fatalf("maxTimeDiff override = %d, want 30000", got)
	}
	if got := EffectiveRealityMaxTimeDiff(&VlessRealitySettings{MaxTimeDiff: 60000}, &RealityKeyMaterial{}); got != 60000 {
		t.Fatalf("maxTimeDiff fallback = %d, want 60000", got)
	}
}
