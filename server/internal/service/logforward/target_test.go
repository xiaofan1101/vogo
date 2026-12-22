package logforward

import (
	"context"
	"testing"

	"github.com/gogf/gf/v2/encoding/gjson"

	"vogo/internal/library/inputerror"
	forward "vogo/internal/library/logforward"
	"vogo/internal/model"
	"vogo/internal/model/entity"
)

// 改了类型、地址或认证方式后不能沿用已保存的密钥：否则有管理权限的人把地址改成自己的服务器，
// 就能把别人填的密码、令牌发过去。
func TestKeepingTheSecretRequiresTheSameDestination(t *testing.T) {
	before := &entity.LogForwardTarget{Id: 9, Kind: "http", SecretCiphertext: "sealed",
		Settings: gjson.New(forward.Settings{URL: "https://logs.example.com/in", HeaderName: "Authorization"})}
	cases := map[string]model.LogForwardTargetCreateInput{
		"kind":   {Kind: "splunk", Settings: forward.Settings{URL: "https://logs.example.com/in"}},
		"url":    {Kind: "http", Settings: forward.Settings{URL: "https://attacker.example.net/in", HeaderName: "Authorization"}},
		"header": {Kind: "http", Settings: forward.Settings{URL: "https://logs.example.com/in", HeaderName: "X-Token"}},
	}
	for name, in := range cases {
		in.KeepSecret = true
		_, _, err := resolveSecret(context.Background(), "default", 9, in, before)
		if message, ok := inputerror.Message(err); !ok || message.Key != "logforward.secret_reenter" {
			t.Errorf("%s: keeping the secret after a destination change returned %v, want logforward.secret_reenter", name, err)
		}
	}
}

func TestDestinationChangedComparesOnlyWhereTheSecretGoes(t *testing.T) {
	kafka := forward.Settings{Brokers: []string{"a:9092", "b:9092"}, Topic: "logs", SASLMechanism: "PLAIN", Username: "u", TLS: true}
	before := entity.LogForwardTarget{Kind: "kafka", Settings: gjson.New(kafka)}
	same := kafka
	same.Topic, same.Username, same.TLS = "other", "v", false
	if destinationChanged(before, model.LogForwardTargetCreateInput{Kind: "kafka", Settings: same}) {
		t.Fatal("changing topic, username or TLS must keep the saved secret")
	}
	moved := kafka
	moved.Brokers = []string{"a:9092", "evil:9092"}
	if !destinationChanged(before, model.LogForwardTargetCreateInput{Kind: "kafka", Settings: moved}) {
		t.Fatal("changing brokers must require the secret again")
	}
	mechanism := kafka
	mechanism.SASLMechanism = "SCRAM-SHA-512"
	if !destinationChanged(before, model.LogForwardTargetCreateInput{Kind: "kafka", Settings: mechanism}) {
		t.Fatal("changing the SASL mechanism must require the secret again")
	}
}
