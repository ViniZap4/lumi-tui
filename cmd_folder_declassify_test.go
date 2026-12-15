package main

import (
	"strings"
	"testing"
)

// E5: a move out of a restricted folder without folder.manage reads as a
// forbidden with its own pt-BR / English message (SPEC-ENTERPRISE §8.8).
func TestFolderDeclassifyMessage(t *testing.T) {
	ce := normalizeCode(&cliErr{Code: "folder_declassify"}, 403, []byte(`{"error":"folder_declassify"}`))
	if ce.Code != "forbidden" || ce.Details["server_code"] != "folder_declassify" {
		t.Fatalf("%+v", ce)
	}
	if !strings.Contains(ce.MessagePT, "pasta restrita") || !strings.Contains(ce.msgEN, "restricted folder") {
		t.Fatalf("messages %q / %q", ce.MessagePT, ce.msgEN)
	}
}
