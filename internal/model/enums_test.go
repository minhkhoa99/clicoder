package model

import "testing"

// Enum values are persisted in session logs: changing them breaks old logs.
func TestEnumsStableAndNamed(t *testing.T) {
	tests := []struct {
		got, want int
	}{
		{int(RoleUser), 0},
		{int(RoleAssistant), 1},
		{int(BlockText), 0},
		{int(BlockThinking), 1},
		{int(BlockToolUse), 2},
		{int(BlockToolResult), 3},
		{int(StopEndTurn), 0},
		{int(StopToolUse), 1},
		{int(StopMaxTokens), 2},
		{int(StopRefusal), 3},
		{int(StopOther), 4},
	}
	for i, tt := range tests {
		if tt.got != tt.want {
			t.Errorf("case %d: value %d, want %d", i, tt.got, tt.want)
		}
	}
	if s := RoleAssistant.String(); s != "RoleAssistant" {
		t.Errorf("RoleAssistant.String() = %q", s)
	}
	if s := StopRefusal.String(); s != "StopRefusal" {
		t.Errorf("StopRefusal.String() = %q", s)
	}
}

func TestTestStatusString(t *testing.T) {
	if TestPass.String() != "TestPass" || int(TestNone) != 0 || int(TestPass) != 1 || int(TestFail) != 2 {
		t.Fatalf("TestStatus values or names changed: %v", TestPass)
	}
}
