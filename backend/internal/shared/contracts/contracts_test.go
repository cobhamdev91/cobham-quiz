package contracts_test

import (
	"encoding/json"
	"testing"

	"github.com/cobhamdev91/cobham-quiz/backend/internal/shared/contracts"
)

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
