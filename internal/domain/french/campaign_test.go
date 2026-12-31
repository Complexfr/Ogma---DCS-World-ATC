package french

import (
	"testing"
)

func TestCampaignFrench(t *testing.T) {
	bad := map[string]bool{}
	for _, s := range []string{"tasking, 2 hostile fighters inbound to Batumi, heading 060, 80 miles, intercept", "tasking, 1 hostile fighter on patrol, heading 060, 50 miles, clear the area", "enemy column, 6 vehicles, heading 060, 40 miles, destroy the column", "move your aircraft to Kobuleti, heading 030, 20 miles",
		"1 hostile fighter inbound to Batumi", "3 hostile fighters on patrol", "all hostile fighters destroyed, mission accomplished, return to Batumi", "enemy column destroyed", "message from operations, mission partly accomplished, 4 of 6 vehicles destroyed, 1 of 2 hostile fighters destroyed, welcome back", "mission not accomplished"} {
		ToFrench("Colt 1-1, "+s, "Colt 1-1", func(x string) { bad[x] = true })
	}
	if len(bad) > 0 {
		t.Error(bad)
	}
}
