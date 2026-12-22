package preference

import (
	"testing"

	"github.com/gogf/gf/v2/encoding/gjson"

	"vogo/internal/model"
)

func TestSwitchesAreOnUnlessTurnedOff(t *testing.T) {
	allOn := model.NotificationPreferences{AccountSecurity: true, SystemMessage: true, TodoTask: true}
	for _, tc := range []struct {
		name   string
		stored *gjson.Json
		want   model.NotificationPreferences
	}{
		{"no value", nil, allOn},
		{"empty object", gjson.New("{}"), allOn},
		{"null switch", gjson.New(`{"systemMessage": null}`), allOn},
		{"one off", gjson.New(`{"systemMessage": false}`), model.NotificationPreferences{AccountSecurity: true, TodoTask: true}},
		{"all off", gjson.New(`{"accountSecurity": false, "systemMessage": false, "todoTask": false}`), model.NotificationPreferences{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := Of(tc.stored); got != tc.want {
				t.Fatalf("Of() = %+v, want %+v", got, tc.want)
			}
		})
	}
}
