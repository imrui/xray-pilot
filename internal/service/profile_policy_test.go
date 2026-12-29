package service

import (
	"encoding/json"
	"github.com/imrui/xray-pilot/config"
	"github.com/imrui/xray-pilot/internal/entity"
	"github.com/imrui/xray-pilot/internal/repository"
	"github.com/imrui/xray-pilot/pkg/types"
	"testing"
)

func TestRealityShortIDMigration(t *testing.T) {
	for _, tc := range []struct {
		name, raw, old string
		reject, empty  bool
	}{
		{"new-default", `{"private_key":"fixture"}`, "", false, false},
		{"explicit-empty-rejected", `{"private_key":"fixture","short_ids":[""]}`, "", true, false},
		{"explicit-empty-allowed", `{"private_key":"fixture","short_ids":[""],"allow_empty_short_id":true}`, "", false, true},
		{"legacy-preserved", `{"private_key":"fixture"}`, `{"private_key":"fixture","short_ids":[""]}`, false, true},
		{"odd-hex", `{"short_ids":["abc"]}`, "", true, false},
		{"invalid-hex", `{"short_ids":["zz"]}`, "", true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			raw, err := normalizeRealityShortIDs(tc.raw, tc.old)
			if (err != nil) != tc.reject {
				t.Fatalf("error=%v", err)
			}
			if tc.reject {
				return
			}
			var keys types.RealityKeyMaterial
			if err := json.Unmarshal([]byte(raw), &keys); err != nil {
				t.Fatal(err)
			}
			if len(keys.ShortIds) == 0 || (keys.ShortIds[0] == "") != tc.empty {
				t.Fatalf("short IDs: %v", keys.ShortIds)
			}
		})
	}
}

func TestRevokeLastProtocolKeepsOnlyAPI(t *testing.T) {
	n, _ := routingFixture(t)
	n.ConfigHash = "previously-managed"
	if err := repository.DB.Model(&entity.InboundProfile{}).Where("1 = 1").Update("active", false).Error; err != nil {
		t.Fatal(err)
	}
	raw, _, err := NewSyncService().buildConfig(n)
	if err != nil {
		t.Fatal(err)
	}
	var cfg struct {
		Inbounds []struct{ Protocol, Tag string }
	}
	if err := json.Unmarshal([]byte(raw), &cfg); err != nil {
		t.Fatal(err)
	}
	if len(cfg.Inbounds) != 1 || cfg.Inbounds[0].Tag != "api-inbound" {
		t.Fatalf("unexpected listeners: %+v", cfg.Inbounds)
	}
}

func TestRealityExtraFieldsPreservedAndValidated(t *testing.T) {
	prevKey := config.Global.Crypto.MasterKey
	config.Global.Crypto.MasterKey = "test-master-key-for-reality-extra-fields"
	t.Cleanup(func() { config.Global.Crypto.MasterKey = prevKey })

	raw := `{"private_key":"plain-secret","public_key":"pub-key","short_ids":["a1b2"],"sni":"www.apple.com","fingerprint":"chrome","minClientVer":"1.8.2","maxClientVer":"26.11.9","maxTimeDiff":60000}`
	norm, err := normalizeRealityShortIDs(raw, "")
	if err != nil {
		t.Fatalf("normalizeRealityShortIDs failed: %v", err)
	}
	enc, err := encryptRealityKey(norm)
	if err != nil {
		t.Fatalf("encryptRealityKey failed: %v", err)
	}
	var encKM types.RealityKeyMaterial
	if err := json.Unmarshal([]byte(enc), &encKM); err != nil {
		t.Fatal(err)
	}
	if encKM.PrivateKey == "plain-secret" {
		t.Fatalf("private_key was not encrypted")
	}
	if encKM.MinClientVer != "1.8.2" || encKM.MaxClientVer != "26.11.9" || encKM.MaxTimeDiff != 60000 {
		t.Fatalf("encrypted settings lost optional fields: %+v", encKM)
	}

	dec := decryptRealityKey(enc)
	var decKM types.RealityKeyMaterial
	if err := json.Unmarshal([]byte(dec), &decKM); err != nil {
		t.Fatal(err)
	}
	if decKM.PrivateKey != "plain-secret" || decKM.MinClientVer != "1.8.2" || decKM.MaxClientVer != "26.11.9" || decKM.MaxTimeDiff != 60000 {
		t.Fatalf("decrypted settings mismatch: %+v", decKM)
	}

	for _, bad := range []string{
		`{"private_key":"k","short_ids":["a1"],"minClientVer":"abc"}`,
		`{"private_key":"k","short_ids":["a1"],"minClientVer":"1.8.2.3"}`,
		`{"private_key":"k","short_ids":["a1"],"maxClientVer":"1.300.0"}`,
	} {
		if _, err := normalizeRealityShortIDs(bad, ""); err == nil {
			t.Fatalf("expected invalid clientVer to be rejected: %s", bad)
		}
	}
}
