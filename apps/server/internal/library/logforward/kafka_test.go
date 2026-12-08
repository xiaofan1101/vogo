package logforward

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/IBM/sarama"
	"github.com/IBM/sarama/mocks"
)

// Kafka：每条日志一个消息，消息键是租户编号，值是日志 JSON，头里带日志编号和种类；
// 要求所有副本确认、开启幂等发送，SCRAM 认证用调用方提供的实现。
func TestKafkaSendsOneMessagePerLogKeyedByTenant(t *testing.T) {
	var producer *mocks.SyncProducer
	var used *sarama.Config
	newKafkaProducer = func(_ []string, config *sarama.Config) (sarama.SyncProducer, error) {
		used = config
		producer = mocks.NewSyncProducer(t, config)
		return producer, nil
	}
	t.Cleanup(func() {
		newKafkaProducer = func(brokers []string, config *sarama.Config) (sarama.SyncProducer, error) {
			return sarama.NewSyncProducer(brokers, config)
		}
	})
	sender, err := NewSender(Config{Kind: Kafka, Settings: Settings{Brokers: []string{"kafka:9092"}, Topic: "vogo-logs", SASLMechanism: "SCRAM-SHA-512", Username: "logger"}, Secret: "pass"})
	if err != nil {
		t.Fatal(err)
	}
	var sent []*sarama.ProducerMessage
	for range sampleEvents() {
		producer.ExpectSendMessageWithMessageCheckerFunctionAndSucceed(func(message *sarama.ProducerMessage) error {
			sent = append(sent, message)
			return nil
		})
	}
	if err := sender.Send(context.Background(), sampleEvents()); err != nil {
		t.Fatal(err)
	}
	if used.Producer.RequiredAcks != sarama.WaitForAll || !used.Producer.Idempotent || !used.Net.SASL.Enable || used.Net.SASL.Mechanism != sarama.SASLTypeSCRAMSHA512 || used.Net.SASL.SCRAMClientGeneratorFunc == nil {
		t.Fatalf("producer config = acks %v idempotent %v sasl %v %v", used.Producer.RequiredAcks, used.Producer.Idempotent, used.Net.SASL.Enable, used.Net.SASL.Mechanism)
	}
	if len(sent) != 2 || sent[0].Topic != "vogo-logs" {
		t.Fatalf("sent = %d messages", len(sent))
	}
	key, _ := sent[0].Key.Encode()
	value, _ := sent[0].Value.Encode()
	var document map[string]any
	_ = json.Unmarshal(value, &document)
	if string(key) != "acme" || document["id"] != "operation:1" || string(sent[0].Headers[0].Value) != "operation:1" {
		t.Fatalf("message = key %s value %s", key, value)
	}
	if err := sender.Close(); err != nil {
		t.Fatal(err)
	}
}
