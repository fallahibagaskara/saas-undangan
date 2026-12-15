package main

import (
	"testing"

	"github.com/fallahibagaskara/saas-undangan/services/api/internal/config"
)

// Provider WA/email nyata belum diimplementasikan: nilai selain "stub"
// harus ditolak fail-closed di startup, bukan diam-diam jatuh ke LogStub
// (email/OTP tidak terkirim padahal server terlihat production).
func TestValidateProviders(t *testing.T) {
	cases := []struct {
		name string
		cfg  config.Config
		ok   bool
	}{
		{"stub keduanya", config.Config{WAProvider: "stub", MailProvider: "stub"}, true},
		{"WA non-stub ditolak", config.Config{WAProvider: "bsp-nyata", MailProvider: "stub"}, false},
		{"MAIL non-stub ditolak", config.Config{WAProvider: "stub", MailProvider: "smtp"}, false},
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
