package main

import (
	"testing"

	"github.com/fallahibagaskara/saas-undangan/services/api/internal/config"
)

// Provider WA nyata belum diimplementasikan dan email hanya stub|smtp:
// nilai lain harus ditolak fail-closed di startup, bukan diam-diam jatuh
// ke LogStub (email/OTP tidak terkirim padahal server terlihat production).
func TestValidateProviders(t *testing.T) {
	cases := []struct {
		name string
		cfg  config.Config
		ok   bool
	}{
		{"stub keduanya", config.Config{WAProvider: "stub", MailProvider: "stub"}, true},
		{"WA non-stub ditolak", config.Config{WAProvider: "bsp-nyata", MailProvider: "stub"}, false},
		{"MAIL smtp diterima", config.Config{WAProvider: "stub", MailProvider: "smtp"}, true},
		{"MAIL esp tak dikenal ditolak", config.Config{WAProvider: "stub", MailProvider: "esp-nyata"}, false},
		{"keduanya non-stub ditolak", config.Config{WAProvider: "bsp-nyata", MailProvider: "esp-nyata"}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := validateProviders(tc.cfg)
			if tc.ok && err != nil {
				t.Fatalf("ingin lolos, dapat error: %v", err)
			}
			if !tc.ok && err == nil {
				t.Fatal("ingin ditolak, tapi lolos (fail-open ke LogStub)")
			}
		})
	}
}
