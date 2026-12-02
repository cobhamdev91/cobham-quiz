package contracts_test

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/google/uuid"

	"github.com/cobhamdev91/cobham-quiz/backend/internal/shared/contracts"
)

func TestPrincipal_IsGuestPrincipalAndRegisteredUUID(t *testing.T) {
	var nilPrincipal *contracts.Principal
	if nilPrincipal.IsGuestPrincipal() {
		t.Fatalf("expected nil principal not to be classified as guest")
	}
	if nilPrincipal.RegisteredUUID() != nil {
		t.Fatalf("expected nil principal RegisteredUUID == nil")
	}

	guestByRole := &contracts.Principal{UserID: uuid.New(), Role: contracts.RoleGuest, RoomCode: "AB12CD"}
	if !guestByRole.IsGuestPrincipal() || guestByRole.RegisteredUUID() != nil {
		t.Fatalf("expected role=guest principal to be guest with nil RegisteredUUID")
	}

	guestByFlag := &contracts.Principal{UserID: uuid.New(), Role: contracts.RolePlayer, IsGuest: true}
	if !guestByFlag.IsGuestPrincipal() || guestByFlag.RegisteredUUID() != nil {
		t.Fatalf("expected is_guest=true principal to be guest with nil RegisteredUUID")
	}

	uid := uuid.New()
	registered := &contracts.Principal{UserID: uid, Role: contracts.RoleCreator}
	if registered.IsGuestPrincipal() {
		t.Fatalf("expected registered creator not to be guest")
	}
	if got := registered.RegisteredUUID(); got == nil || *got != uid {
		t.Fatalf("expected RegisteredUUID %s, got %v", uid, got)
	}
}

func TestTeamSignalNormalization(t *testing.T) {
	cases := []struct {
		in   string
		want string
		ok   bool
	}{
		{contracts.TeamSignalSure, contracts.TeamSignalSure, true},
		{contracts.TeamSignalUnsure, contracts.TeamSignalUnsure, true},
		{contracts.TeamSignalWait, contracts.TeamSignalWait, true},
		{contracts.TeamSignalAgree, contracts.TeamSignalAgree, true},
		{"Chắc chắn", contracts.TeamSignalSure, true},
		{"Phân vân", contracts.TeamSignalUnsure, true},
		{"Chờ chút", contracts.TeamSignalWait, true},
		{"Đồng ý", contracts.TeamSignalAgree, true},
		{"invalid_sig", "", false},
	}
	for _, tc := range cases {
		got, ok := contracts.NormalizeTeamSignal(tc.in)
		if got != tc.want || ok != tc.ok {
			t.Fatalf("NormalizeTeamSignal(%q) = (%q, %v), want (%q, %v)", tc.in, got, ok, tc.want, tc.ok)
		}
	}
}

func TestDefaultTeamPresets_ImmutableCopy(t *testing.T) {
	presets := contracts.DefaultTeamPresets()
	if len(presets) != 4 || presets[0] != contracts.TeamPresetRed || presets[3] != contracts.TeamPresetGreen {
		t.Fatalf("unexpected DefaultTeamPresets: %+v", presets)
	}
	presets[0] = "mutated"
	fresh := contracts.DefaultTeamPresets()
	if fresh[0] != contracts.TeamPresetRed {
		t.Fatalf("expected DefaultTeamPresets to return a defensive copy")
	}
}

func TestSSOTConstantsAndPortsCompile(t *testing.T) {
	_ = []string{
		contracts.NetworkModeLAN,
		contracts.NetworkModePublic,
		contracts.NetworkModeHybrid,
		contracts.RoomStatusWaiting,
		contracts.RoomStatusPlaying,
		contracts.RoomStatusCompleted,
		contracts.RoomStatusClosed,
		contracts.NavSequential,
		contracts.NavFreeSheet,
		contracts.RevealImmediate,
		contracts.RevealOnQuestionEnd,
		contracts.RevealOnGameEnd,
		contracts.DifficultyEasy,
		contracts.DifficultyMedium,
		contracts.DifficultyHard,
		contracts.MemberStatusActive,
		contracts.MemberStatusLeft,
		contracts.MemberStatusKicked,
	}
	var _ contracts.UserRoleReader = (*dummyPorts)(nil)
	var _ contracts.QuizSourceReader = (*dummyPorts)(nil)
}

type dummyPorts struct{}

func (*dummyPorts) GetUserRole(context.Context, uuid.UUID) (string, error) { return "", nil }
func (*dummyPorts) LoadQuizSource(context.Context, uuid.UUID, *uuid.UUID) (contracts.QuizSource, error) {
	return contracts.QuizSource{}, nil
}

func TestAccessPolicy_LegacyJSONHydration(t *testing.T) {
	if !contracts.DefaultAccessPolicy().AllowWanRooms {
		t.Fatalf("expected DefaultAccessPolicy AllowWanRooms to be true")
	}

	legacyJSON := `{
		"registration_mode": "closed",
		"default_registered_role": "player",
		"allow_guest_join": true,
		"allow_anonymous_solo": true,
		"role_capabilities": {
			"player": {"can_create_quiz": false, "can_host_room": true, "can_play_public_solo": true},
			"creator": {"can_create_quiz": true, "can_host_room": true, "can_play_public_solo": true}
		}
	}`
	var legacy contracts.AccessPolicy
	if err := json.Unmarshal([]byte(legacyJSON), &legacy); err != nil {
		t.Fatalf("unmarshal legacy policy: %v", err)
	}
	if !legacy.AllowWanRooms {
		t.Fatalf("expected missing allow_wan_rooms in legacy JSON to hydrate as true")
	}

	explicitFalseJSON := `{
		"registration_mode": "open",
		"default_registered_role": "player",
		"allow_guest_join": true,
		"allow_anonymous_solo": true,
		"allow_wan_rooms": false,
		"role_capabilities": {
			"player": {"can_create_quiz": false, "can_host_room": true, "can_play_public_solo": true},
			"creator": {"can_create_quiz": true, "can_host_room": true, "can_play_public_solo": true}
		}
	}`
	var disabled contracts.AccessPolicy
	if err := json.Unmarshal([]byte(explicitFalseJSON), &disabled); err != nil {
		t.Fatalf("unmarshal explicit false policy: %v", err)
	}
	if disabled.AllowWanRooms {
		t.Fatalf("expected explicit allow_wan_rooms=false to remain false")
	}
}
